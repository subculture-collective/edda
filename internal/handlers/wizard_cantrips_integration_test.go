//go:build integration

package handlers_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func cantripTable(t *testing.T, class string) *featureTable {
	t.Helper()
	f := newResourceTable(t, class, 3, 16)
	spells := []string{srd521.MageHandSpell, srd521.DancingLightsSpell}
	if class == "wizard" {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,spellbook,cantrips}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, append(spells, "light")))
		spells = nil
	}
	f.entitleCasting(spells, nil)
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	return f
}

func putCantripRuling(t *testing.T, f *featureTable, user uuid.UUID, body any) int {
	t.Helper()
	q := statedb.New(testPool)
	logger := log.New(io.Discard)
	c := &handlers.CampaignHandlers{Queries: q, Logger: logger}
	a := &handlers.ActionHandlers{Queries: q, Engine: f.featureEngine(), Logger: logger}
	router := chi.NewRouter()
	router.Use(auth.NewNoOpMiddleware(user).Authenticate)
	router.Route("/campaigns/{id}", func(r chi.Router) {
		c.CampaignRoutes(r).Put("/character/cantrip-ruling", handlers.AnyRulesWrite, a.SetCantripRuling)
	})
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/campaigns/"+f.campaign.String()+"/character/cantrip-ruling", strings.NewReader(encodeJSON(t, body))))
	if w.Code != http.StatusNoContent {
		t.Logf("ruling %d: %s", w.Code, w.Body.String())
	}
	return w.Code
}

func confirmCantrip(t *testing.T, f *featureTable, entry, cost string, world bool) srd521.CohortCastReceipt {
	t.Helper()
	before := campaignSnapshot(t, f.campaign)
	p := f.cast(entry, 0)
	tui, err := f.featureEngine().PreviewSpellCohort(t.Context(), f.campaign, entry, 0)
	f.must(err)
	if !p.Available || !tui.Available || p.ExpectedRevision != tui.ExpectedRevision || !slices.Equal(p.Options, tui.Options) || !slices.Equal(p.Costs, []game.ActionCost{{ResourceID: cost, Amount: 1}}) || !slices.Equal(p.Costs, tui.Costs) || len(p.Targets) != 1 || p.Targets[0].ID != f.actor || strings.Contains(encodeJSON(t, p), "unpublished vault") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("inert preview %s: %+v / %+v", entry, p, tui)
	}
	req := f.request(p, f.actor)
	foreign := req
	foreign.TargetID = uuid.New()
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, foreign); err == nil || campaignSnapshot(t, f.campaign) != before {
		t.Fatal("accepted foreign target")
	}
	f.rollsBack(req, nil, actionStages...)
	if world {
		f.rollsBack(req, nil, [2]string{"npcs", "UPDATE"})
	}
	req, result := f.races(req)
	f.replays(req, result)
	if f.number(`SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND (tool_calls::text LIKE '%"mage_hand"%' OR tool_calls::text LIKE '%"dancing_lights"%' OR tool_calls::text LIKE '%unpublished vault%')`, f.campaign) != 0 {
		t.Fatal("private placement in public history")
	}
	got := receiptAs[srd521.CohortCastReceipt](t, result)
	if got.Spell+":"+got.Choice != entry || got.SlotLevel != 0 || got.SlotsBefore != got.SlotsAfter || strings.Contains(encodeJSON(t, result.AppliedToolCalls), "unpublished vault") {
		t.Fatalf("%+v", got)
	}
	return got
}

