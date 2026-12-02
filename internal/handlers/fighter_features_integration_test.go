//go:build integration

package handlers_test

import (
	"context"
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

// newFighterTable is an isolated Fighter of level facing the spatial fixture's
// foe at 5 feet, with no weapon held.
func newFighterTable(t *testing.T, level int) *featureTable {
	t.Helper()
	f := newResourceTable(t, "fighter", level, 10)
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	f.openFoe()
	return f
}

func TestIntegrationSecondWind(t *testing.T) {
	ctx := context.Background()
	f := newFighterTable(t, 4)
	f.exec(`UPDATE player_characters SET hp=20 WHERE id=$1`, f.actor)
	second := game.ActionIntent{Kind: combat.EncounterSecondWind}
	f.refused(second, "No supported encounter")
	f.act(combat.EncounterStart, "", f.target, 18, 1)

	// Preview rolls and writes nothing, and names the cost and the healing.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(second)
	options := strings.Join(p.Options, " ")
	if !p.Available || !strings.Contains(options, "1d10 + 4") || !strings.Contains(options, "3 of 3 remain") || len(p.Costs) != 2 || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	for _, intent := range []game.ActionIntent{{Kind: combat.EncounterSecondWind, Ability: "strength"}, {Kind: combat.EncounterSecondWind, Skill: "athletics"}} {
		f.refused(intent, "isolated class feature Fighter")
	}
	f.refused(game.ActionIntent{Kind: combat.EncounterSecondWind, EntryID: "x"}, "Tactical Shift requires")

	request := f.request(p, uuid.Nil)
	f.rollsBack(request, []int{7}, actionStages[1:]...)
	request, result := f.races(request, 7)
	wind := receiptAs[srd521.SecondWindReceipt](t, result)
	// 1d10 rolls 7 and the Fighter level is 4: 11 more Hit Points.
	if wind.Die != 7 || wind.Healing != 11 || wind.HPBefore != 20 || wind.HPAfter != 31 || wind.UsesBefore != 3 || wind.UsesAfter != 2 {
		t.Fatalf("receipt: %+v", wind)
	}
	if f.hp() != 31 || f.ledger().SecondWindSpent != 1 || f.encounter().Actors[0].HP != 31 || f.encounter().Budget.BonusAction {
		t.Fatalf("saved: hp %d ledger %+v encounter %+v", f.hp(), f.ledger(), f.encounter().Budget)
	}
	if !strings.Contains(result.Narrative, "regained 11 HP (20 to 31)") || f.number(`SELECT (stats->'custom'->>'keep')::int FROM player_characters WHERE id=$1`, f.actor) != 7 {
		t.Fatalf("narrative: %s", result.Narrative)
	}
	f.replays(request, result)

	// It is a Bonus Action, so a second use waits for the next turn.
	f.refused(second, "Bonus Action")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if p := f.previewIntent(second); !p.Available || !strings.Contains(strings.Join(p.Options, " "), "2 of 3 remain") {
		t.Fatalf("next turn: %+v", p)
	}

	// An Incapacitated Fighter cannot take the Bonus Action.
	f.trusted(func(tx pgx.Tx, encounter *combat.Encounter) error {
		_, err := engine.ApplyConditionInstance(ctx, tx, f.campaign, f.actor, encounter, srd521.ConditionInstance{ID: "daze", Condition: srd521.ConditionIncapacitated, Source: unarmedTestSource}, f.faces)
		return err
	})
	f.refused(second, "Incapacitated")
}

func TestIntegrationSecondWindWithNoUseLeft(t *testing.T) {
	f := newFighterTable(t, 3)
	f.spend(map[string]any{"second_wind_spent": 2})
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(game.ActionIntent{Kind: combat.EncounterSecondWind}, "No Second Wind use remains")
}

func TestIntegrationFighterAttackActionCounts(t *testing.T) {
	for _, want := range []struct{ level, attacks int }{{4, 1}, {5, 2}, {11, 3}, {20, 4}} {
		f := newFighterTable(t, want.level)
		f.act(combat.EncounterStart, "", f.target, 18, 1)
		if got := f.encounter().Actors[0].AttacksPerAction; got != want.attacks && !(want.attacks == 1 && got <= 1) {
			t.Fatalf("level %d: %d attacks", want.level, got)
		}
		strike := game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: srd521.UnarmedDamage}
		for i := 0; i < want.attacks; i++ {
			p := f.previewIntent(strike)
			resource := "attack-action"
			if i > 0 {
				resource = "extra-attack"
			}
			if !p.Available || p.Costs[0].ResourceID != resource {
				t.Fatalf("level %d attack %d: %+v", want.level, i+1, p)
			}
			if i == 0 && want.attacks > 1 && !strings.Contains(strings.Join(p.Options, " "), "makes ") {
				t.Fatalf("level %d: no count in %v", want.level, p.Options)
			}
			f.roll(f.request(p, f.target), 15)
		}
		f.refused(strike, "no eligible action")
	}
}

