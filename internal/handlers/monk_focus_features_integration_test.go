//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// monkWolfFoe makes the foe a Wolf at the given distance: AC 12, Constitution
// save +1, Dexterity save +2, Speed 40 and 11 Hit Points.
func (f *featureTable) monkWolfFoe(distance int) {
	_, version, err := srd521.BeastRecord("wolf-v1")
	f.must(err)
	f.exec(`UPDATE npcs SET hp=11,properties=$2 WHERE id=$1`, f.target, fmt.Sprintf(`{"srd521_target":{"profile":"wolf-v1","actor_id":"%s","distance_feet":%d,"line_of_sight":true,"cover":"none","pack_ally":{"present":false},"beast":{"version":"%s","action_id":"bite","target_size":"medium"}}}`, f.actor, distance, version))
}

// monkFocusTable is a level-n Monk with Wisdom 14 (+2) and Proficiency Bonus
// 3 or 4 (Focus save DC 13 or 14), Strength 12 and Dexterity 16.
func monkFocusTable(t *testing.T, level int) *featureTable {
	f := newMonkTable(t, level, experienceFor(level))
	f.monkWolfFoe(5)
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
	if foe := f.foe(); foe.SlowedFeet != 20 || len(f.encounter().AdvantageAgainst(f.target, uuid.Nil).Labels) != 1 || foe.Has(srd521.ConditionStunned) {
		t.Fatalf("foe: %+v", foe)
	}
	// The next attack roll against it has Advantage, once.
	p := f.previewIntent(strike("damage"))
	if !strings.Contains(strings.Join(p.Options, " "), "Advantage") {
		t.Fatalf("no Advantage in preview: %+v", p.Options)
	}
	second := receiptAs[srd521.UnarmedReceipt](t, f.act(combat.EncounterUnarmed, "damage", f.target, 15, 3))
	if !slices.Contains(second.Attack.Advantage, combat.StunAdvantage) || len(f.encounter().AdvantageAgainst(f.target, uuid.Nil).Labels) != 0 {
		t.Fatalf("second strike: %+v", second.Attack)
	}
	// Both effects end as the Monk's next turn starts; the wolf's bite misses.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if foe := f.foe(); foe.SlowedFeet != 0 || len(f.encounter().AdvantageAgainst(f.target, uuid.Nil).Labels) != 0 {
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

func TestIntegrationDeflectRedirect(t *testing.T) {
	deflect := game.ActionIntent{Kind: combat.EncounterDeflect, EntryID: srd521.RedirectEntry}
	// Level 5: Dexterity 16 (+3), Focus save DC 13, Martial Arts d8.
	f := monkFocusTable(t, 5)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 6)
	hp, wolf := f.hp(), f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(deflect)
	options := strings.Join(p.Options, " ")
	if !p.Available || !strings.Contains(options, "only if the reduction takes the damage to 0") || !strings.Contains(options, "DC 13") || len(p.Costs) != 1 || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	// d10 1 reduces 8 to 0; two d8 3 and 4 plus Dexterity 3; the wolf's
	// Dexterity save d20 5 + 2 fails against DC 13.
	faces := []int{1, 3, 4, 5}
	f.rollsBack(request, faces, actionStages[1:]...)
	request, result := f.races(request, faces...)
	got := receiptAs[srd521.DeflectReceipt](t, result)
	if got.DamageAfter != 0 || got.Redirect == nil || got.Redirect.Damage != 10 || got.Redirect.Taken != 10 || got.Redirect.DamageType != "piercing" || got.Redirect.Save.Outcome != "failure" || got.Redirect.DC != 13 || got.Focus == nil || *got.Focus != (srd521.FocusSpend{Before: 5, After: 4}) {
		t.Fatalf("redirect: %+v %+v", got.Redirect, got.Focus)
	}
	if f.hp() != hp || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != wolf-10 || f.monkField("focus_spent") != 1 {
		t.Fatalf("hp %d wolf %d focus %d", f.hp(), f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target), f.monkField("focus_spent"))
	}
	f.replays(request, result)

	// A saved Dexterity save takes no damage; the Focus Point is still spent.
	// The Prone Monk gives the wolf Advantage: two d20s.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 10, 6)
	saved := receiptAs[srd521.DeflectReceipt](t, f.act(combat.EncounterDeflect, srd521.RedirectEntry, uuid.Nil, 1, 1, 1, 15))
	if saved.Redirect == nil || saved.Redirect.Save.Outcome != "success" || saved.Redirect.Taken != 0 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != wolf-10 || f.monkField("focus_spent") != 2 {
		t.Fatalf("saved: %+v", saved.Redirect)
	}

	// No Focus Point: unavailable. Plain Deflect Attacks never spends Focus.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 10, 6)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,monk,focus_spent}','5') WHERE id=$1`, f.actor)
	f.refused(deflect, "needs 1 Focus Point")
	plain := receiptAs[srd521.DeflectReceipt](t, f.act(combat.EncounterDeflect, "", uuid.Nil, 1))
	if plain.Redirect != nil || plain.Focus != nil || f.monkField("focus_spent") != 5 {
		t.Fatalf("plain: %+v", plain)
	}

	// Level 3 (reduction 1d10 + 3 + 3, at least 7): a bite of 8 stays at 1, so
	// nothing is redirected and no Focus Point is spent.
	low := monkFocusTable(t, 3)
	low.act(combat.EncounterStart, "", low.target, 18, 1)
	low.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 6)
	kept := receiptAs[srd521.DeflectReceipt](t, low.act(combat.EncounterDeflect, srd521.RedirectEntry, uuid.Nil, 1))
	if kept.DamageAfter != 1 || kept.Redirect != nil || low.monkField("focus_spent") != 0 {
		t.Fatalf("kept: %+v", kept)
	}
}

