//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestIntegrationRangerDeftExplorerChoice(t *testing.T) {
	f := newResourceTable(t, "ranger", 2, 10)
	intent := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.ChooseRangerDeft, EntryID: entry}
	}
	for _, bad := range []string{"deft-explorer/stealth/language-elvish/language-sylvan", "deft-explorer/athletics/language-common/language-sylvan", "deft-explorer/arcana/language-elvish/language-elvish", "deft-explorer/arcana/language-elvish"} {
		if p := f.previewIntent(intent(bad)); p.Available {
			t.Fatalf("available: %s", bad)
		}
	}
	before := campaignSnapshot(t, f.campaign)
	discovery := f.previewIntent(intent(""))
	if discovery.Available || !slices.Contains(discovery.Options, "skill/athletics") || slices.Contains(discovery.Options, "skill/stealth") || !slices.Contains(discovery.Options, "language-sylvan") {
		t.Fatalf("discovery: %+v", discovery)
	}
	recordsBefore, err := f.featureEngine().OriginResults(context.Background(), f.campaign)
	if err != nil || !strings.Contains(strings.Join(recordsBefore, " "), "skill/athletics") || !strings.Contains(strings.Join(recordsBefore, " "), "language-sylvan") {
		t.Fatalf("terminal options: %v %v", recordsBefore, err)
	}
	entry := "deft-explorer/athletics/language-elvish/language-sylvan"
	p := f.previewIntent(intent(entry))
	if !p.Available || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}

	handlerPreview := &handlers.CharacterHandlers{Queries: statedb.New(testPool), Pool: testPool, Logger: log.New(io.Discard)}
	owner := &handlers.CampaignHandlers{Queries: statedb.New(testPool), Logger: log.New(io.Discard)}
	router := chi.NewRouter()
	router.Use(auth.NewNoOpMiddleware(testUserID).Authenticate)
	router.Route("/campaigns/{id}", func(r chi.Router) {
		owner.CampaignRoutes(r).Get("/character/action-preview", handlerPreview.PreviewAction)
	})
	wPreview := httptest.NewRecorder()
	router.ServeHTTP(wPreview, httptest.NewRequest(http.MethodGet, "/campaigns/"+f.campaign.String()+"/character/action-preview?actor_id="+f.actor.String()+"&kind="+srd521.ChooseRangerDeft+"&entry_id="+entry, nil))
	var httpPreview game.ActionPreview
	if wPreview.Code != http.StatusOK || json.Unmarshal(wPreview.Body.Bytes(), &httpPreview) != nil || !httpPreview.Available || httpPreview.ExpectedRevision != p.ExpectedRevision {
		t.Fatalf("HTTP preview: %d %s", wPreview.Code, wPreview.Body)
	}
	// The trusted terminal previews the same saved actor and full choice.
	terminal, err := f.featureEngine().PreviewCreationChoice(context.Background(), f.campaign, entry)
	if err != nil || terminal == nil || !terminal.Available || terminal.ExpectedRevision != p.ExpectedRevision {
		t.Fatalf("terminal: %+v %v", terminal, err)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, choiceStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.CreationChoiceReceipt](t, result)
	if receipt.Kind != srd521.ChooseRangerDeft || receipt.Choice != "" || strings.Contains(receipt.Reason, "Elvish") {
		t.Fatalf("public receipt: %+v", receipt)
	}
	var leaks int
	if err := testPool.QueryRow(context.Background(), `SELECT count(*)::int FROM session_logs WHERE campaign_id=$1 AND (player_input||llm_response||tool_calls::text) LIKE '%Elvish%'`, f.campaign).Scan(&leaks); err != nil || leaks != 0 {
		t.Fatalf("private history: %d %v", leaks, err)
	}
	f.replays(request, result)
	saved := f.savedBuild()
	if !slices.Equal(saved.Expertise, []string{"athletics"}) || !slices.Equal(saved.Features.DeftLanguages, []string{"Elvish", "Sylvan"}) {
		t.Fatalf("saved: %+v", saved)
	}
	handler := &handlers.CharacterHandlers{Queries: statedb.New(testPool), Pool: testPool, Logger: log.New(io.Discard)}
	sheetRequest := func(user uuid.UUID) *httptest.ResponseRecorder {
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(user).Authenticate)
		router.Get("/campaigns/{id}/character", handler.GetCharacter)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/campaigns/"+f.campaign.String()+"/character", nil))
		return w
	}
	w := sheetRequest(testUserID)
	var response api.CharacterResponse
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &response) != nil || response.Sheet == nil || !strings.Contains(strings.Join(response.Sheet.OriginResults, " "), "Elvish, Sylvan") {
		t.Fatalf("owner sheet: %d %s", w.Code, w.Body)
	}
	if foreign := sheetRequest(uuid.New()); foreign.Code != http.StatusNotFound || strings.Contains(foreign.Body.String(), "Elvish") {
		t.Fatalf("foreign sheet: %d %s", foreign.Code, foreign.Body)
	}
	if got := response.Sheet.Skills["athletics"].Value; got != 7 {
		t.Fatalf("expertise value %d", got)
	}
	records, err := f.featureEngine().OriginResults(context.Background(), f.campaign)
	if err != nil || !strings.Contains(strings.Join(records, " "), "Elvish, Sylvan") {
		t.Fatalf("owner records: %v %v", records, err)
	}
	if f.previewIntent(intent(entry)).Available {
		t.Fatal("duplicate grant offered")
	}
	low := newResourceTable(t, "ranger", 1, 10)
	if low.previewIntent(intent(entry)).Available {
		t.Fatal("level 1 offered")
	}
	wrong := newResourceTable(t, "fighter", 2, 10)
	if wrong.previewIntent(intent(entry)).Available {
		t.Fatal("Fighter offered")
	}
}
