//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func opportunityReceipts(t *testing.T, result *engine.TurnResult) []srd521.AttackReceipt {
	t.Helper()
	var payload struct {
		NPC []srd521.AttackReceipt `json:"npc_receipts"`
	}
	if err := json.Unmarshal(result.AppliedToolCalls[0].Result, &payload); err != nil {
		t.Fatal(err)
	}
	return payload.NPC
}

// #781, #1107 (#2160, #2158): the level 2 Rogue against a Wolf at 5 feet. A
// retreat out of the Wolf's reach provokes its bite; Disengage, here with
// Cunning Action, stops that for the rest of the turn.
func TestIntegrationFoeOpportunityAttackAndCunningDisengage(t *testing.T) {
	f, _ := newRogueTable(t, 2)
	retreat := game.ActionIntent{Kind: combat.EncounterRetreat}
	cunning := game.ActionIntent{Kind: combat.EncounterDisengage, EntryID: combat.CunningActionEntry}
	f.refused(cunning, "No supported encounter")
	f.act(combat.EncounterStart, "", f.target, 18, 1)

	// The preview names the Opportunity Attack and rolls nothing.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(retreat)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "provokes an Opportunity Attack") || !slices.Contains(p.SourceIDs, combat.OpportunitySource) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("retreat preview: %+v", p)
	}
	// The bite (d20 15, d6 6) hits for 8 and knocks the Rogue Prone before the
	// step; the Rogue then crawls to 10 feet.
	hp := f.hp()
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, []int{15, 6}, actionStages...)
	request, result := f.races(request, 15, 6)
	bites := opportunityReceipts(t, result)
	if len(bites) != 1 || bites[0].Damage != 8 || !slices.Contains(bites[0].SourceIDs, combat.OpportunitySource) || f.hp() != hp-8 || !strings.Contains(result.Narrative, "Opportunity Attack") {
		t.Fatalf("opportunity attack: %+v hp=%d %s", bites, f.hp(), result.Narrative)
	}
	f.replays(request, result)
	e := f.encounter()
	if *e.Space.DistanceFeet != 10 || !f.foe().ReactionSpent || e.Budget.Movement != 20 || !f.playerActor().Prone {
		t.Fatalf("after the step: distance %d foe %+v budget %+v", *e.Space.DistanceFeet, f.foe(), e.Budget)
	}
	// Already out of reach, the next step provokes nothing and rolls nothing.
	f.act(combat.EncounterStand, "", uuid.Nil)
	if r := f.act(combat.EncounterRetreat, "", uuid.Nil); len(opportunityReceipts(t, r)) != 0 || *f.encounter().Space.DistanceFeet != 15 {
		t.Fatalf("second step: %s", r.Narrative)
	}

	// The Wolf's Reaction returns as its turn starts; it closes in and misses.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 2)
	if f.foe().ReactionSpent || *f.encounter().Space.DistanceFeet != 5 {
		t.Fatalf("wolf turn: %+v", f.foe())
	}

	// Cunning Action: Disengage with the Bonus Action, then retreat freely.
	before = campaignSnapshot(t, f.campaign)
	p = f.previewIntent(cunning)
	if !p.Available || len(p.Costs) != 1 || p.Costs[0].ResourceID != "bonus-action" || !slices.Contains(p.SourceIDs, srd521.CunningActionSource) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("cunning preview: %+v", p)
	}
	request = f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages[1:]...)
	request, result = f.races(request)
	f.replays(request, result)
	if b := f.encounter().Budget; !b.Disengaged || b.BonusAction || !b.Action || !strings.Contains(result.Narrative, "Cunning Action") {
		t.Fatalf("cunning disengage: %+v %s", b, result.Narrative)
	}
	f.refused(cunning, "bonus action already spent")
	hp = f.hp()
	if r := f.act(combat.EncounterRetreat, "", uuid.Nil); len(opportunityReceipts(t, r)) != 0 || f.hp() != hp || f.foe().ReactionSpent {
		t.Fatalf("disengaged retreat provoked: %s", r.Narrative)
	}

	// Disengage lasts only this turn. Next turn the plain action takes the
	// action and works the same way.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 2)
	if f.encounter().Budget.Disengaged {
		t.Fatal("Disengage carried into the next turn")
	}
	f.act(combat.EncounterDisengage, "", uuid.Nil)
	if b := f.encounter().Budget; !b.Disengaged || b.Action || !b.BonusAction {
		t.Fatalf("disengage action: %+v", b)
	}
	if r := f.act(combat.EncounterRetreat, "", uuid.Nil); len(opportunityReceipts(t, r)) != 0 {
		t.Fatalf("disengaged retreat provoked: %s", r.Narrative)
	}
	// Cunning Action Dash takes the Bonus Action and adds the Speed.
	movement := f.encounter().Budget.Movement
	f.act(combat.EncounterDash, combat.CunningActionEntry, uuid.Nil)
	if b := f.encounter().Budget; b.BonusAction || b.Movement != movement+f.encounter().BaseSpeed() {
		t.Fatalf("cunning dash: %+v", b)
	}
}