func TestIntegrationDisciplinedSurvivorRerollsAFailedSave(t *testing.T) {
	// Level 14: Dexterity 16 (+3) and proficiency +5 make the save +8.
	f := newMonkTable(t, 14, experienceFor(14))
	const declaration = `{"id":"s1","ability":"dexterity","dc":15,"dc_known":true,"on_success":"half","damage_type":"fire","dice_count":2,"die_sides":6}`
	save := game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: "s1"}
	survivor := game.ActionIntent{Kind: srd521.FailedSaveChoice, EntryID: srd521.FailedSaveSurvivor}
	f.declare(declaration)
	f.refused(survivor, "No failed saving throw")
	p := f.previewIntent(save)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "If this save fails, no damage applies until you choose Disciplined Survivor") {
		t.Fatalf("save preview: %+v", p)
	}
	hp := f.hp()
	// 2d6 rolls 6 and 5; the save d20 4 + 8 = 12 fails and waits.
	if r := receiptAs[srd521.SaveDamageReceipt](t, f.roll(f.request(p, uuid.Nil), 6, 5, 4)); !slices.Equal(r.Waiting, []string{srd521.FailedSaveSurvivor, srd521.FailedSaveAccept}) || f.hp() != hp || f.monkField("focus_spent") != 0 {
		t.Fatalf("waiting: %+v hp %d", r, f.hp())
	}
	before := campaignSnapshot(t, f.campaign)
	p = f.previewIntent(survivor)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: srd521.FeatureMonksFocus, Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	// The reroll d20 3 + 8 = 11 is worse and still stands. Evasion halves 11
	// damage to 5 on a failure.
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, []int{3}, actionStages...)
	request, result := f.races(request, 3)
	got := receiptAs[srd521.SaveDamageReceipt](t, result)
	if got.Outcome != "failure" || got.Check.Total != 11 || got.Survivor == nil || got.Survivor.Original.Total != 12 || got.Survivor.FocusBefore != 14 || got.Survivor.FocusAfter != 13 || !got.Evasion || got.Rolled != 11 || got.Damage != 5 || f.hp() != hp-5 || f.monkField("focus_spent") != 1 || f.failedSaveWaits() {
		t.Fatalf("receipt: %+v %+v hp %d", got, got.Survivor, f.hp())
	}
	f.replays(request, result)

	// A success spends nothing and leaves nothing to choose; so do a hidden DC,
	// no Focus Point left, and a level 13 Monk.
	f.declare(declaration)
	kept := receiptAs[srd521.SaveDamageReceipt](t, f.roll(f.request(f.previewIntent(save), uuid.Nil), 6, 5, 15))
	if kept.Outcome != "success" || kept.Survivor != nil || !kept.Evasion || kept.Damage != 0 || f.hp() != hp-5 || f.monkField("focus_spent") != 1 {
		t.Fatalf("success: %+v", kept)
	}
	f.declare(`{"id":"s1","ability":"dexterity","dc":15,"dc_known":false,"on_success":"half","damage_type":"fire","dice_count":1,"die_sides":6}`)
	if r := receiptAs[srd521.SaveDamageReceipt](t, f.roll(f.request(f.previewIntent(save), uuid.Nil), 2, 4)); len(r.Waiting) != 0 || f.failedSaveWaits() {
		t.Fatalf("hidden DC: %+v", r)
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,monk,focus_spent}','14') WHERE id=$1`, f.actor)
	young := newMonkTable(t, 13, experienceFor(13))
	for _, g := range []*featureTable{f, young} {
		g.declare(declaration)
		if r := receiptAs[srd521.SaveDamageReceipt](t, g.roll(g.request(g.previewIntent(save), uuid.Nil), 1, 1, 4)); len(r.Waiting) != 0 || r.Outcome != "failure" || g.failedSaveWaits() {
			t.Fatalf("nothing to choose: %+v", r)
		}
	}
}

