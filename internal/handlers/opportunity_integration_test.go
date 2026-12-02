//go:build integration

package handlers_test

import (
	"encoding/json"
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