func TestIntegrationCunningActionNeedsRogueLevelTwo(t *testing.T) {
	f, _ := newRogueTable(t, 1)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	for _, kind := range []string{combat.EncounterDash, combat.EncounterDisengage, combat.EncounterHide} {
		f.refused(game.ActionIntent{Kind: kind, EntryID: combat.CunningActionEntry}, "level 2")
	}
}

// #793 (#2160): free Step of the Wind is a Bonus Action Dash; paid, for 1
// Focus Point, it is Disengage and Dash.
func TestIntegrationStepOfTheWind(t *testing.T) {
	f := monkFocusTable(t, 5)
	free := game.ActionIntent{Kind: combat.EncounterDash, EntryID: srd521.StepOfTheWindEntry}
	paid := game.ActionIntent{Kind: combat.EncounterDash, EntryID: srd521.StepOfTheWindFocusEntry}
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	speed, focus := f.encounter().BaseSpeed(), f.focusLeft()

	p := f.previewIntent(free)
	if !p.Available || len(p.Costs) != 1 || p.Costs[0].ResourceID != "bonus-action" || !slices.Contains(p.SourceIDs, srd521.StepOfTheWindSource) {
		t.Fatalf("free preview: %+v", p)
	}
	f.roll(f.request(p, uuid.Nil))
	if b := f.encounter().Budget; b.BonusAction || !b.Action || b.Disengaged || b.Movement != 2*speed || f.focusLeft() != focus {
		t.Fatalf("free step: %+v focus %d", b, f.focusLeft())
	}
	f.refused(paid, "bonus action already spent")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 2)

	p = f.previewIntent(paid)
	if !p.Available || len(p.Costs) != 2 || p.Costs[1].ResourceID != srd521.FeatureMonksFocus || !slices.Contains(p.SourceIDs, combat.DisengageSource) {
		t.Fatalf("paid preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	f.replays(request, result)
	if b := f.encounter().Budget; b.BonusAction || !b.Disengaged || b.Movement != 2*speed || f.focusLeft() != focus-1 {
		t.Fatalf("paid step: %+v focus %d %s", b, f.focusLeft(), result.Narrative)
	}
	hp := f.hp()
	if r := f.act(combat.EncounterRetreat, "", uuid.Nil); len(opportunityReceipts(t, r)) != 0 || f.hp() != hp {
		t.Fatalf("disengaged retreat provoked: %s", r.Narrative)
	}

	// Without Focus Points only the free variant remains.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 2)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,monk,focus_spent}','5') WHERE id=$1`, f.actor)
	f.refused(paid, "Focus Point")
	if !f.previewIntent(free).Available {
		t.Fatal("free Step of the Wind needs no Focus")
	}
}

// Command's Flee from 5 feet first offers the player's Longsword Opportunity
// Attack; declined, the creature flees as far as its Speed allows.
func TestIntegrationCommandFleeOffersAnOpportunityAttack(t *testing.T) {
	e := newCircleEnv(t, "Flee")
	e.entitle(srd521.CommandSpell)
	rival := startWaveEncounter(t, e, false)
	e.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties)VALUES($1,$2,'Longsword','weapon','common',true,'{"srd521_id":"longsword"}')`, e.campaign, e.mira)
	e.cast("command:flee", 1, rival)
	e.dice.face = 3
	e.action(combat.EncounterEndTurn)
	enc := e.encounter()
	if p := enc.Reaction.Pending; p == nil || !p.Flee || p.TargetID != rival || *enc.Space.DistanceFeet != 5 {
		t.Fatalf("flee trigger: %+v distance %d", enc.Reaction, *enc.Space.DistanceFeet)
	}
	e.action(combat.EncounterDecline)
	enc = e.encounter()
	if !enc.Active().Player || enc.Reaction.Pending != nil || *enc.Space.DistanceFeet != 35 {
		t.Fatalf("after the decline: distance %d %+v", *enc.Space.DistanceFeet, enc.Reaction)
	}
}

// #792 (#2160): free Patient Defense is a Bonus Action Disengage; paid, for 1
// Focus Point, it is Disengage and Dodge.
func TestIntegrationPatientDefense(t *testing.T) {
	f := monkFocusTable(t, 5)
	free := game.ActionIntent{Kind: combat.EncounterDisengage, EntryID: srd521.PatientDefenseEntry}
	paid := game.ActionIntent{Kind: combat.EncounterDisengage, EntryID: srd521.PatientDefenseFocusEntry}
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	focus := f.focusLeft()

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(free)
	if !p.Available || len(p.Costs) != 1 || p.Costs[0].ResourceID != "bonus-action" || !slices.Contains(p.SourceIDs, srd521.PatientDefenseSource) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("free preview: %+v", p)
	}
	f.roll(f.request(p, uuid.Nil))
	if b := f.encounter().Budget; b.BonusAction || !b.Action || !b.Disengaged || f.playerActor().Dodging || f.focusLeft() != focus {
		t.Fatalf("free defense: %+v focus %d", b, f.focusLeft())
	}
	f.refused(paid, "bonus action already spent")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 2)

	p = f.previewIntent(paid)
	if !p.Available || len(p.Costs) != 2 || p.Costs[1].ResourceID != srd521.FeatureMonksFocus || !slices.Contains(p.SourceIDs, combat.DodgeSource) {
		t.Fatalf("paid preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	f.replays(request, result)
	if b := f.encounter().Budget; b.BonusAction || !b.Action || !b.Disengaged || !f.playerActor().Dodging || f.focusLeft() != focus-1 {
		t.Fatalf("paid defense: %+v focus %d %s", b, f.focusLeft(), result.Narrative)
	}
	hp := f.hp()
	if r := f.act(combat.EncounterRetreat, "", uuid.Nil); len(opportunityReceipts(t, r)) != 0 || f.hp() != hp {
		t.Fatalf("disengaged retreat provoked: %s", r.Narrative)
	}

	// The Wolf attacks a Dodging Monk with Disadvantage: two d20s, both miss.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 2, 2)
	if f.playerActor().Dodging {
		t.Fatal("Dodge carried into the next turn")
	}

	// Without Focus Points only the free variant remains.
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,monk,focus_spent}','5') WHERE id=$1`, f.actor)
	f.refused(paid, "Focus Point")
	if !f.previewIntent(free).Available {
		t.Fatal("free Patient Defense needs no Focus")
	}
}

