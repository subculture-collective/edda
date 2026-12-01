//go:build integration

package handlers_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// wolfFoe makes the foe a Wolf at 5 feet: AC 12, Constitution save +1,
// Dexterity save +2, Speed 40 and 11 Hit Points.
func (f *featureTable) wolfFoe(distance int) {
	_, version, err := srd521.BeastRecord("wolf-v1")
	f.must(err)
	f.exec(`UPDATE npcs SET hp=11,properties=$2 WHERE id=$1`, f.target, fmt.Sprintf(`{"srd521_target":{"profile":"wolf-v1","actor_id":"%s","distance_feet":%d,"line_of_sight":true,"cover":"none","pack_ally":{"present":false},"beast":{"version":"%s","action_id":"bite","target_size":"medium"}}}`, f.actor, distance, version))
}

// monkFocusTable is a level-n Monk with Wisdom 14 (+2) and Proficiency Bonus
// 3 or 4 (Focus save DC 13 or 14), Strength 12 and Dexterity 16.
func monkFocusTable(t *testing.T, level int) *featureTable {
	f := newMonkTable(t, level, experienceFor(level))
	f.wolfFoe(5)
	return f
}

func experienceFor(level int) int {
	return []int{0, 300, 900, 2700, 6500, 14000, 23000, 34000, 48000, 64000, 85000, 100000, 120000, 140000, 165000, 195000, 225000, 265000, 305000, 355000}[level-1]
}

func (f *featureTable) metabolismSpent() int {
	return f.number(`SELECT CASE WHEN COALESCE((stats#>>'{srd521,monk,metabolism_spent}')::boolean,false) THEN 1 ELSE 0 END FROM player_characters WHERE id=$1`, f.actor)
}

func (f *featureTable) focusLeft() int {
	return srd521.FocusLeft(f.sheet())
}

func TestIntegrationFlurryOfBlowsAndStunningStrike(t *testing.T) {
	f := monkFocusTable(t, 5)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	hp := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	if f.focusLeft() != 5 {
		t.Fatalf("focus: %d", f.focusLeft())
	}

	// Flurry of Blows needs the Bonus Action and a Focus Point, not an Attack
	// action. The preview is inert.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(strike("martial-arts+flurry+stun"))
	options := strings.Join(p.Options, " ")
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "bonus-action", Amount: 1}) || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "monks-focus", Amount: 1}) || !strings.Contains(options, "two Unarmed Strikes") || !strings.Contains(options, "DC 13") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	// strike 1: d20 15, d8 3; Stunning Strike save d20 5 fails; strike 2 has
	// Advantage on the Stunned wolf: d20 12 and 9, d8 2.
	faces := []int{15, 3, 5, 12, 9, 2}
	f.rollsBack(request, faces, actionStages[1:]...)
	request, result := f.races(request, faces...)
	flurry := receiptAs[srd521.UnarmedReceipt](t, result)
	// Martial Arts d8 face 3 + Strength 1; face 2 + 1.
	if len(flurry.Strikes) != 2 || flurry.Strikes[0].Damage != 4 || flurry.Strikes[1].Damage != 3 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp-7 {
		t.Fatalf("strikes: %+v %s", flurry.Strikes, flurry.Effect)
	}
	if flurry.Stun == nil || !flurry.Stun.Stunned || flurry.Stun.DC != 13 || flurry.Stun.Save.Outcome != "failure" || flurry.Focus == nil || *flurry.Focus != (srd521.FocusSpend{Before: 5, After: 3}) || f.monkField("focus_spent") != 2 {
		t.Fatalf("stun: %+v focus %+v", flurry.Stun, flurry.Focus)
	}
	if !slices.Contains(flurry.Strikes[1].Advantage, "target is Stunned") && len(flurry.Strikes[1].Advantage) == 0 {
		t.Fatalf("second strike has no Advantage: %+v", flurry.Strikes[1])
	}
	f.replays(request, result)
	e := f.encounter()
	foe := f.foe()
	if e.Budget.BonusAction || !e.Budget.Action || e.Budget.Attacks != 0 || !e.Budget.StunUsed || !foe.Has(srd521.ConditionStunned) {
		t.Fatalf("budget: %+v stunned %t", e.Budget, foe.Has(srd521.ConditionStunned))
	}

	// Once per turn, and no second Bonus Action: the Attack action's strike
	// can't add another Stunning Strike.
	f.refused(strike("martial-arts+stun"), "already used Stunning Strike")
	f.refused(strike("martial-arts+flurry"), "Bonus Action")
	f.act(combat.EncounterEndTurn, "", uuid.Nil)
	// The Stunned wolf lost its turn and the Stun ended as this turn started.
	if f.foe().Has(srd521.ConditionStunned) || len(f.encounter().Timed) != 0 {
		t.Fatalf("stun did not end at the start of the Monk's turn: %+v", f.foe())
	}
}