func TestIntegrationFighterActionSurge(t *testing.T) {
	f := newFighterTable(t, 17)
	surge := game.ActionIntent{Kind: srd521.ActionSurge}
	strike := game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: srd521.UnarmedDamage}
	f.refused(surge, "active ordinary encounter turn")
	f.act(combat.EncounterStart, "", f.target, 18, 1)

	// Three attacks use the Action; a fourth needs Action Surge.
	for range 3 {
		f.act(combat.EncounterUnarmed, srd521.UnarmedDamage, f.target, 15)
	}
	f.refused(strike, "no eligible action")

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(surge)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "one of 2 Action Surge uses (2 remain)") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages[1:]...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.ActionSurgeReceipt](t, result)
	if receipt.UsesBefore != 2 || receipt.UsesAfter != 1 || receipt.ExcludedAction != "Magic" || f.ledger().ActionSurgeSpent != 1 {
		t.Fatalf("receipt: %+v ledger %+v", receipt, f.ledger())
	}
	f.replays(request, result)

	// The extra Action makes a new Attack action of three attacks.
	for range 3 {
		f.act(combat.EncounterUnarmed, srd521.UnarmedDamage, f.target, 15)
	}
	f.refused(strike, "no eligible action")
	// One use a turn, though a use remains.
	f.refused(surge, "already used this turn")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)

	// The next turn spends the second use, then none remain.
	f.act(srd521.ActionSurge, "", uuid.Nil)
	if f.ledger().ActionSurgeSpent != 2 {
		t.Fatalf("ledger: %+v", f.ledger())
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.refused(surge, "one available use")
}

func TestIntegrationActionSurgeBelowLevelTwo(t *testing.T) {
	f := newFighterTable(t, 1)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(game.ActionIntent{Kind: srd521.ActionSurge}, "available use")
}

// failedSaveWaits reports the character's open failed save window.
func (f *featureTable) failedSaveWaits() bool {
	return f.number(`SELECT (stats ? 'srd521_failed_save')::int FROM player_characters WHERE id=$1`, f.actor) == 1
}