func TestIntegrationSuperiorDefenseResistance(t *testing.T) {
	ctx := context.Background()
	superior := game.ActionIntent{Kind: combat.EncounterSuperior}
	// Level 18: 18 Focus Points.
	f := monkFocusTable(t, 18)
	f.refused(superior, "No supported encounter is active")
	f.act(combat.EncounterStart, "", f.target, 18, 1)

	// It is chosen at the start of the turn, before any resource is spent.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(superior)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "monks-focus", Amount: 3}) || !strings.Contains(strings.Join(p.Options, " "), "except Force") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages[1:]...)
	request, result := f.races(request)
	got := receiptAs[srd521.SuperiorDefenseReceipt](t, result)
	if got.FocusBefore != 18 || got.FocusAfter != 15 || got.EndsRound != 11 || f.monkField("focus_spent") != 3 {
		t.Fatalf("receipt: %+v", got)
	}
	f.replays(request, result)
	if e := f.encounter(); !e.Budget.Action || !e.Budget.BonusAction || e.Budget.Acted || e.SuperiorOf(f.actor) == nil {
		t.Fatalf("encounter: %+v", e.Budget)
	}
	f.refused(superior, "already active")

	// The wolf's piercing bite of 8 is halved to 4 after the Monk declines to
	// deflect it.
	hp := f.hp()
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 6)
	declined := f.act(combat.EncounterDecline, "", uuid.Nil)
	if f.hp() != hp-4 || !strings.Contains(declined.Narrative, "Resistance") {
		t.Fatalf("hp %d (from %d): %s", f.hp(), hp, declined.Narrative)
	}

	// An Incapacitated Monk loses it: the next bite does all 8. A new turn
	// can't start it again until the Monk acts again.
	f.trusted(func(tx pgx.Tx, encounter *combat.Encounter) error {
		_, err := engine.ApplyConditionInstance(ctx, tx, f.campaign, f.actor, encounter, srd521.ConditionInstance{ID: "stun", Condition: srd521.ConditionIncapacitated, Source: unarmedTestSource}, f.faces)
		return err
	})
	if f.encounter().SuperiorOf(f.actor) != nil {
		t.Fatal("Superior Defense outlived Incapacitated")
	}
	hp = f.hp()
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 10, 6)
	if f.hp() != hp-8 {
		t.Fatalf("incapacitated hp %d (from %d)", f.hp(), hp)
	}

	// Acting first refuses it, as does too few Focus Points or too low a level.
	g := monkFocusTable(t, 18)
	g.act(combat.EncounterStart, "", g.target, 18, 1)
	g.act(combat.EncounterMove, "", uuid.Nil)
	g.refused(superior, "start of your turn")
	h := monkFocusTable(t, 18)
	h.act(combat.EncounterStart, "", h.target, 18, 1)
	h.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,monk,focus_spent}','16') WHERE id=$1`, h.actor)
	h.refused(superior, "needs 3 Focus Points")
	low := monkFocusTable(t, 17)
	low.act(combat.EncounterStart, "", low.target, 18, 1)
	low.refused(superior, "level 18")
}