func TestIntegrationMageHand(t *testing.T) {
	f := cantripTable(t, "wizard")
	door := f.addDoor("Oak door", true)
	facts := func(locked bool) {
		f.doorFacts(door, f.actor, fmt.Sprintf(`"hidden":false,"state":"closed","locked":%t,"distance_feet":25`, locked))
	}
	facts(false)
	rule := game.MageHandRuling{Actor: f.actor, Location: f.location(), PointDistance: 5, ClearPath: true}
	declare := func() {
		t.Helper()
		if putCantripRuling(t, f, testUserID, map[string]any{"mage_hand": rule}) != 204 {
			t.Fatal("valid ruling refused")
		}
	}
	before := campaignSnapshot(t, f.campaign)
	if putCantripRuling(t, f, uuid.New(), map[string]any{"mage_hand": rule}) == 204 || campaignSnapshot(t, f.campaign) != before {
		t.Fatal("foreign ruling")
	}
	const manifest = "mage-hand:manifest"
	const control = "mage-hand:control-hand"
	if p := f.cast(manifest, 0); !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.actor {
		t.Fatalf("without a ruled point: %+v", p)
	}
	declare()
	if f.cast(manifest, 1).Available || f.cast(control, 0).Available || f.cast("mage-hand:use", 0).Available {
		t.Fatal("invalid slot, absent hand or missing object")
	}
	first := confirmCantrip(t, f, manifest, "magic-action", false)
	if f.cast(control, 0).Available {
		t.Fatal("free control at the casting instant")
	}
	if first.MageHand == nil || first.MageHand.End != first.TimeBefore+60 || first.After != nil {
		t.Fatalf("manifest %+v", first)
	}
	f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,1,8,0,6) ON CONFLICT(campaign_id) DO UPDATE SET second=6`, f.campaign)
	rule.PointDistance, rule.MoveFeet, rule.Operation, rule.Object = 25, 20, game.MageHandOpenDoor, door
	declare()
	stale := f.request(f.cast(control, 0), f.actor)
	facts(true)
	before = campaignSnapshot(t, f.campaign)
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) || campaignSnapshot(t, f.campaign) != before || f.cast(control, 0).Available {
		t.Fatalf("changed lock: %v", err)
	}
	facts(false)
	moved := confirmCantrip(t, f, control, "magic-action", true)
	if moved.MageHand == nil || moved.MageHand.Cast != first.MageHand.Cast || moved.MageHand.End != first.MageHand.End || moved.MageHand.Distance != 25 || f.doorState(door) != "open" {
		t.Fatalf("control %+v", moved)
	}
	facts(false)
	rule.MoveFeet = 0
	declare()
	f.exec(`UPDATE campaign_time SET minute=1,second=0 WHERE campaign_id=$1`, f.campaign)
	if f.cast(control, 0).Available {
		t.Fatal("expired hand")
	}
	recast := confirmCantrip(t, f, "mage-hand:use", "magic-action", true)
	if recast.MageHand == nil || recast.MageHand.Cast == first.MageHand.Cast || f.doorState(door) != "open" {
		t.Fatal("new hand did not replace prior cast")
	}
}

func TestIntegrationDancingLights(t *testing.T) {
	f := cantripTable(t, "sorcerer")
	f.act(combat.EncounterStart, "", f.target, 18, 2)
	yes := true
	rule := game.DancingLightsRuling{Actor: f.actor, Location: f.location(), Mode: "lights", ClearPath: &yes, Lights: []int{5, 15, 25, 45}}
	declare := func() {
		t.Helper()
		if putCantripRuling(t, f, testUserID, map[string]any{"dancing_lights": rule}) != 204 {
			t.Fatal("placement refused")
		}
	}
	declare()
	first := confirmCantrip(t, f, "dancing-lights:lights", "magic-action", false)
	if first.DancingLights == nil || first.DancingLights.Points != 4 || first.DancingLights.Dim != 10 || first.After == nil || first.After.ExpiresAt != first.TimeAfter+60 || f.encounter().Budget.Action || !f.encounter().Budget.BonusAction {
		t.Fatalf("cast %+v", first)
	}
	rule.Lights = []int{50, 60, 70, 90}
	declare()
	moved := confirmCantrip(t, f, "dancing-lights:move-lights", "bonus-action", false)
	if moved.DancingLights == nil || moved.DancingLights.Cast != first.DancingLights.Cast || moved.DancingLights.Expires != first.After.ExpiresAt || f.encounter().Budget.BonusAction {
		t.Fatalf("move %+v", moved)
	}
	if f.cast("dancing-lights:move-lights", 0).Available {
		t.Fatal("free second move")
	}
}

func TestIntegrationMageHandRange(t *testing.T) {
	f := cantripTable(t, "sorcerer")
	f.act(combat.EncounterStart, "", f.target, 18, 2)
	rule := game.MageHandRuling{Actor: f.actor, Location: f.location(), PointDistance: 30, ClearPath: true}
	en := f.featureEngine()
	f.must(en.DeclareMageHand(t.Context(), f.campaign, testUserID, rule))
	confirmCantrip(t, f, "mage-hand:manifest", "magic-action", false)
	if f.encounter().Budget.Action || f.cast("mage-hand:control-hand", 0).Available {
		t.Fatal("free second action")
	}
	f.act(combat.EncounterRetreat, "", uuid.Nil)
	if f.number(`SELECT (stats ? 'srd521_mage_hand')::int FROM player_characters WHERE id=$1`, f.actor) != 0 {
		t.Fatal("hand followed the caster beyond 30 feet")
	}
	f.act(combat.EncounterApproach, "", uuid.Nil)
	f.must(en.DeclareMageHand(t.Context(), f.campaign, testUserID, rule))
	if f.cast("mage-hand:control-hand", 0).Available {
		t.Fatal("returning revived a vanished hand")
	}
}

func TestIntegrationDancingLightsForm(t *testing.T) {
	f := cantripTable(t, "wizard")
	yes := true
	rule := game.DancingLightsRuling{Actor: f.actor, Location: f.location(), Mode: "form", ClearPath: &yes, Lights: []int{120}}
	en := f.featureEngine()
	f.must(en.DeclareDancingLights(t.Context(), f.campaign, testUserID, rule))
	if p := f.cast("dancing-lights:lights", 0); !p.Available || p.Targets[0].ID != f.actor {
		t.Fatalf("lights without a ruling: %+v", p)
	}
	first := confirmCantrip(t, f, "dancing-lights:form", "magic-action", false)
	if first.DancingLights == nil || first.DancingLights.Mode != "form" || first.DancingLights.Points != 1 {
		t.Fatal("missing humanlike form")
	}
	hand := game.MageHandRuling{Actor: f.actor, Location: f.location(), PointDistance: 10, ClearPath: true}
	f.must(en.DeclareMageHand(t.Context(), f.campaign, testUserID, hand))
	second := confirmCantrip(t, f, "mage-hand:manifest", "magic-action", false)
	if second.After == nil || second.After.ID != first.After.ID {
		t.Fatal("Mage Hand displaced Dancing Lights concentration")
	}
	f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,1,8,1,0) ON CONFLICT(campaign_id) DO UPDATE SET minute=1,second=0`, f.campaign)
	f.must(en.DeclareDancingLights(t.Context(), f.campaign, testUserID, rule))
	if f.cast("dancing-lights:move-lights", 0).Available {
		t.Fatal("expired lights moved")
	}
}