func TestIntegrationIndomitableRerollsAKnownFailedSave(t *testing.T) {
	f := newResourceTable(t, "fighter", 9, 10)
	const declaration = `{"id":"s1","ability":"dexterity","dc":15,"dc_known":true,"on_success":"half","damage_type":"fire","dice_count":2,"die_sides":6}`
	f.declare(declaration)
	f.exec(`UPDATE player_characters SET hp=50 WHERE id=$1`, f.actor)
	if sheet := f.sheet(); f.resources(sheet)["indomitable"] != "1/1" {
		t.Fatalf("sheet: %v", f.resources(sheet))
	}
	indomitable := game.ActionIntent{Kind: srd521.FailedSaveChoice, EntryID: srd521.FailedSaveIndomitable}
	// No failed save waits yet, and the old standing choice is gone.
	f.refused(indomitable, "No failed saving throw")
	f.refused(game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: "s1:indomitable"}, "No declared effect")
	p := f.previewIntent(game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: "s1"})
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "If this save fails, no damage applies until you choose Indomitable") {
		t.Fatalf("save preview: %+v", p)
	}
	// 2d6 rolls 6 and 5; the save d20 is 8 (+2 = 10) and fails. The damage
	// waits for the choice; the declaration is consumed.
	waiting := receiptAs[srd521.SaveDamageReceipt](t, f.roll(f.request(p, uuid.Nil), 6, 5, 8))
	if waiting.Outcome != "failure" || waiting.Check.Total != 10 || !slices.Equal(waiting.Waiting, []string{srd521.FailedSaveIndomitable, srd521.FailedSaveAccept}) || f.hp() != 50 || f.declared() || !f.failedSaveWaits() || f.ledger().IndomitableSpent != 0 {
		t.Fatalf("waiting: %+v hp %d", waiting, f.hp())
	}
	// Nothing else happens before the choice.
	f.refused(game.ActionIntent{Kind: srd521.ShortRest}, "waits for your choice")
	f.refused(game.ActionIntent{Kind: srd521.FailedSaveChoice, EntryID: srd521.FailedSaveInspiration}, "not available")
	before := campaignSnapshot(t, f.campaign)
	p = f.previewIntent(indomitable)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: srd521.FeatureIndomitable, Amount: 1}) || !strings.Contains(p.Options[0], "total 10 against DC 15") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	// The reroll d20 is 7, +2 and +9 = 18, which succeeds: half of 11 is 5.
	f.rollsBack(request, []int{7}, actionStages...)
	request, result := f.races(request, 7)
	saved := receiptAs[srd521.SaveDamageReceipt](t, result)
	if saved.Outcome != "success" || saved.Check.Total != 18 || saved.Indomitable == nil || saved.Indomitable.Original.Total != 10 || saved.Indomitable.UsesAfter != 0 || saved.Damage != 5 || f.hp() != 45 {
		t.Fatalf("receipt: %+v %+v hp %d", saved, saved.Indomitable, f.hp())
	}
	if f.ledger().IndomitableSpent != 1 || f.failedSaveWaits() {
		t.Fatalf("saved: %+v waits %t", f.ledger(), f.failedSaveWaits())
	}
	f.replays(request, result)

	// With no use left a failure applies at once; only a Long Rest restores it.
	f.declare(declaration)
	if r := receiptAs[srd521.SaveDamageReceipt](t, f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: "s1"}), uuid.Nil), 6, 5, 8)); len(r.Waiting) != 0 || r.Damage != 11 || f.hp() != 34 || f.failedSaveWaits() {
		t.Fatalf("no use: %+v hp %d", r, f.hp())
	}
	if short := f.restOnce(game.ActionIntent{Kind: srd521.ShortRest}); len(short.Recovered) != 0 && short.Recovered[0].ID == "indomitable" {
		t.Fatalf("short rest recovered Indomitable: %+v", short)
	}
	f.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	// Accepting the failure spends nothing and applies the whole damage.
	f.declare(declaration)
	hp := f.hp()
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: "s1"}), uuid.Nil), 6, 5, 8)
	accepted := receiptAs[srd521.SaveDamageReceipt](t, f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.FailedSaveChoice, EntryID: srd521.FailedSaveAccept}), uuid.Nil)))
	if accepted.Outcome != "failure" || accepted.Indomitable != nil || accepted.Damage != 11 || f.hp() != hp-11 || f.ledger().IndomitableSpent != 0 || f.failedSaveWaits() {
		t.Fatalf("accept: %+v hp %d", accepted, f.hp())
	}
}

