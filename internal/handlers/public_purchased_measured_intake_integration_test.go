//go:build integration

package handlers_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"slices"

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

func TestIntegrationPublicAcolytePurchasedMeasuredIntake(t *testing.T) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	q := statedb.New(testPool)
	dice := &fallFaces{}
	e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(dice))
	must(err)
	logger := log.Default()
	h := &handlers.ActionHandlers{Engine: e, Queries: q, Logger: logger}
	c := &handlers.CampaignHandlers{Queries: q, Logger: logger}
	characters := &handlers.CharacterHandlers{Queries: q, Pool: testPool, Logger: logger}
	provider := &creationProvider{t: t}
	startup := handlers.NewStartupHandlers(provider, q, logger, testPool)
	const key = "isolated-public-acolyte-measured-intake"
	r := chi.NewRouter()
	r.Use(auth.NewJWTMiddleware(key, q, nil).Authenticate)
	r.Post("/campaigns/start/world", startup.BuildWorld)
	r.Route("/campaigns/{id}", func(r chi.Router) {
		campaign := c.CampaignRoutes(r)
		campaign.Get("/rulings/scene", h.RulingScene)
		campaign.Get("/character/action-preview", characters.PreviewAction)
		campaign.Post("/economy/offers", handlers.AnyRulesWrite, h.OpenOffer)
		campaign.Post("/action/confirm", handlers.AnyRulesWrite, h.ConfirmAction)
		campaign.Post("/rulings/nutrition-day", handlers.AnyRulesWrite, h.DeclareNutritionDay)
	})
	owner, err := auth.GenerateToken(testUserID, key, time.Hour)
	must(err)

	call := func(method, path, token string, body any, want int) []byte {
		t.Helper()
		raw, err := json.Marshal(body)
		must(err)
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, rec.Code, want, rec.Body.String())
		}
		return rec.Body.Bytes()
	}
	// The offline provider supplies ordinary native world generation's starting
	// Gate scene only. Shop offers and the known water source are explicit signed
	// owner rulings; the test does not inject size, coins, items, or time.
	var created struct {
		Campaign struct {
			ID uuid.UUID `json:"id"`
		} `json:"campaign"`
	}
	start := json.RawMessage(`{"name":"Public purchased food and water","profile":{"genre":"fantasy","tone":"hopeful","themes":[]},"character_profile":{"name":"Mira","concept":"Human Cleric","background":"Acolyte"},"human_size":"medium","rules_version":"srd-5.2.1","rules_mode":"crunch"}`)
	must(json.Unmarshal(call("POST", "/campaigns/start/world", owner, start, 200), &created))
	campaign := created.Campaign.ID
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, campaign) })
	pcs, err := q.GetPlayerCharacterByCampaign(ctx, dbutil.ToPgtype(campaign))
	must(err)
	if len(pcs) != 1 || pcs[0].Level != 1 || srd521.CharacterSize(pcs[0].Stats) != "medium" || !pcs[0].CurrentLocationID.Valid {
		t.Fatalf("ordinary startup: %+v", pcs)
	}
	actor, location := dbutil.FromPgtype(pcs[0].ID), dbutil.FromPgtype(pcs[0].CurrentLocationID)
	base := "/campaigns/" + campaign.String()
	scene := func() *game.NutritionPlan {
		t.Helper()
		var result game.RulingScene
		must(json.Unmarshal(call("GET", base+"/rulings/scene?actor_id="+actor.String(), owner, nil, 200), &result))
		if result.Nutrition == nil || result.Location == nil || *result.Location != location {
			t.Fatalf("native nutrition scene unavailable: %+v", result)
		}
		return result.Nutrition
	}
	before := scene()
	if before.Day != 1 || len(before.Rations) != 0 || len(before.Waterskins) != 0 {
		t.Fatalf("unexpected unpurchased eligible inventory: %+v", before)
	}
	holding := func() int64 {
		t.Helper()
		coins, reason, err := game.ReadCoinHolding(ctx, testPool, campaign, actor, false)
		must(err)
		if coins == nil || reason != "" {
			t.Fatalf("no ordinary starting coin holding: %s", reason)
		}
		value, err := coins.Coins.ValueCP()
		must(err)
		return value
	}
	startingCP := holding()
	buy := func(slug, paid, change string, price int) (uuid.UUID, uuid.UUID) {
		t.Helper()
		identity := srd521.EquipmentIdentityForSlug(slug)
		var offer game.EconomyRecord
		must(json.Unmarshal(call("POST", base+"/economy/offers", owner, map[string]any{
			"location_id": location, "direction": "sells", "identity": identity,
		}, 200), &offer))
		path := base + "/character/action-preview?actor_id=" + actor.String() + "&" + coinQuery(srd521.TradeBuy, offer.ID.String(), "paid", paid, "change", change)
		var p game.ActionPreview
		must(json.Unmarshal(call("GET", path, owner, nil, 200), &p))
		if !p.Available || p.ExpectedRevision == "" {
			t.Fatalf("native price/tender refused for %s: %+v", slug, p)
		}
		req := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent}
		call("POST", base+"/action/confirm", owner, req, 200)
		var item uuid.UUID
		must(testPool.QueryRow(ctx, `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity=1
			  AND properties->>'srd521_item'=$3 AND properties#>>'{srd521_acquisition,kind}'='purchase'
			  AND properties#>>'{srd521_acquisition,receipt}'=$4 AND properties#>>'{srd521_acquisition,price_cp}'=$5`,
			campaign, actor, identity, req.ActionID.String(), fmt.Sprint(price)).Scan(&item))
		return item, req.ActionID
	}
	waterskin, waterPaid := buy("waterskin", "1gp", "8sp", 20)
	ration, foodPaid := buy("rations", "5sp", "", 50)
	if holding() != startingCP-70 {
		t.Fatal("market did not collect the exact total")
	}
	plan := scene()
	if plan.Day != 1 || len(plan.Rations) != 1 || plan.Rations[0].ID != ration ||
		len(plan.Waterskins) != 1 || plan.Waterskins[0].ID != waterskin {
		t.Fatalf("exact purchases not prepared at current scene: %+v", plan)
	}
	yes, wholeRation, pints := true, 4, 8
	d := game.NutritionDeclaration{Actor: actor, Location: location, Revision: plan.Revision, Quarters: &wholeRation, WholeDay: &yes, Item: &ration, Water: &game.WaterDeclaration{
		Pints: &pints, Source: "Known potable spring at the Gate", Available: 8, Waterskin: &waterskin, Fills: []int{4, 4}, Empty: &yes,
	}}
	path := base + "/rulings/nutrition-day"
	wrong := *d.Water
	wrong.Fills = []int{5, 3}
	invalid := d
	invalid.Water = &wrong
	call("POST", path, owner, invalid, 422)
	if observed := scene(); observed.Day != 1 || observed.Revision != plan.Revision {
		t.Fatalf("invalid water measurement changed the combined food/day plan")
	}
	raw := call("POST", path, owner, d, 200)
	var receipt game.NutritionReceipt
	must(json.Unmarshal(raw, &receipt))
	w := receipt.Water
	if receipt.Day != 1 || receipt.TimeBefore != 28800 || receipt.TimeAfter != 86400 ||
		receipt.Quarters != 4 || receipt.Discarded != 0 || receipt.RationID == nil || *receipt.RationID != ration ||
		receipt.RationSource == nil || *receipt.RationSource != foodPaid || receipt.Check != nil || receipt.Exhaustion != nil ||
		w == nil || w.Location != location || w.WaterskinSource == nil || *w.WaterskinSource != waterPaid ||
		w.Declaration.Waterskin == nil || *w.Declaration.Waterskin != waterskin || w.Declaration.Pints == nil ||
		*w.Declaration.Pints != 8 || !slices.Equal(w.Declaration.Fills, []int{4, 4}) || w.Exhaustion != nil || dice.calls != 0 {
		t.Fatalf("wrong private measured-intake receipt: %s", raw)
	}
	if replay := call("POST", path, owner, d, 200); !bytes.Equal(raw, replay) {
		t.Fatal("combined day did not replay exactly")
	}
	after := scene()
	_, pc, err := game.ReadActionSnapshot(ctx, testPool, campaign, actor, testUserID, false)
	must(err)
	exhaustion, err := srd521.DecodeExhaustion(pc.Stats)
	must(err)
	if after.Day != 2 || !after.Tracked || !after.WaterTracked || len(after.Rations) != 0 ||
		len(after.Waterskins) != 1 || after.Waterskins[0].ID != waterskin || after.Waterskins[0].Quantity != 1 ||
		pc.HP != int(pcs[0].Hp) || len(exhaustion.Levels) != 0 || holding() != startingCP-70 {
		t.Fatalf("combined close didn't advance once, consume only Rations, preserve Waterskin and leave HP/Exhaustion alone")
	}
	var public string
	must(testPool.QueryRow(ctx, `SELECT llm_response FROM session_logs WHERE campaign_id=$1 AND input_type='meta' AND llm_response LIKE 'GM ruling: one explicitly tracked daily intake%'`, campaign).Scan(&public))
	if public != "GM ruling: one explicitly tracked daily intake owner was settled." {
		t.Fatal("private intake result leaked", public)
	}
}