// #807 (#2160): from Monk level 10, paid Patient Defense rolls two Martial Arts
// dice and gains that many Temporary Hit Points. The free variant and a
// level 9 Monk gain none, and the points never add to an existing pool.
func TestIntegrationPatientDefenseHeightenedFocus(t *testing.T) {
	paid := game.ActionIntent{Kind: combat.EncounterDisengage, EntryID: srd521.PatientDefenseFocusEntry}
	temp := func(f *featureTable) (pool, offer int) {
		return f.number(`SELECT COALESCE((stats#>>'{srd521_temp_hp,amount}')::int,0) FROM player_characters WHERE id=$1`, f.actor),
			f.number(`SELECT COALESCE((stats#>>'{srd521_temp_hp_offer,amount}')::int,0) FROM player_characters WHERE id=$1`, f.actor)
	}

	// Level 10: rolls 3 and 4 of the d8 make 7 Temporary Hit Points.
	f := monkFocusTable(t, 10)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	focus, hp := f.focusLeft(), f.hp()
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(paid)
	if !p.Available || !slices.Contains(p.SourceIDs, srd521.PatientDefenseSource) || !slices.Contains(p.SourceIDs, srd521.PatientDefenseTempHPSources()[0]) || !strings.Contains(strings.Join(p.Options, " "), "Heightened Focus: roll 2d8") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	if pool, offer := temp(f); pool != 0 || offer != 0 {
		t.Fatalf("preview wrote %d/%d", pool, offer)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, []int{3, 4}, actionStages...)
	request, result := f.races(request, 3, 4)
	f.replays(request, result)
	var receipt struct {
		Receipt struct {
			Heightened *srd521.PatientDefenseTempHPReceipt `json:"heightened_focus"`
		} `json:"receipt"`
	}
	f.must(json.Unmarshal(result.AppliedToolCalls[0].Result, &receipt))
	if h := receipt.Receipt.Heightened; h == nil || h.Sides != 8 || !slices.Equal(h.Rolls, []int{3, 4}) || h.Total != 7 || h.TempHP.Kept != srd521.KeptNew || !strings.Contains(result.Narrative, "2d8 (3 + 4) = 7 Temporary Hit Points") {
		t.Fatalf("receipt: %+v %s", receipt.Receipt.Heightened, result.Narrative)
	}
	if pool, offer := temp(f); pool != 7 || offer != 0 || f.hp() != hp || f.focusLeft() != focus-1 || !f.playerActor().Dodging {
		t.Fatalf("after: pool %d offer %d hp %d focus %d", pool, offer, f.hp(), f.focusLeft())
	}

	// The free variant gains nothing.
	f = monkFocusTable(t, 10)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.act(combat.EncounterDisengage, srd521.PatientDefenseEntry, uuid.Nil)
	if pool, offer := temp(f); pool != 0 || offer != 0 || f.focusLeft() != 10 {
		t.Fatalf("free variant: pool %d offer %d focus %d", pool, offer, f.focusLeft())
	}

	// Level 9 has no Heightened Focus.
	f = monkFocusTable(t, 9)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	if p := f.previewIntent(paid); !p.Available || strings.Contains(strings.Join(p.Options, " "), "Heightened Focus") {
		t.Fatalf("level 9 preview: %+v", p)
	}
	result = f.act(combat.EncounterDisengage, srd521.PatientDefenseFocusEntry, uuid.Nil)
	if pool, offer := temp(f); pool != 0 || offer != 0 || strings.Contains(result.Narrative, "Temporary") {
		t.Fatalf("level 9: pool %d offer %d %s", pool, offer, result.Narrative)
	}

	// An existing pool of 5 never adds: the 7 wait as an offer to keep or replace.
	f = monkFocusTable(t, 10)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_temp_hp}','{"amount":5,"source":"srd-5.2.1:mechanic/test","granted_at":0}') WHERE id=$1`, f.actor)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	result = f.act(combat.EncounterDisengage, srd521.PatientDefenseFocusEntry, uuid.Nil, 3, 4)
	if pool, offer := temp(f); pool != 5 || offer != 7 || !strings.Contains(result.Narrative, "pools never add together") {
		t.Fatalf("existing pool: pool %d offer %d %s", pool, offer, result.Narrative)
	}
}