func TestIntegrationQuiveringPalmStartAndHarmlessEnding(t *testing.T) {
	// Level 17 Open Hand: Martial Arts d12, Strength 12.
	f := monkFocusTable(t, 17)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,monk}',stats->'srd521'->'monk'||'{"subclass":"warrior-of-the-open-hand"}') WHERE id=$1`, f.actor)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	hp := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	now := f.campaignClock()

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(strike("martial-arts+palm"))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "17 days") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	// A miss spends nothing.
	miss := receiptAs[srd521.UnarmedReceipt](t, f.roll(f.request(p, f.target), 2))
	if miss.Palm != nil || f.monkField("focus_spent") != 0 {
		t.Fatalf("miss: %+v", miss.Palm)
	}
	request := f.request(f.previewIntent(strike("martial-arts+palm")), f.target)
	faces := []int{15, 5}
	f.rollsBack(request, faces, actionStages[1:]...)
	request, result := f.races(request, faces...)
	hit := receiptAs[srd521.UnarmedReceipt](t, result)
	if hit.Palm == nil || hit.Palm.Days != 17 || hit.Palm.ExpiresAt != now+17*86400 || hit.Focus == nil || *hit.Focus != (srd521.FocusSpend{Before: 17, After: 13}) || f.monkField("focus_spent") != 4 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp-6 {
		t.Fatalf("palm: %+v %+v", hit.Palm, hit.Focus)
	}
	f.replays(request, result)
	if sheet := f.sheet(); sheet.QuiveringPalm == nil || sheet.QuiveringPalm.TargetID != f.target.String() || sheet.QuiveringPalm.ExpiresAt != now+17*86400 {
		t.Fatalf("sheet: %+v", sheet.QuiveringPalm)
	}
	// One creature at a time.
	f.refused(strike("martial-arts+palm"), "only one creature")

	// Ending it takes no action, costs nothing and does no damage.
	end := game.ActionIntent{Kind: combat.EncounterEndPalm}
	ep := f.previewIntent(end)
	if !ep.Available || len(ep.Costs) != 0 {
		t.Fatalf("end preview: %+v", ep)
	}
	budget := f.encounter().Budget
	ended := receiptAs[srd521.PalmReceipt](t, f.roll(f.request(ep, uuid.Nil)))
	if !ended.Ended || f.sheet().QuiveringPalm != nil || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp-6 || f.encounter().Budget != budget || f.monkField("focus_spent") != 4 {
		t.Fatalf("ended: %+v", ended)
	}
	f.refused(end, "No creature is under")
	// It may start again, but a Warrior of the Open Hand of level 17 needs 4
	// Focus Points and the subclass.
	if p := f.previewIntent(strike("martial-arts+bonus+palm")); !p.Available {
		t.Fatalf("again: %s", p.Reason)
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,monk,focus_spent}','14') WHERE id=$1`, f.actor)
	f.refused(strike("martial-arts+bonus+palm"), "needs 4 Focus Points")
	other := monkFocusTable(t, 17)
	other.act(combat.EncounterStart, "", other.target, 18, 1)
	other.refused(strike("martial-arts+palm"), "Warrior of the Open Hand")
}
