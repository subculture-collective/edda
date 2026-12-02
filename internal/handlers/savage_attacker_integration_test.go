//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// newSavageTable is a level 4 Soldier Human Fighter with Savage Attacker from
// the background and Great Weapon Fighting from the Fighting Style grant,
// holding a Greatsword (2d6, Two-Handed) against a Wolf with 100 Hit Points.
func newSavageTable(t *testing.T) (*featureTable, game.ActionIntent) {
	t.Helper()
	f := newFeatEncounter(t, []map[string]any{{"grant": "background", "feat": "savage-attacker"}, {"grant": "fighting-style", "feat": "great-weapon-fighting"}}, func(fs map[string]any) { fs["background"] = "soldier" })
	f.closeWolf()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	return f, attackIntent(f.equip("greatsword", "Greatsword"))
}

// closeWolf puts the Wolf, with 100 Hit Points, within a melee weapon's reach.
func (f *featureTable) closeWolf() {
	f.t.Helper()
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
}

func choice(entry string) game.ActionIntent {
	return game.ActionIntent{Kind: combat.EncounterDamageChoice, EntryID: entry}
}

func wolfHP(f *featureTable) int {
	return f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
}

func TestIntegrationSavageAttackerHoldsTheHitUntilTheChoice(t *testing.T) {
	f, strike := newSavageTable(t)
	// Dexterity-free Strength 3 + Proficiency 2: d20 15 hits the Wolf's AC 13.
	// The first roll of 2d6 is 1 and 2, Great Weapon Fighting counts both as
	// 3; the second is 6 and 4.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(strike)
	if !p.Available || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{15, 1, 2, 6, 4}, actionStages[1:]...)
	result := f.roll(request, 15, 1, 2, 6, 4)
	hit := receiptAs[srd521.AttackReceipt](t, result)
	savage := hit.SavageAttacker
	if hit.Outcome != "hit" || savage == nil || savage.Chosen != 0 || len(savage.Rolls) != 2 ||
		!slices.Equal(savage.Rolls[0].Dice, []int{3, 3}) || !slices.Equal(savage.Rolls[0].Raw, []int{1, 2}) || !slices.Equal(savage.Rolls[1].Dice, []int{6, 4}) || savage.Rolls[1].Raw != nil {
		t.Fatalf("rolls: %+v", hit)
	}
	if wolfHP(f) != 100 || f.encounter().Active().Savage == nil || !f.encounter().Budget.SavageUsed || !strings.Contains(result.Narrative, "no damage has applied yet") {
		t.Fatalf("held: hp %d %+v %s", wolfHP(f), f.encounter().Budget, result.Narrative)
	}
	f.replays(request, result)

	// Everything else waits, the turn cannot end, and a bad choice is refused.
	f.refused(game.ActionIntent{Kind: combat.EncounterEndTurn}, "waits for your choice")
	f.refused(strike, "waits for your choice")
	f.refused(choice("third"), "first or the second")
	f.refused(game.ActionIntent{Kind: combat.EncounterDamageChoice}, "first or the second")

	// Previewing a roll rolls and writes nothing, and says what it does.
	untouched := campaignSnapshot(t, f.campaign)
	preview := f.previewIntent(choice(srd521.SavageSecond))
	text := strings.Join(preview.Options, " ")
	if !preview.Available || !strings.Contains(text, "6 + 4") || !strings.Contains(text, "total 10") || campaignSnapshot(t, f.campaign) != untouched {
		t.Fatalf("choice preview: %+v", preview)
	}
	picked := f.request(preview, uuid.Nil)
	f.rollsBack(picked, nil, actionStages[1:]...)
	done := f.roll(picked)
	final := receiptAs[srd521.AttackReceipt](t, done)
	// The second roll's 10 and Strength 3.
	if final.Damage != 13 || !slices.Equal(final.DamageDice, []int{6, 4}) || final.SavageAttacker.Chosen != 2 || final.GreatWeaponFighting != nil || wolfHP(f) != 87 {
		t.Fatalf("second: %+v hp %d", final, wolfHP(f))
	}
	if f.encounter().Active().Savage != nil || !f.encounter().Budget.SavageUsed {
		t.Fatalf("window: %+v", f.encounter().Budget)
	}
	f.replays(picked, done)
	// The window is closed: the same choice again, and a second hit this turn,
	// find nothing to settle.
	f.refused(choice(srd521.SavageFirst), "No Savage Attacker choice")
}

func TestIntegrationSavageAttackerFirstRollKeepsGreatWeaponFighting(t *testing.T) {
	f, strike := newSavageTable(t)
	f.roll(f.request(f.previewIntent(strike), f.target), 15, 1, 2, 6, 4)
	done := f.roll(f.request(f.previewIntent(choice(srd521.SavageFirst)), uuid.Nil))
	final := receiptAs[srd521.AttackReceipt](t, done)
	// 3 + 3 from the treated 1 and 2, plus Strength 3.
	if final.Damage != 9 || final.GreatWeaponFighting == nil || !slices.Equal(final.GreatWeaponFighting.Raw, []int{1, 2}) || !slices.Equal(final.DamageDice, []int{3, 3}) || wolfHP(f) != 91 {
		t.Fatalf("first: %+v hp %d", final, wolfHP(f))
	}
}

func TestIntegrationSavageAttackerMissAndNewTurn(t *testing.T) {
	f, strike := newSavageTable(t)
	// A miss opens nothing and spends nothing.
	miss := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(f.previewIntent(strike), f.target), 2))
	if miss.Outcome != "miss" || miss.SavageAttacker != nil || f.encounter().Active().Savage != nil || f.encounter().Budget.SavageUsed {
		t.Fatalf("miss: %+v", miss)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
}

func TestIntegrationGreatWeaponFightingWithoutSavageAttacker(t *testing.T) {
	f := newFeatEncounter(t, []map[string]any{{"grant": "background", "feat": "alert"}, {"grant": "fighting-style", "feat": "great-weapon-fighting"}}, nil)
	f.closeWolf()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	greatsword := f.equip("greatsword", "Greatsword")
	// 2d6 of 1 and 2 count as 3 and 3: no window, the damage applies at once.
	hit := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(f.previewIntent(attackIntent(greatsword)), f.target), 15, 1, 2))
	if hit.Damage != 9 || hit.GreatWeaponFighting == nil || !slices.Equal(hit.GreatWeaponFighting.Raw, []int{1, 2}) || hit.SavageAttacker != nil || wolfHP(f) != 91 {
		t.Fatalf("gwf: %+v hp %d", hit, wolfHP(f))
	}
}
