//go:build integration

package handlers_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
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

func TestIntegrationPurchasedWaterskinClosesActualWaterDay(t *testing.T) {
	f := newCoinFixture(t, fighterStats(t), `{"srd521_gold":0,"srd521_sp":2}`)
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
	const key = "isolated-purchased-day-waterskin"
	token, err := auth.GenerateToken(testUserID, key, time.Hour)
	f.must(err)
	r := chi.NewRouter()
	r.Use(auth.NewJWTMiddleware(key, q, nil).Authenticate)
	r.Route("/campaigns/{id}", func(r chi.Router) {
		campaign := c.CampaignRoutes(r)
		campaign.Get("/rulings/scene", h.RulingScene)
		campaign.Post("/rulings/nutrition-day", handlers.AnyRulesWrite, h.DeclareNutritionDay)
		campaign.Post("/economy/offers", handlers.AnyRulesWrite, h.OpenOffer)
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
	skin, paid := buy("waterskin", "2sp")
	f.wantHolding(srd521.Coins{})
	var unverified uuid.UUID
	f.must(testPool.QueryRow(f.ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties)
SELECT campaign_id,player_character_id,'Unverified skin fixture',item_type,rarity,quantity,properties FROM items WHERE id=$1 RETURNING id`, skin).Scan(&unverified))
	scene := func() game.RulingScene {
		t.Helper()
		var s game.RulingScene
		f.must(json.Unmarshal(callHTTP(http.MethodGet, "/rulings/scene?actor_id="+f.actor.String(), nil, http.StatusOK), &s))
		if s.Nutrition == nil || s.Location == nil {
			t.Fatalf("missing nutrition scene: %+v", s)
		}
		return s
	}
	if choices := scene().Nutrition.Waterskins; len(choices) != 1 || choices[0].ID != skin || choices[0].Quantity != 1 {
		t.Fatalf("expected only one verified native purchase: %+v", choices)
	}
	s := scene()
	yes, pints := true, 8
	d := game.NutritionDeclaration{Actor: f.actor, Location: *s.Location, Revision: s.Nutrition.Revision, WholeDay: &yes, Water: &game.WaterDeclaration{
		Pints: &pints, Source: "Known potable spring in the market", Available: 8, Waterskin: &skin, Fills: []int{4, 4}, Empty: &yes,
	}}
	before := f.snapshot()
	wrong := *d.Water
	wrong.Waterskin = &unverified
	refused := d
	refused.Water = &wrong
	call("/rulings/nutrition-day", refused, http.StatusNotFound)
	wrong = *d.Water
	wrong.Fills = []int{5, 3}
	call("/rulings/nutrition-day", refused, http.StatusUnprocessableEntity)
	wrong = *d.Water
	wrong.Available = 7
	call("/rulings/nutrition-day", refused, http.StatusUnprocessableEntity)
	refused = d
	refused.Location = uuid.New()
	call("/rulings/nutrition-day", refused, http.StatusConflict)
	if f.snapshot() != before {
		t.Fatal("invalid water day changed state")
	}
	first := call("/rulings/nutrition-day", d, http.StatusOK)
	var receipt game.NutritionReceipt
	f.must(json.Unmarshal(first, &receipt))
	w := receipt.Water
	if w == nil || w.Location != *s.Location || w.Exhaustion != nil || w.WaterskinSource == nil || *w.WaterskinSource != paid ||
		w.Declaration.Waterskin == nil || *w.Declaration.Waterskin != skin || w.Declaration.Pints == nil || *w.Declaration.Pints != 8 ||
		w.Declaration.Empty == nil || !*w.Declaration.Empty || !slices.Equal(w.Declaration.Fills, []int{4, 4}) {
		t.Fatalf("wrong authorized completed water intake: %+v", w)
	}
	var qn int
	f.must(testPool.QueryRow(f.ctx, `SELECT quantity FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3`, skin, f.campaign, f.actor).Scan(&qn))
	if qn != 1 {
		t.Fatal("native day close spent the refillable Waterskin")
	}
	committed := f.snapshot()
	if again := call("/rulings/nutrition-day", d, http.StatusOK); !bytes.Equal(first, again) || f.snapshot() != committed {
		t.Fatal("same native water declaration did not replay exactly")
	}
}