func TestIntegrationDancingLightsSight(t *testing.T) {
	f := cantripTable(t, "sorcerer")
	f.facts(`"distance_feet":15,"line_of_sight":true,"cover":"none","light":"dark","obscurement":"none"`)
	f.senses(`{"darkvision_feet":0}`)
	if f.sight(f.target).Available {
		t.Fatal("saw the unlit target")
	}
	yes := true
	r := game.DancingLightsRuling{Actor: f.actor, Location: f.location(), Mode: "lights", Lights: []int{15, 25}, ClearPath: &yes, Targets: []game.DancingLightTarget{{ID: f.target, Position: 15}}}
	en := f.featureEngine()
	declare := func() { t.Helper(); f.must(en.DeclareDancingLights(t.Context(), f.campaign, testUserID, r)) }
	declare()
	confirmCantrip(t, f, "dancing-lights:lights", "magic-action", false)
	check := func() {
		t.Helper()
		p := f.sight(f.target)
		if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Disadvantage") || !strings.Contains(strings.Join(p.Options, " "), "Dancing Lights") {
			t.Fatalf("expected dim light: %+v", p)
		}
	}
	check()
	r.Lights = []int{76, 86}
	declare()
	if f.cast("dancing-lights:move-lights", 0).Available {
		t.Fatal("allowed 61-foot move")
	}
	r.Lights = []int{25, 35}
	declare()
	confirmCantrip(t, f, "dancing-lights:move-lights", "bonus-action", false)
	check()
	f.exec(`UPDATE player_characters SET stats=stats#-'{srd521,casting,concentration}' WHERE id=$1`, f.actor)
	if f.sight(f.target).Available || f.cast("dancing-lights:move-lights", 0).Available {
		t.Fatal("light survived concentration loss")
	}
}

func TestIntegrationMageHandObjects(t *testing.T) {
	f := cantripTable(t, "wizard")
	env := &circleEnv{t: t, campaign: f.campaign, location: f.location(), mira: f.actor, known: []uuid.UUID{f.target}}
	object := env.object("unpublished vault", 10, false, false)
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_object,magical}','false') WHERE id=$1`, object)
	f.exec(`UPDATE items SET properties=jsonb_set(properties,'{srd521_mage_hand}',jsonb_build_object('object_id',$2::uuid,'weight_pounds',10)) WHERE id=$1`, f.weapon, object)
	r := game.MageHandRuling{Actor: f.actor, Location: f.location(), PointDistance: 10, ClearPath: true, Object: object}
	for _, test := range []struct {
		op, facts, field string
		want             bool
	}{
		{game.MageHandOpenContainer, `"locked":false,"open":false`, "open", true},
		{game.MageHandStow, `"open":true,"stored":false`, "stored", true},
		{game.MageHandRetrieve, `"open":true,"stored":true`, "stored", false},
		{game.MageHandPour, `"poured":false`, "poured", true},
	} {
		r.Operation = test.op
		f.must(f.featureEngine().DeclareMageHand(t.Context(), f.campaign, testUserID, r))
		facts := test.facts
		if test.op != game.MageHandOpenContainer {
			facts += fmt.Sprintf(`,"item_id":"%s"`, f.weapon)
		}
		set := func(weight int) {
			raw := fmt.Sprintf(`{"profile":"mage-hand-object-v1","operation":"%s","weight_pounds":%d,%s}`, test.op, weight, facts)
			f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_mage_hand}',$2::jsonb) WHERE id=$1`, object, raw)
		}
		set(11)
		if f.cast("mage-hand:use", 0).Available {
			t.Fatal("allowed 11 pounds")
		}
		set(10)
		got := confirmCantrip(t, f, "mage-hand:use", "magic-action", true)
		if got.MageHand == nil || got.MageHand.Operation != test.op || f.number(`SELECT ((properties->'srd521_mage_hand'->>$2)::boolean=$3)::int FROM npcs WHERE id=$1`, object, test.field, test.want) != 1 || f.cast("mage-hand:use", 0).Available {
			t.Fatalf("object operation %s", test.op)
		}
	}
}
