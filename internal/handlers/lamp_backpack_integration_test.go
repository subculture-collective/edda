//go:build integration

package handlers_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationPurchasedLampRequiresExposedGear(t *testing.T) {
	f := newCoinFixture(t, fighterStats(t), `{"srd521_gold":0,"srd521_sp":31}`)
	q := statedb.New(testPool)
	e, err := engine.New(testPool, nil, config.LLMConfig{})
	f.must(err)
	l := log.New(io.Discard)
	h := &handlers.ActionHandlers{Engine: e, Queries: q, Logger: l}
	c := &handlers.CampaignHandlers{Queries: q, Logger: l}
	const key = "isolated-purchased-lamp-custody"
	token, err := auth.GenerateToken(testUserID, key, time.Hour)
	f.must(err)
	r := chi.NewRouter()
	r.Use(auth.NewJWTMiddleware(key, q, nil).Authenticate)
	r.Route("/campaigns/{id}", func(r chi.Router) {
		campaign := c.CampaignRoutes(r)
		campaign.Post("/economy/offers", handlers.AnyRulesWrite, h.OpenOffer)
		campaign.Post("/rulings/backpack-volume", handlers.AnyRulesWrite, h.DeclareBackpackVolume)
		campaign.Post("/action/confirm", handlers.AnyRulesWrite, h.ConfirmAction)
	})
	call := func(path string, body any, status int) []byte {
		t.Helper()
		b, err := json.Marshal(body)
		f.must(err)
		req := httptest.NewRequest(http.MethodPost, "/campaigns/"+f.campaign.String()+path, strings.NewReader(string(b)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s: HTTP %d, want %d: %s", path, rec.Code, status, rec.Body)
		}
		return rec.Body.Bytes()
	}
	prepare := func(intent game.ActionIntent) *game.ActionPreview {
		t.Helper()
		intent.ActorID = f.actor
		c, pc, err := game.ReadActionSnapshot(f.ctx, testPool, f.campaign, f.actor, testUserID, false)
		f.must(err)
		plan, err := game.PrepareStoredAction(f.ctx, testPool, c, pc, intent, false)
		f.must(err)
		return plan.Preview
	}
	request := func(intent game.ActionIntent) engine.PreparedAction {
		t.Helper()
		preview := prepare(intent)
		if !preview.Available || preview.ExpectedRevision == "" {
			t.Fatalf("should be available: %+v", preview)
		}
		return f.request(preview, uuid.Nil)
	}
	confirm := func(req engine.PreparedAction, status int) []byte {
		return call("/action/confirm", req, status)
	}
	buy := func(slug, tender string) uuid.UUID {
		t.Helper()
		identity := srd521.EquipmentIdentityForSlug(slug)
		var offer game.EconomyRecord
		f.must(json.Unmarshal(call("/economy/offers", map[string]any{"location_id": f.market, "direction": "sells", "identity": identity}, http.StatusOK), &offer))
		req := f.request(f.ready(coinQuery(srd521.TradeBuy, offer.ID.String(), "paid", tender)), uuid.Nil)
		confirm(req, http.StatusOK)
		var id uuid.UUID
		f.must(testPool.QueryRow(f.ctx, `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties->>'srd521_item'=$3 AND properties#>>'{srd521_acquisition,receipt}'=$4`,
			f.campaign, f.actor, identity, req.ActionID.String()).Scan(&id))
		return id
	}
	bag, lamp := buy("backpack", "20sp"), buy("lamp", "5sp")
	tool, oil := buy("tinderbox", "5sp"), buy("oil", "1sp")
	f.wantHolding(srd521.Coins{})
	for _, id := range []uuid.UUID{lamp, tool, oil} {
		call("/rulings/backpack-volume", map[string]any{"actor_id": f.actor, "item_id": id, "unit_volume_milli_cuft": 20}, http.StatusNoContent)
	}
	pack := func(ids ...uuid.UUID) {
		t.Helper()
		intent := game.ActionIntent{Kind: srd521.BackpackStore, EntryID: bag.String(), Load: &game.LoadSelection{Items: ids}}
		confirm(request(intent), http.StatusOK)
	}
	ignite := lampIntent(lamp, true)
	stale := request(ignite)
	deny := func(id uuid.UUID, reason string) {
		t.Helper()
		pack(id)
		before := campaignSnapshot(t, f.campaign)
		p := prepare(ignite)
		if p.Available || !strings.Contains(p.Reason, reason) || campaignSnapshot(t, f.campaign) != before {
			t.Fatalf("wrong packed refusal for %s: %+v", id, p)
		}
		confirm(stale, http.StatusConflict)
		if campaignSnapshot(t, f.campaign) != before {
			t.Fatal("stale ignition changed shared state")
		}
	}
	deny(lamp, "container")
	deny(tool, "carried Tinderbox")
	deny(oil, "flask of Oil")
	pack()
	use := request(ignite)
	got := confirm(use, http.StatusOK)
	again := confirm(use, http.StatusOK)
	state, err := e.GetActionReceipt(f.ctx, f.campaign, use.ActionID)
	f.must(err)
	receipt := receiptAs[srd521.ItemReceipt](t, state.Result)
	oilRows := f.count(`SELECT count(*) FROM items WHERE id=$1`, oil)
	toolQty := f.count(`SELECT quantity FROM items WHERE id=$1`, tool)
	if !jsonEqual(t, json.RawMessage(got), json.RawMessage(again)) ||
		receipt.Lamp == nil || !receipt.Lamp.OilFlaskUsed || receipt.Lamp.After.Remaining != srd521.LampFuelSeconds ||
		receipt.Lamp.After.LitAt == nil || oilRows != 0 || toolQty != 1 {
		t.Fatalf("wrong ignition/replay: lamp=%+v oil rows=%d Tinderbox quantity=%d; %s / %s", receipt.Lamp, oilRows, toolQty, got, again)
	}
	extinguish := lampIntent(lamp, false)
	extinguishDraft := request(extinguish)
	pack(lamp)
	if p := prepare(extinguish); p.Available || !strings.Contains(p.Reason, "container") {
		t.Fatalf("packed lamp was available to extinguish: %+v", p)
	}
	confirm(extinguishDraft, http.StatusConflict)
	pack()
	confirm(request(extinguish), http.StatusOK)
}