// #819 (#2160): a level 11 Warrior of the Open Hand may use Step of the Wind
// right after a Bonus Action other than Step of the Wind, with no Bonus Action
// of its own, once, and never in a chain.
func TestIntegrationFleetStep(t *testing.T) {
	f := newMonkTable(t, 11, experienceFor(11))
	f.monkWolfFoe(5)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,abilities,wisdom}','16'),'{srd521,monk}',stats->'srd521'->'monk'||'{"subclass":"warrior-of-the-open-hand"}'),hp=40 WHERE id=$1`, f.actor)
	wholeness := game.ActionIntent{Kind: combat.EncounterWholeness}
	free := game.ActionIntent{Kind: combat.EncounterDash, EntryID: srd521.StepOfTheWindEntry}
	paid := game.ActionIntent{Kind: combat.EncounterDash, EntryID: srd521.StepOfTheWindFocusEntry}
	if !srd521.HasFeature(f.sheet(), srd521.FeatureFleetStep) {
		t.Fatal("a level 11 Open Hand Monk has Fleet Step")
	}
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	speed := f.encounter().BaseSpeed()

	// Step of the Wind first spends the Bonus Action, so no window follows it,
	// and a second Step finds no Bonus Action.
	f.act(combat.EncounterDash, srd521.StepOfTheWindEntry, uuid.Nil)
	if b := f.encounter().Budget; b.BonusAction || b.FleetStep {
		t.Fatalf("after Step of the Wind: %+v", b)
	}
	f.refused(free, "bonus action already spent")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 2)

	// Wholeness of Body takes the Bonus Action and opens the window.
	f.act(combat.EncounterWholeness, "", uuid.Nil, 3)
	if b := f.encounter().Budget; b.BonusAction || !b.FleetStep {
		t.Fatalf("after Wholeness of Body: %+v", b)
	}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(free)
	if !p.Available || len(p.Costs) != 1 || p.Costs[0].ResourceID != srd521.FeatureFleetStep || !slices.Contains(p.SourceIDs, srd521.FleetStepSource) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("fleet preview: %+v", p)
	}
	// An action that is not a Step closes the window.
	f.act(combat.EncounterMove, "", uuid.Nil)
	if f.encounter().Budget.FleetStep {
		t.Fatal("a move left the window open")
	}
	f.refused(free, "bonus action already spent")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 2)

	// Open again, the paid Step still spends its Focus Point and is the one
	// Step of the window; no second Step or Bonus Action follows.
	focus := f.focusLeft()
	f.act(combat.EncounterWholeness, "", uuid.Nil, 3)
	p = f.previewIntent(paid)
	if !p.Available || len(p.Costs) != 2 || p.Costs[0].ResourceID != srd521.FeatureFleetStep || p.Costs[1].ResourceID != srd521.FeatureMonksFocus {
		t.Fatalf("paid fleet preview: %+v", p)
	}
	movement := f.encounter().Budget.Movement
	f.roll(f.request(p, uuid.Nil))
	b := f.encounter().Budget
	if b.BonusAction || b.FleetStep || !b.Disengaged || b.Movement != movement+speed || f.focusLeft() != focus-1 {
		t.Fatalf("paid fleet step: %+v focus %d", b, f.focusLeft())
	}
	f.refused(free, "bonus action already spent")
	f.refused(wholeness, "already spent")
}

