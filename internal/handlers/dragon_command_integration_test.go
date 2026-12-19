//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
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

func dragonEncounter(t *testing.T, slot int) (*featureTable, uuid.UUID) {
	t.Helper()
	f := newSorcererChoiceTable(t, 13, map[string]any{"subclass": srd521.DraconicSorcery})
	f.openFoe()
	env := circleEnv{mira: f.actor, location: f.location()}
	facts := env.targetRuling(5, "none", false)
	facts["max_hp"], facts["dexterity_save_modifier"] = 100, 0
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, f.target, encodeJSON(t, facts))
	yes, dist := true, 10
	d := srd521.DragonPlacement{SanctumCube: srd521.SanctumCube{Location: f.location(), Point: uuid.New(), Corner: []int{10, 0, 0}, Side: 10}, Distance: &dist, ClearPath: &yes, Visible: &yes, Unoccupied: &yes}
	f.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Dragon ornament','misc','common',1,'{"srd521_id":"dragon-engraved-object","value_gp":500}')`, f.campaign, f.actor)
	f.must(f.featureEngine().SetSummonDragonPlacement(t.Context(), f.campaign, testUserID, f.actor, d))
	for _, bad := range []string{"summon-dragon", "summon-dragon:fire", "summon-dragon:thunder-cold", "summon-dragon:fire-force"} {
		if f.cast(bad, slot).Available {
			t.Fatalf("accepted %s", bad)
		}
	}
	p := f.cast("summon-dragon:cold-fire", slot)
	cast := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, d.Point)))
	id := uuid.MustParse(cast.Results[0].TargetID)
	start := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
	if !start.Available || !strings.Contains(strings.Join(start.Options, " "), "Draconic Spirit") {
		t.Fatalf("start %+v", start)
	}
	req := f.request(start, f.target)
	res := f.roll(req, 18, 1)
	f.replays(req, res)
	e := f.encounter()
	var public struct {
		Turn game.DragonScene `json:"dragon_turn"`
	}
	f.must(json.Unmarshal(res.AppliedToolCalls[0].Result, &public))
	if public.Turn.Actor != f.actor || public.Turn.Encounter != e.ID || public.Turn.Spirit != id || public.Turn.Round != e.Round {
		t.Fatal("missing scene identifiers")
	}
	if len(e.Actors) != 3 || e.Actors[1].ID != id || e.Actors[1].Initiative != e.Actors[0].Initiative || e.Actors[1].InitiativeDie != 0 || e.DragonSpirit() == nil {
		t.Fatalf("initiative %+v", e.Actors)
	}
	m := e.DragonSpirit().Foe.Dragon
	if m.Caster != f.actor || m.Resistance != "cold" || m.Breath != "fire" || m.Slot != slot {
		t.Fatalf("manifest %+v", m)
	}
	return f, id
}