func TestIntegrationIndomitableNeedsAKnownDCAndASavingThrow(t *testing.T) {
	f := newResourceTable(t, "fighter", 9, 10)
	f.exec(`UPDATE player_characters SET hp=50 WHERE id=$1`, f.actor)
	f.declare(`{"id":"s1","ability":"dexterity","dc":15,"dc_known":false,"on_success":"half","damage_type":"fire","dice_count":1,"die_sides":6}`)
	// A hidden DC: the failure is unknown, so the damage applies at once.
	p := f.previewIntent(game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: "s1"})
	if !p.Available || strings.Contains(strings.Join(p.Options, " "), "Indomitable") {
		t.Fatalf("plain save: %+v", p)
	}
	if r := receiptAs[srd521.SaveDamageReceipt](t, f.roll(f.request(p, uuid.Nil), 4, 2)); len(r.Waiting) != 0 || r.Damage != 4 || f.failedSaveWaits() {
		t.Fatalf("hidden: %+v", r)
	}
	// Indomitable is not an ability check.
	f.refused(game.ActionIntent{Kind: srd521.AbilityCheck, Ability: "strength", EntryID: srd521.FailedSaveIndomitable}, "")
	// A Fighter below level 9 has none: its failure applies at once.
	g := newResourceTable(t, "fighter", 8, 10)
	g.exec(`UPDATE player_characters SET hp=50 WHERE id=$1`, g.actor)
	g.declare(`{"id":"s1","ability":"dexterity","dc":15,"dc_known":true,"on_success":"half","damage_type":"fire","dice_count":1,"die_sides":6}`)
	if r := receiptAs[srd521.SaveDamageReceipt](t, g.roll(g.request(g.previewIntent(game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: "s1"}), uuid.Nil), 4, 2)); len(r.Waiting) != 0 || r.Damage != 4 || g.failedSaveWaits() {
		t.Fatalf("level 8: %+v", r)
	}
}

func TestIntegrationIndomitableKeepsItsUseOnASuccess(t *testing.T) {
	f := newResourceTable(t, "fighter", 9, 10)
	f.declare(`{"id":"s1","ability":"dexterity","dc":10,"dc_known":true,"on_success":"half","damage_type":"fire","dice_count":1,"die_sides":6}`)
	f.exec(`UPDATE player_characters SET hp=50 WHERE id=$1`, f.actor)
	result := f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: "s1"}), uuid.Nil), 4, 15)
	saved := receiptAs[srd521.SaveDamageReceipt](t, result)
	if saved.Outcome != "success" || saved.Indomitable != nil || len(saved.Waiting) != 0 || f.ledger().IndomitableSpent != 0 || f.failedSaveWaits() {
		t.Fatalf("receipt: %+v ledger %+v", saved, f.ledger())
	}
}

func TestIntegrationBardicInspirationDieOnAFailedSave(t *testing.T) {
	f := newResourceTable(t, "bard", 3, 10)
	f.exec(`UPDATE player_characters SET hp=20 WHERE id=$1`, f.actor)
	clock, err := game.ReadSpellClock(context.Background(), testPool, f.campaign)
	f.must(err)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_bardic_inspiration}',jsonb_build_object('die',8,'given_by','bard-1','given_at',$2::int,'expires_at',$2::int+3600)) WHERE id=$1`, f.actor, clock)
	f.declare(`{"id":"s1","ability":"dexterity","dc":15,"dc_known":true,"on_success":"half","damage_type":"fire","dice_count":2,"die_sides":6}`)
	// Dexterity +2 and proficiency +2: d20 8 gives 12 and fails.
	waiting := receiptAs[srd521.SaveDamageReceipt](t, f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: "s1"}), uuid.Nil), 6, 5, 8))
	if !slices.Equal(waiting.Waiting, []string{srd521.FailedSaveInspiration, srd521.FailedSaveAccept}) || f.hp() != 20 {
		t.Fatalf("waiting: %+v", waiting)
	}
	f.refused(game.ActionIntent{Kind: srd521.FailedSaveChoice, EntryID: srd521.FailedSaveIndomitable}, "not available")
	p := f.previewIntent(game.ActionIntent{Kind: srd521.FailedSaveChoice, EntryID: srd521.FailedSaveInspiration})
	if !p.Available || !strings.Contains(p.Options[0], "Bardic Inspiration d8") {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, []int{5}, actionStages...)
	request, result := f.races(request, 5)
	// d8 5: 17 succeeds, half of 11 is 5, and the die is expended.
	r := receiptAs[srd521.SaveDamageReceipt](t, result)
	if r.Outcome != "success" || r.Inspiration == nil || r.Inspiration.Roll != 5 || r.Check.Total != 17 || r.Damage != 5 || f.hp() != 15 || f.failedSaveWaits() {
		t.Fatalf("receipt: %+v hp %d", r, f.hp())
	}
	if f.number(`SELECT (stats ? 'srd521_bardic_inspiration')::int FROM player_characters WHERE id=$1`, f.actor) != 0 {
		t.Fatal("the die stayed")
	}
	f.replays(request, result)
}