func TestIntegrationStunningStrikeSuccessAndRefusals(t *testing.T) {
	f := monkFocusTable(t, 5)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	hp := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	// A miss spends nothing: d20 2 with the Bonus Action strike.
	miss := receiptAs[srd521.UnarmedReceipt](t, f.act(combat.EncounterUnarmed, "martial-arts+bonus+stun", f.target, 2))
	if miss.Stun != nil || miss.Focus != nil || f.monkField("focus_spent") != 0 || f.encounter().Budget.StunUsed {
		t.Fatalf("miss: %+v", miss)
	}
	// A hit: the Constitution save d20 14 + 1 = 15 succeeds against DC 13.
	hit := receiptAs[srd521.UnarmedReceipt](t, f.act(combat.EncounterUnarmed, "damage+stun", f.target, 15, 14))
	if hit.Stun == nil || hit.Stun.Stunned || hit.Stun.SpeedBefore != 40 || hit.Stun.SpeedAfter != 20 || f.monkField("focus_spent") != 1 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp-2 {
		t.Fatalf("success: %+v", hit.Stun)
	}
	if foe := f.foe(); foe.SlowedFeet != 20 || foe.StunAdvantageBy == uuid.Nil || foe.Has(srd521.ConditionStunned) {
		t.Fatalf("foe: %+v", foe)
	}
	// The next attack roll against it has Advantage, once.
	p := f.previewIntent(strike("damage"))
	if !strings.Contains(strings.Join(p.Options, " "), "Advantage") {
		t.Fatalf("no Advantage in preview: %+v", p.Options)
	}
	second := receiptAs[srd521.UnarmedReceipt](t, f.act(combat.EncounterUnarmed, "damage", f.target, 15, 3))
	if !slices.Contains(second.Attack.Advantage, combat.StunAdvantage) || f.foe().StunAdvantageBy != uuid.Nil {
		t.Fatalf("second strike: %+v", second.Attack)
	}
	// Both effects end as the Monk's next turn starts; the wolf's bite misses.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if foe := f.foe(); foe.SlowedFeet != 0 || foe.StunAdvantageBy != uuid.Nil {
		t.Fatalf("effects outlived the turn: %+v", foe)
	}

	// No Focus Point, no Stunning Strike or Flurry; a forged or reordered entry
	// is refused; the level 4 Monk has no Stunning Strike at all.
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,monk,focus_spent}','5') WHERE id=$1`, f.actor)
	f.refused(strike("damage+stun"), "needs 1 Focus Point")
	f.refused(strike("damage+flurry"), "needs 1 Focus Point")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,monk,focus_spent}','0') WHERE id=$1`, f.actor)
	f.refused(strike("damage+stun+flurry"), "Choose Unarmed Strike")
	f.refused(strike("grapple+stun"), "Choose Unarmed Strike")
	f.refused(strike("grapple+flurry"), "Choose Unarmed Strike")
	f.refused(strike("damage+palm"), "Quivering Palm needs")
	low := monkFocusTable(t, 4)
	low.act(combat.EncounterStart, "", low.target, 18, 1)
	low.refused(strike("damage+stun"), "Stunning Strike needs a Monk of level 5")
}

func TestIntegrationUncannyMetabolismAtInitiative(t *testing.T) {
	// Level 5, 38 maximum HP: 20 lost and 3 of 5 Focus Points spent.
	f := monkFocusTable(t, 5)
	f.exec(`UPDATE player_characters SET hp=18,stats=jsonb_set(stats,'{srd521,monk,focus_spent}','3') WHERE id=$1`, f.actor)
	start := game.ActionIntent{Kind: combat.EncounterStart, EntryID: srd521.UncannyMetabolismEntry}
	// Only Initiative offers it; the previews roll and write nothing.
	f.refused(game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: srd521.UncannyMetabolismEntry}, "No supported encounter")
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(start)
	options := strings.Join(p.Options, " ")
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "uncanny-metabolism", Amount: 1}) || !strings.Contains(options, "1d8") || !strings.Contains(options, "2 of 5 remain") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	faces := []int{18, 1, 4}
	f.rollsBack(request, faces, actionStages[:1]...)
	request, result := f.races(request, faces...)
	if f.hp() != 27 || f.monkField("focus_spent") != 0 || f.metabolismSpent() != 1 || f.encounter().Actors[0].HP != 27 {
		t.Fatalf("heal: hp %d focus spent %d", f.hp(), f.monkField("focus_spent"))
	}
	f.replays(request, result)
	var payload struct {
		Receipt *srd521.UncannyMetabolismReceipt `json:"uncanny_metabolism"`
	}
	if err := json.Unmarshal(result.AppliedToolCalls[0].Result, &payload); err != nil || payload.Receipt == nil || payload.Receipt.Healing != 9 || payload.Receipt.HPAfter != 27 || payload.Receipt.FocusBefore != 2 || payload.Receipt.FocusAfter != 5 {
		t.Fatalf("receipt: %+v %v", payload.Receipt, err)
	}

	// The healing stops at the maximum, and a second use before a completed
	// Long Rest is refused. A Long Rest makes it available again.
	f.exec(`UPDATE player_characters SET hp=36 WHERE id=$1`, f.actor)
	g := monkFocusTable(t, 5)
	g.exec(`UPDATE player_characters SET hp=36,stats=jsonb_set(stats,'{srd521,monk,metabolism_spent}','true') WHERE id=$1`, g.actor)
	g.refused(start, "spent until you finish a Long Rest")
	rest := receiptAs[srd521.EffectReceipt](t, g.act(srd521.LongRest, "", uuid.Nil))
	if !slices.Contains(rest.Recovered, srd521.ResourceChange{ID: "uncanny-metabolism", Label: "Uncanny Metabolism", Before: 0, After: 1}) || g.metabolismSpent() != 0 {
		t.Fatalf("long rest: %+v", rest.Recovered)
	}
	if p := g.previewIntent(start); !p.Available {
		t.Fatalf("after rest: %s", p.Reason)
	}
	g.act(combat.EncounterStart, srd521.UncannyMetabolismEntry, g.target, 18, 1, 8)
	if g.hp() != 38 {
		t.Fatalf("healing is bounded by the maximum: %d", g.hp())
	}
}