// #808 (#2160): from level 10, paid Step of the Wind carries one willing ally
// of Large or smaller size within 5 feet along until the turn ends. The Skeleton
// ally is Medium.
func TestIntegrationStepOfTheWindPassenger(t *testing.T) {
	f := monkFocusTable(t, 10)
	skeleton := f.addNPC("Skeleton", 13)
	_, version, err := srd521.FoeRecord(srd521.FoeSkeleton)
	f.must(err)
	ruling := func(near string) {
		f.exec(`UPDATE npcs SET properties=jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, skeleton,
			fmt.Sprintf(`{"profile":%q,"actor_id":"%s","encounter_group":"pack","side":"ally","distance_feet":10,"line_of_sight":true,"cover":"none","within_5_feet":%s,"foe":{"slug":%q,"version":%q}}`, srd521.FoeProfile, f.actor, near, srd521.FoeSkeleton, version))
	}
	f.wolfFacts(f.target, 40, 5, "foe")
	ruling(`["` + f.actor.String() + `"]`)
	free := game.ActionIntent{Kind: combat.EncounterDash, EntryID: srd521.StepOfTheWindEntry}
	paid := game.ActionIntent{Kind: combat.EncounterDash, EntryID: srd521.StepOfTheWindFocusEntry}
	f.act(combat.EncounterStart, "", f.target, 18, 1, 1)

	// Only the paid variant offers the ally, as an available target.
	if p := f.previewIntent(free); !p.Available || len(p.Targets) != 0 {
		t.Fatalf("free preview: %+v", p)
	}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(paid)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != skeleton || p.Targets[0].UnavailableReason != "" || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("paid preview: %+v", p)
	}
	// The free Step takes no passenger.
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, f.request(f.previewIntent(free), skeleton)); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("free with a passenger: %v", err)
	}
	// A foe is not a willing passenger.
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, f.request(p, f.target)); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("foe passenger: %v", err)
	}
	// An ally ruled beyond 5 feet is offered with its reason and refused.
	ruling(`[]`)
	far := f.previewIntent(paid)
	if len(far.Targets) != 1 || !strings.Contains(far.Targets[0].UnavailableReason, "within 5 feet") {
		t.Fatalf("far preview: %+v", far.Targets)
	}
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, f.request(far, skeleton)); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("far passenger: %v", err)
	}
	ruling(`["` + f.actor.String() + `"]`)
	focus := f.focusLeft()
	request := f.request(p, skeleton)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	f.replays(request, result)
	if b := f.encounter().Budget; b.Passenger != skeleton.String() || !b.Disengaged || b.BonusAction || f.focusLeft() != focus-1 || !strings.Contains(result.Narrative, "Skeleton rides along") {
		t.Fatalf("passenger: %+v focus %d %s", f.encounter().Budget, f.focusLeft(), result.Narrative)
	}
}

// A creature ruled 6 feet away, an unknown ruling, a Huge or undeclared size
// and an Incapacitated ally can't ride along.
func TestPassengerSizeAndReach(t *testing.T) {
	for size, ok := range map[string]bool{"tiny": true, "small": true, "medium": true, "large": true, "huge": false, "gargantuan": false} {
		if reason := srd521.PassengerSizeReason([]string{size}); (reason == "") != ok {
			t.Fatalf("%s: %q", size, reason)
		}
	}
	if srd521.PassengerSizeReason(nil) == "" || srd521.PassengerSizeReason([]string{"medium", "huge"}) == "" {
		t.Fatal("an undeclared size or a larger option is refused")
	}
}
