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
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIntegrationLegendLore(t *testing.T) {
	for _, tc := range []struct {
		level    int
		draconic bool
	}{{8, true}, {9, false}} {
		var invalid *featureTable
		if tc.draconic {
			invalid = newDragonTable(t, tc.level)
		} else {
			invalid = newSorcererTable(t, tc.level)
		}
		invalid.entitleCasting([]string{srd521.DetectMagicID}, nil)
		invalid.refused(castIntent("legend-lore:subject-"+uuid.NewString(), 5), "not available")
	}
	f := newDragonTable(t, 9)
	f.entitleCasting([]string{srd521.DetectMagicID}, nil)
	ctx := context.Background()
	en := f.featureEngine()
	id, unfamous := uuid.NewString(), uuid.NewString()
	yes, no := true, false
	r := srd521.LegendLoreRuling{Profile: srd521.LegendLoreProfile, Location: f.location().String(), Subjects: []srd521.LegendLoreSubject{{ID: id, Subject: "Bronze crown", Kind: "object", Prior: "It last belonged to a queen", Famous: &yes, Summary: "PRIVATE crown origin"}, {ID: unfamous, Subject: "Ordinary gate", Kind: "place", Famous: &no}}}
	intent := func(choice string, slot int) game.ActionIntent {
		return castIntent("legend-lore:subject-"+choice, slot)
	}
	if p := f.previewIntent(intent(id, 5)); p.Available || !strings.Contains(p.Reason, "GM ruling") {
		t.Fatalf("without ruling: %+v", p)
	}
	routerFor := func(user uuid.UUID) http.Handler {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		owner := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		action := &handlers.ActionHandlers{Engine: en, Queries: q, Logger: logger}
		character := &handlers.CharacterHandlers{Queries: q, Logger: logger}
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(user).Authenticate)
		router.Route("/campaigns/{id}", func(r chi.Router) {
			routes := owner.CampaignRoutes(r)
			routes.Put("/character/legend-lore", handlers.AnyRulesWrite, action.SetLegendLoreRuling)
			routes.Get("/character", character.GetCharacter)
			routes.Get("/action", action.GetActionReceipt)
		})
		return router
	}
	base := "/campaigns/" + f.campaign.String()
	owner, foreign := routerFor(testUserID), routerFor(uuid.New())
	call := func(router http.Handler, method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, base+path, strings.NewReader(body)))
		return rec
	}
	raw, _ := json.Marshal(map[string]any{"actor_id": f.actor, "ruling": r})
	if rec := call(foreign, "PUT", "/character/legend-lore", string(raw)); rec.Code < 400 {
		t.Fatal("foreign ruling")
	}
	if rec := call(owner, "PUT", "/character/legend-lore", string(raw)); rec.Code != 204 {
		t.Fatalf("ruling %d: %s", rec.Code, rec.Body)
	}
	if rec := call(owner, "GET", "/character", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Bronze crown") || strings.Contains(rec.Body.String(), "PRIVATE") || strings.Contains(rec.Body.String(), "\"famous\"") {
		t.Fatalf("sheet: %d %s", rec.Code, rec.Body)
	}
	if p := f.previewIntent(castIntent("legend-lore", 5)); p.Available || !strings.Contains(p.Reason, id) || strings.Contains(p.Reason, "PRIVATE") {
		t.Fatalf("choice discover: %+v", p)
	}
	item := func(name string, gp, quantity int) uuid.UUID {
		var id uuid.UUID
		f.must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties)VALUES($1,$2,$3,'misc','common',$4,jsonb_build_object('srd521_id',$3::text,'value_gp',$5::int)) RETURNING id`, f.campaign, f.actor, name, quantity, gp).Scan(&id))
		return id
	}
	item("incense", 249, 1)
	f.refused(intent(id, 5), "250 GP")
	incense := item("incense", 250, 2)
	// Four strips valued at 50 GP total are not four separate 50 GP components.
	item("ivory-strip", 50, 4)
	item("ivory-strip", 49, 1)
	for i := 0; i < 3; i++ {
		item("ivory-strip", 50, 1)
	}
	f.refused(intent(id, 5), "four individually")
	fourth := item("ivory-strip", 50, 1)
	for _, component := range []string{"verbal", "somatic"} {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2], 'false') WHERE id=$1`, f.actor, component)
		f.refused(intent(id, 5), component+" component")
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2], 'true') WHERE id=$1`, f.actor, component)
	}
	staleMaterial := f.request(f.previewIntent(intent(id, 5)), f.actor)
	f.exec(`UPDATE items SET properties=jsonb_set(properties,'{value_gp}','49') WHERE id=$1`, fourth)
	if _, err := en.ConfirmAction(ctx, f.campaign, staleMaterial); err == nil {
		t.Fatal("stale material confirmed")
	}
	f.exec(`UPDATE items SET properties=jsonb_set(properties,'{value_gp}','50') WHERE id=$1`, fourth)
	f.refused(intent(id, 4), "level 5")
	f.refused(intent(uuid.NewString(), 5), "GM ruling")
	before := campaignSnapshot(t, f.campaign)
	preview := f.previewIntent(intent(id, 5))
	text, _ := json.Marshal(preview)
	if !preview.Available || strings.Contains(string(text), "PRIVATE") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %s", text)
	}
	req := f.request(preview, f.actor)
	r.Subjects[0].Summary = "PRIVATE revised crown origin"
	f.must(en.SetLegendLoreRuling(ctx, f.campaign, testUserID, f.actor, r))
	if _, err := en.ConfirmAction(ctx, f.campaign, req); err == nil {
		t.Fatal("stale ruling confirmed")
	}
	req = f.request(f.previewIntent(intent(id, 5)), f.actor)
	f.rollsBack(req, nil, [2]string{"player_characters", "UPDATE"}, [2]string{"items", "UPDATE"}, [2]string{"turn_attempts", "INSERT"})
	restore := rejectHistory(t, "Legend Lore confirmed.")
	snap := campaignSnapshot(t, f.campaign)
	_, err := en.ConfirmAction(ctx, f.campaign, req)
	restore()
	if err == nil || campaignSnapshot(t, f.campaign) != snap {
		t.Fatal("history failed to rollback")
	}
	req, result := f.races(req)
	replay, replayErr := en.ConfirmAction(ctx, f.campaign, req)
	if replayErr != nil || !sameTurnResult(result, replay) {
		t.Fatal("same-ID replay changed")
	}
	cast := receiptAs[srd521.CohortCastReceipt](t, result)
	if cast.TimeAfter-cast.TimeBefore != 600 || cast.SlotsAfter != cast.SlotsBefore-1 || len(cast.Results) != 1 || cast.Results[0].Outcome != "PRIVATE revised crown origin" {
		t.Fatalf("cast: %+v", cast)
	}
	if f.number(`SELECT quantity FROM items WHERE id=$1`, incense) != 1 || f.number(`SELECT COUNT(*) FROM items WHERE player_character_id=$1 AND properties->>'srd521_id'='ivory-strip' AND quantity=1 AND (properties->>'value_gp')::int>=50`, f.actor) != 4 {
		t.Fatal("material ledger")
	}
	if rec := call(owner, "GET", "/action?action_id="+req.ActionID.String(), ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "PRIVATE revised crown origin") {
		t.Fatalf("receipt: %d %s", rec.Code, rec.Body)
	}
	if rec := call(foreign, "GET", "/action?action_id="+req.ActionID.String(), ""); rec.Code < 400 || strings.Contains(rec.Body.String(), "PRIVATE") {
		t.Fatal("foreign receipt")
	}
	var history string
	f.must(testPool.QueryRow(ctx, `SELECT COALESCE(string_agg(llm_response||COALESCE(tool_calls::text,''),' '),'') FROM session_logs WHERE campaign_id=$1`, f.campaign).Scan(&history))
	if strings.Contains(history, "PRIVATE") || strings.Contains(history, "Bronze crown") {
		t.Fatal("public history disclosure")
	}
	f.refill()
	noResult, err := en.ConfirmAction(ctx, f.campaign, f.request(f.previewIntent(intent(unfamous, 5)), f.actor))
	f.must(err)
	noLore := receiptAs[srd521.CohortCastReceipt](t, noResult)
	if noLore.SlotsAfter != noLore.SlotsBefore-1 || !strings.Contains(noLore.Results[0].Outcome, "trombone") || f.number(`SELECT quantity FROM items WHERE id=$1`, incense) != 0 {
		t.Fatalf("nolegend: %+v", noLore)
	}
}
