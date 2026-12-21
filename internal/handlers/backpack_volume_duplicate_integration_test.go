//go:build integration

package handlers_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationNativeBackpackVolumeDuplicate(t *testing.T) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	q := statedb.New(testPool)
	e, err := engine.New(testPool, nil, config.LLMConfig{})
	must(err)
	h := &handlers.ActionHandlers{Engine: e, Logger: log.Default()}
	ch := &handlers.CharacterHandlers{Pool: testPool, Queries: q, Logger: log.Default()}
	campaignRoutes := &handlers.CampaignHandlers{Queries: q, Logger: log.Default()}
	startup := handlers.NewStartupHandlers(&medicineStartupProvider{creationProvider{t: t}}, q, log.Default(), testPool)
	r := chi.NewRouter()
	const secret = "isolated-backpack-volume-duplicate"
	r.Use(auth.NewJWTMiddleware(secret, q, nil).Authenticate)
	r.Post("/start", startup.BuildWorld)
	r.Route("/campaigns/{id}", func(r chi.Router) {
		g := campaignRoutes.CampaignRoutes(r)
		g.Get("/character/action-preview", ch.PreviewAction)
		g.Post("/economy/offers", handlers.AnyRulesWrite, h.OpenOffer)
		g.Post("/rulings/backpack-volume", handlers.AnyRulesWrite, h.DeclareBackpackVolume)
		g.Get("/character/backpacks", ch.ReadBackpacks)
		g.Post("/action/confirm", handlers.AnyRulesWrite, h.ConfirmAction)
	})
	owner, err := auth.GenerateToken(testUserID, secret, time.Hour)
	must(err)
	stranger, err := q.CreateUser(ctx, t.Name()+"-outsider")
	must(err)
	foreign, err := auth.GenerateToken(dbutil.FromPgtype(stranger.ID), secret, time.Hour)
	must(err)
	call := func(method, path, raw, token string, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(raw))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if raw != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, rec.Code, status, rec.Body.String())
		}
		return rec
	}
	var created struct {
		Campaign struct{ ID uuid.UUID } `json:"campaign"`
	}
	draft := `{"name":"Native Backpack Measurement","profile":{"genre":"fantasy","tone":"hopeful","themes":[]},"character_profile":{"name":"Mira","concept":"Human Cleric","background":"Acolyte"},"rules_version":"srd-5.2.1","rules_mode":"crunch"}`
	must(json.Unmarshal(call(http.MethodPost, "/start", draft, owner, 200).Body.Bytes(), &created))
	campaign := created.Campaign.ID
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, campaign) })
	pcs, err := q.GetPlayerCharacterByCampaign(ctx, dbutil.ToPgtype(campaign))
	must(err)
	if len(pcs) != 1 || pcs[0].Level != 1 || !pcs[0].CurrentLocationID.Valid {
		t.Fatalf("ordinary startup: %+v", pcs)
	}
	actor, location := dbutil.FromPgtype(pcs[0].ID), dbutil.FromPgtype(pcs[0].CurrentLocationID)
	prefix := "/campaigns/" + campaign.String()
	preview := func(query string) game.ActionPreview {
		t.Helper()
		var p game.ActionPreview
		raw := call(http.MethodGet, prefix+"/character/action-preview?actor_id="+actor.String()+"&"+query, "", owner, 200)
		must(json.Unmarshal(raw.Body.Bytes(), &p))
		return p
	}
	request := func(p game.ActionPreview) engine.PreparedAction {
		t.Helper()
		if !p.Available {
			t.Fatalf("unavailable: %+v", p)
		}
		return engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent}
	}
	confirm := func(action engine.PreparedAction) *httptest.ResponseRecorder {
		t.Helper()
		return call(http.MethodPost, prefix+"/action/confirm", encodeJSON(t, action), owner, 200)
	}
	buy := func(product, paid string) uuid.UUID {
		t.Helper()
		var offer game.EconomyRecord
		body := encodeJSON(t, game.OfferFacts{LocationID: location, Direction: srd521.OfferSells, Identity: product})
		must(json.Unmarshal(call(http.MethodPost, prefix+"/economy/offers", body, owner, 200).Body.Bytes(), &offer))
		action := request(preview(coinQuery(srd521.TradeBuy, offer.ID.String(), "paid", paid)))
		confirm(action)
		var item uuid.UUID
		must(testPool.QueryRow(ctx, `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties#>>'{srd521_acquisition,receipt}'=$3 AND properties->>'srd521_item'=$4`, campaign, actor, action.ActionID.String(), product).Scan(&item))
		return item
	}
	bag := buy(srd521.BackpackIdentity, "2gp")
	item := buy(srd521.CalligraphersSuppliesIdentity, "10gp")
	measure := func(volume int, token string, status int) {
		t.Helper()
		call(http.MethodPost, prefix+"/rulings/backpack-volume",
			encodeJSON(t, map[string]any{"actor_id": actor, "item_id": item, "unit_volume_milli_cuft": volume}), token, status)
	}
	storedVolume := func() int64 {
		t.Helper()
		var state game.BackpackState
		must(json.Unmarshal(call(http.MethodGet, prefix+"/character/backpacks?actor_id="+actor.String(), "", owner, 200).Body.Bytes(), &state))
		for _, candidate := range state.Gear {
			if candidate.ID == item {
				return candidate.Volume
			}
		}
		t.Fatal("missing measured candidate")
		return 0
	}
	type version struct {
		actor, campaign time.Time
		history         int
	}
	readVersion := func() version {
		t.Helper()
		var v version
		must(testPool.QueryRow(ctx, `SELECT p.updated_at,c.updated_at,
			(SELECT count(*) FROM session_logs WHERE campaign_id=c.id)
			FROM player_characters p JOIN campaigns c ON p.campaign_id=c.id
			WHERE p.id=$1 AND c.id=$2`, actor, campaign).Scan(&v.actor, &v.campaign, &v.history))
		return v
	}
	measure(100, owner, http.StatusNoContent)
	if v := storedVolume(); v != 100 {
		t.Fatalf("signed readback volume = %d, want 100", v)
	}
	query := backpackQuery(bag, item)
	prepared := request(preview(query))
	before := readVersion()
	measure(100, foreign, http.StatusNotFound)
	measure(100, owner, http.StatusNoContent)
	if after := readVersion(); after != before {
		t.Fatalf("same measurement changed timestamps or history: %+v -> %+v", before, after)
	}
	if fresh := preview(query); fresh.ExpectedRevision != prepared.ExpectedRevision {
		t.Fatal("same measurement changed pack revision")
	}
	confirm(prepared)
	packed := readVersion()
	measure(100, owner, http.StatusConflict)
	if readVersion() != packed {
		t.Fatal("packed same measurement wrote state")
	}
	confirm(request(preview(backpackQuery(bag))))

	stale := request(preview(query))
	before = readVersion()
	measure(200, owner, http.StatusNoContent)
	after := readVersion()
	if !after.actor.After(before.actor) || !after.campaign.After(before.campaign) || after.history != before.history+1 {
		t.Fatalf("changed measurement did not advance actor, campaign and history: %+v -> %+v", before, after)
	}
	if v := storedVolume(); v != 200 {
		t.Fatalf("signed readback volume = %d, want 200", v)
	}
	if fresh := preview(query); !fresh.Available || fresh.ExpectedRevision == stale.ExpectedRevision {
		t.Fatal("real measurement change did not replace pack revision")
	}
	call(http.MethodPost, prefix+"/action/confirm", encodeJSON(t, stale), owner, http.StatusConflict)
	if final := readVersion(); final != after {
		t.Fatalf("stale pack changed timestamps or history: %+v -> %+v", after, final)
	}
}
