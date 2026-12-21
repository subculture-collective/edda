//go:build integration

package handlers_test

import (
	"bytes"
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

func TestIntegrationPurchasedRationClosesActualNutritionDay(t *testing.T) {
	f := newCoinFixture(t, fighterStats(t), `{"srd521_gold":0,"srd521_sp":25}`)
	_, err := testPool.Exec(f.ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_size}','"small"') WHERE id=$1`, f.actor)
	f.must(err)
	_, err = testPool.Exec(f.ctx, `INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,1,8,0,0) ON CONFLICT(campaign_id) DO NOTHING`, f.campaign)
	f.must(err)
	q := statedb.New(testPool)
	e, err := engine.New(testPool, nil, config.LLMConfig{})
	f.must(err)
	l := log.New(io.Discard)
	h := &handlers.ActionHandlers{Engine: e, Queries: q, Logger: l}
	c := &handlers.CampaignHandlers{Queries: q, Logger: l}
	const key = "isolated-purchased-day-ration"
	token, err := auth.GenerateToken(testUserID, key, time.Hour)
	f.must(err)
	r := chi.NewRouter()
	r.Use(auth.NewJWTMiddleware(key, q, nil).Authenticate)
	r.Route("/campaigns/{id}", func(r chi.Router) {
		campaign := c.CampaignRoutes(r)
		campaign.Get("/rulings/scene", h.RulingScene)
		campaign.Post("/rulings/nutrition-day", handlers.AnyRulesWrite, h.DeclareNutritionDay)
		campaign.Post("/economy/offers", handlers.AnyRulesWrite, h.OpenOffer)
		campaign.Post("/rulings/backpack-volume", handlers.AnyRulesWrite, h.DeclareBackpackVolume)
		campaign.Post("/action/confirm", handlers.AnyRulesWrite, h.ConfirmAction)
	})
	callHTTP := func(method, path string, body any, status int) []byte {
		t.Helper()
		b, err := json.Marshal(body)
		f.must(err)
		req := httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(string(b)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s: HTTP %d, want %d: %s", path, rec.Code, status, rec.Body)
		}
		return rec.Body.Bytes()
	}
	call := func(path string, body any, status int) []byte {
		return callHTTP(http.MethodPost, path, body, status)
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
	buy := func(slug, tender string) (uuid.UUID, uuid.UUID) {
		t.Helper()
		identity := srd521.EquipmentIdentityForSlug(slug)
		var offer game.EconomyRecord
		f.must(json.Unmarshal(call("/economy/offers", map[string]any{"location_id": f.market, "direction": "sells", "identity": identity}, http.StatusOK), &offer))
		req := f.request(f.ready(coinQuery(srd521.TradeBuy, offer.ID.String(), "paid", tender)), uuid.Nil)
		confirm(req, http.StatusOK)
		var id uuid.UUID
		f.must(testPool.QueryRow(f.ctx, `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties->>'srd521_item'=$3 AND properties#>>'{srd521_acquisition,receipt}'=$4`,
			f.campaign, f.actor, identity, req.ActionID.String()).Scan(&id))
		return id, req.ActionID
	}
	bag, _ := buy("backpack", "20sp")
	ration, paid := buy("rations", "5sp")
	f.wantHolding(srd521.Coins{})
	call("/rulings/backpack-volume", map[string]any{"actor_id": f.actor, "item_id": ration, "unit_volume_milli_cuft": 10}, http.StatusNoContent)
	var unverified uuid.UUID
	f.must(testPool.QueryRow(f.ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties)
SELECT campaign_id,player_character_id,'Unverified ration fixture',item_type,rarity,quantity,properties FROM items WHERE id=$1 RETURNING id`, ration).Scan(&unverified))
	scene := func() game.RulingScene {
		t.Helper()
		var s game.RulingScene
		f.must(json.Unmarshal(callHTTP(http.MethodGet, "/rulings/scene?actor_id="+f.actor.String(), nil, http.StatusOK), &s))
		if s.Nutrition == nil || s.Location == nil {
			t.Fatalf("missing nutrition scene: %+v", s)
		}
		return s
	}
	if choices := scene().Nutrition.Rations; len(choices) != 1 || choices[0].ID != ration || choices[0].Quantity != 1 {
		t.Fatalf("expected only one verified native purchase: %+v", choices)
	}
	pack := game.ActionIntent{Kind: srd521.BackpackStore, EntryID: bag.String(), Load: &game.LoadSelection{Items: []uuid.UUID{ration}}}
	confirm(request(pack), http.StatusOK)
	if choices := scene().Nutrition.Rations; len(choices) != 0 {
		t.Fatalf("packed or unverifiable ration listed: %+v", choices)
	}
	pack.Load = &game.LoadSelection{}
	confirm(request(pack), http.StatusOK)
	s := scene()
	yes, half := true, 2
	d := game.NutritionDeclaration{Actor: f.actor, Location: *s.Location, Revision: s.Nutrition.Revision, Quarters: &half, WholeDay: &yes, Discard: &yes, Item: &ration}
	refused := d
	refused.Item = &unverified
	before := f.snapshot()
	call("/rulings/nutrition-day", refused, http.StatusNotFound)
	if f.snapshot() != before {
		t.Fatal("unverified selection changed state")
	}
	first := call("/rulings/nutrition-day", d, http.StatusOK)
	var receipt game.NutritionReceipt
	f.must(json.Unmarshal(first, &receipt))
	if receipt.Quarters != half || receipt.Discarded != 2 || receipt.RationID == nil || *receipt.RationID != ration || receipt.RationSource == nil || *receipt.RationSource != paid {
		t.Fatalf("wrong signed consumption accounting: %+v", receipt)
	}
	var count int
	f.must(testPool.QueryRow(f.ctx, `SELECT count(*) FROM items WHERE id=$1`, ration).Scan(&count))
	if count != 0 {
		t.Fatal("native closure did not consume the exact bought ration")
	}
	committed := f.snapshot()
	if again := call("/rulings/nutrition-day", d, http.StatusOK); !bytes.Equal(first, again) || f.snapshot() != committed {
		t.Fatal("same declaration did not replay exactly")
	}
}