func TestIntegrationDraconicSpiritCommand(t *testing.T) {
	f, id := dragonEncounter(t, 5)
	en := f.featureEngine()
	ctx := t.Context()
	e := f.encounter()
	scene := game.DragonScene{Actor: f.actor, Spirit: id, Encounter: e.ID, Round: e.Round, Clear: true, AvoidFeet: 10}
	if putDragonScene(t, f, testUserID, scene) != http.StatusNoContent {
		t.Fatal("cannot set scene")
	}
	result := f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	a := f.actor2(id)
	if !a.Dodging || *a.Foe.Space.DistanceFeet != 20 || !strings.Contains(result.Narrative, "Dodge") {
		t.Fatal(result.Narrative)
	}
	attack := game.ActionIntent{Kind: combat.EncounterCommandDragon, EntryID: "attack"}
	f.refused(attack, "ruling")
	e = f.encounter()
	feet := 10
	scene = game.DragonScene{Actor: f.actor, Spirit: id, Encounter: e.ID, Round: e.Round, Target: f.target, RendFeet: &feet, Clear: true, Complete: true, Cone: []game.DragonConeMember{{ID: f.target, Feet: &feet}}}
	before := campaignSnapshot(t, f.campaign)
	if putDragonScene(t, f, uuid.New(), scene) != http.StatusNotFound {
		t.Fatal("foreign owner")
	}
	foreign := scene
	foreign.Actor = uuid.New()
	if putDragonScene(t, f, testUserID, foreign) != http.StatusNotFound || campaignSnapshot(t, f.campaign) != before {
		t.Fatal("foreign actor")
	}
	for _, bad := range []int{11, 31, -1} {
		feet = bad
		if en.SetDragonScene(ctx, f.campaign, testUserID, scene) == nil || campaignSnapshot(t, f.campaign) != before {
			t.Fatal("invalid ruling accepted")
		}
	}
	feet = 10
	f.must(en.SetDragonScene(ctx, f.campaign, testUserID, scene))
	stale := f.request(f.previewIntent(attack), uuid.Nil)
	feet = 9
	f.must(en.SetDragonScene(ctx, f.campaign, testUserID, scene))
	before = campaignSnapshot(t, f.campaign)
	if _, err := en.ConfirmAction(ctx, f.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("stale: %v", err)
	}
	p := f.previewIntent(attack)
	tui, err := en.PreviewDragonCommand(ctx, f.campaign, "attack")
	f.must(err)
	if !tui.Available || p.ExpectedRevision != tui.ExpectedRevision || !slices.Equal(p.Options, tui.Options) || len(p.Costs) != 0 || len(p.Targets) != 0 || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview %+v / %+v", p, tui)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, [2]string{"srd521_private_encounter_snapshots", "INSERT"}, [2]string{"session_logs", "INSERT"})
	req, res := f.races(request)
	f.replays(req, res)
	e = f.encounter()
	if e.DragonSpirit().Foe.DragonOrder.Action != req.ActionID || !e.Budget.Action || !e.Budget.BonusAction {
		t.Fatal("verbal command changed budget or identity")
	}
	f.refused(attack, "already")
	if strings.Contains(encodeJSON(t, res.AppliedToolCalls), "rend_feet") || strings.Contains(f.characterBody(), "srd521_dragon_scene") {
		t.Fatal("leaked private cone")
	}
	end := f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil)
	faces := []int{15, 3, 15, 3, 3, 4, 2, 1}
	f.rollsBack(end, faces, [2]string{"npcs", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	req, res = f.races(end, faces...)
	f.replays(req, res)
	var payload struct {
		Breath []srd521.DraconicBreathReceipt `json:"dragon_breath"`
	}
	f.must(json.Unmarshal(res.AppliedToolCalls[0].Result, &payload))
	got := npcReceipts(t, res)
	if len(got) != 3 || got[0].Damage != 12 || got[1].Damage != 12 || len(payload.Breath) != 1 || payload.Breath[0].Damage != 7 || payload.Breath[0].DamageType != "fire" || f.foeHP() != 69 {
		t.Fatalf("rend %+v breath %+v hp %d: %s", got, payload, f.foeHP(), res.Narrative)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if !f.actor2(id).Dodging || f.foeHP() != 69 {
		t.Fatal("repeated old order")
	}
}

func TestIntegrationDraconicSpiritEnding(t *testing.T) {
	f, id := dragonEncounter(t, 6)
	check := func(want bool) {
		t.Helper()
		now, err := game.ReadSpellClock(t.Context(), testPool, f.campaign)
		f.must(err)
		r, err := game.DraconicCasterResistance(t.Context(), testPool, f.campaign, f.actor, now)
		f.must(err)
		if (r != nil) != want {
			t.Fatalf("resistance %+v", r)
		}
		if want {
			amount, _, err := srd521.ApplyResistance([]srd521.ResistanceSource{*r}, srd521.DamagePart{Type: "cold", Amount: 10}, srd521.DamagePart{Type: "fire", Amount: 10})
			if err != nil || amount != 15 {
				t.Fatalf("resistance applied %d %v", amount, err)
			}
		}
	}
	check(true)
	f.act(combat.EncounterCommandDragon, "dodge", uuid.Nil)
	f.exec(`UPDATE npcs SET hp=0,alive=false WHERE id=$1`, id)
	if f.encounter().DragonSpirit() != nil {
		t.Fatal("zero HP spirit remained")
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if f.number(`SELECT count(*) FROM npcs WHERE id=$1 AND location_id IS NULL AND NOT alive`, id) != 1 {
		t.Fatal("zero HP spirit left remains")
	}
	check(true)
	f.act(srd521.EndConcentration, "", uuid.Nil)
	check(false)
	if f.foeHP() != 100 || !f.encounter().Budget.Action || !f.encounter().Budget.BonusAction {
		t.Fatal("ending altered foe or spent an action")
	}
}

func TestIntegrationDraconicSpiritDismiss(t *testing.T) {
	f, id := dragonEncounter(t, 5)
	req := f.request(f.previewIntent(game.ActionIntent{Kind: srd521.EndConcentration}), uuid.Nil)
	f.rollsBack(req, nil, [2]string{"npcs", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	result := f.roll(req)
	f.replays(req, result)
	if f.encounter().DragonSpirit() != nil || f.number(`SELECT count(*) FROM npcs WHERE id=$1 AND alive`, id) != 0 || !f.encounter().Budget.Action || !f.encounter().Budget.BonusAction {
		t.Fatal("dismissal retained spirit or spent action")
	}
}
func putDragonScene(t *testing.T, f *featureTable, user uuid.UUID, body any) int {
	t.Helper()
	q := statedb.New(testPool)
	logger := log.New(io.Discard)
	c := &handlers.CampaignHandlers{Queries: q, Logger: logger}
	a := &handlers.ActionHandlers{Queries: q, Engine: f.featureEngine(), Logger: logger}
	router := chi.NewRouter()
	router.Use(auth.NewNoOpMiddleware(user).Authenticate)
	router.Route("/campaigns/{id}", func(r chi.Router) {
		c.CampaignRoutes(r).Put("/character/dragon-scene", handlers.AnyRulesWrite, a.DragonScene)
	})
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/campaigns/"+f.campaign.String()+"/character/dragon-scene", strings.NewReader(encodeJSON(t, body))))
	if w.Code != http.StatusNoContent {
		t.Logf("ruling %d: %s", w.Code, w.Body.String())
	}
	return w.Code
}

func TestIntegrationDraconicSpiritUpcast(t *testing.T) {
	f, id := dragonEncounter(t, 6)
	e := f.encounter()
	feet, dist := 10, 30
	scene := game.DragonScene{Actor: f.actor, Spirit: id, Encounter: e.ID, Round: e.Round, Target: f.target, RendFeet: &feet, Clear: true, Complete: true, Cone: []game.DragonConeMember{{ID: f.target, Feet: &feet}, {ID: f.actor, Feet: &dist}}}
	dist = 31
	if putDragonScene(t, f, testUserID, scene) != http.StatusUnprocessableEntity {
		t.Fatal("31 foot cone")
	}
	dist = 30
	f.must(f.featureEngine().SetDragonScene(t.Context(), f.campaign, testUserID, scene))
	preview := f.previewIntent(game.ActionIntent{Kind: combat.EncounterCommandDragon, EntryID: "attack"})
	if !strings.Contains(strings.Join(preview.Options, " "), "Practice foe, you") {
		t.Fatal("preview did not warn about friendly fire")
	}
	f.act(combat.EncounterCommandDragon, "attack", uuid.Nil)
	before := f.hp()
	result := f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 3, 15, 3, 15, 3, 3, 4, 20, 2, 20, 1)
	var payload struct {
		Breath []srd521.DraconicBreathReceipt `json:"dragon_breath"`
	}
	f.must(json.Unmarshal(result.AppliedToolCalls[0].Result, &payload))
	if len(npcReceipts(t, result)) != 4 || len(payload.Breath) != 2 || payload.Breath[0].Damage != 3 || payload.Breath[1].Damage != 7 || f.hp() != before-7 || f.foeHP() != 58 {
		t.Fatalf("slot 6 breath %+v, hp %d/%d, %s", payload, f.hp(), f.foeHP(), result.Narrative)
	}
}

func TestIntegrationDraconicSpiritDefenses(t *testing.T) {
	f, id := dragonEncounter(t, 5)
	e := f.encounter()
	ctx := t.Context()
	tx, err := testPool.Begin(ctx)
	f.must(err)
	defer func() { _ = tx.Rollback(ctx) }()
	for _, kind := range []string{srd521.ConditionCharmed, srd521.ConditionFrightened, srd521.ConditionPoisoned, srd521.ConditionStunned} {
		i := srd521.ConditionInstance{ID: kind, Condition: kind, Source: unarmedTestSource}
		if kind == srd521.ConditionCharmed || kind == srd521.ConditionFrightened {
			i.Creator = f.target.String()
		}
		r, err := engine.ApplyConditionInstance(ctx, tx, f.campaign, id, e, i, nil)
		f.must(err)
		if r.Applied != (kind == srd521.ConditionStunned) {
			t.Fatalf("unexpected %s immunity %+v", kind, r)
		}
	}
}

func TestIntegrationDraconicSpiritDefeated(t *testing.T) {
	f, id := dragonEncounter(t, 5)
	// Put the caster beyond melee reach. The enemy can reach the spirit.
	f.exec(`UPDATE srd521_private_encounter_snapshots SET state=jsonb_set(state,'{space,distance_feet}','15') WHERE campaign_id=$1`, f.campaign)
	f.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, id)
	e := f.encounter()
	feet := 5
	scene := game.DragonScene{Actor: f.actor, Spirit: id, Encounter: e.ID, Round: e.Round, Target: f.target, RendFeet: &feet, Clear: true, Complete: true, Cone: []game.DragonConeMember{{ID: f.target, Feet: &feet}}}
	f.must(f.featureEngine().SetDragonScene(t.Context(), f.campaign, testUserID, scene))
	f.act(combat.EncounterCommandDragon, "attack", uuid.Nil)
	req := f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil)
	result := f.roll(req, 1, 1, 3, 4, 20, 19)
	f.replays(req, result)
	attacks := npcReceipts(t, result)
	if len(attacks) != 3 || attacks[2].TargetID != id.String() || f.encounter().DragonSpirit() != nil || f.number(`SELECT count(*) FROM npcs WHERE id=$1 AND hp=0 AND NOT alive AND location_id IS NULL AND NOT properties ? 'srd521_death'`, id) != 1 {
		t.Fatalf("expected spirit to disappear on lethal damage: %s", result.Narrative)
	}
}
