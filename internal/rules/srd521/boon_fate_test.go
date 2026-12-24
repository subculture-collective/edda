package srd521

import (
	"slices"
	"strings"
	"testing"
)

// fateBuild is a level 19 Fighter whose Epic Boon is Boon of Fate (Constitution
// 15 + 1), or another boon.
func fateBuild(t *testing.T, boon string) *Build {
	t.Helper()
	return featBuild(t, "fighter", func(b *Build) {
		b.FeatSelection.Background, b.FeatSelection.Species = "", ""
		b.FeatSelection.Feats = []SelectedFeat{{Grant: "level-19", Feat: boon, Increases: map[string]int{"constitution": 1}}}
	})
}

func fateHit(total int) *AttackReceipt {
	return &AttackReceipt{Weapon: "Bite", Outcome: "hit", Die: total - 4, Total: total, Damage: 7, DamageType: "piercing"}
}

func feet(n int) *int { return &n }

// #397: Improve Fate's one use, its 60-foot range, the 2d4 penalty that turns
// a hit into a miss, and its recovery at Initiative or a completed rest.
func TestBoonOfFateImproveFate(t *testing.T) {
	b := fateBuild(t, FeatBoonOfFate)
	sheet := mustFeatSheet(t, b, 19)
	if current, maximum := FateUses(sheet); current != 1 || maximum != 1 || sheet.Abilities["constitution"].Score != 16 || !slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == "feat-boon-of-fate" && c.Playable }) {
		t.Fatalf("sheet: %d/%d %+v", current, maximum, sheet.Capabilities)
	}
	// Within 60 feet a hit can take it; 61 feet, an unknown distance, a miss
	// and a natural 20 (which hits whatever the total) can't.
	if !CanFateAttack(sheet, fateHit(15), feet(60)) || CanFateAttack(sheet, fateHit(15), feet(61)) || CanFateAttack(sheet, fateHit(15), nil) {
		t.Fatal("range")
	}
	miss := fateHit(9)
	miss.Outcome = "miss"
	natural := fateHit(24)
	natural.Die, natural.Outcome = 20, "critical-hit"
	if CanFateAttack(sheet, miss, feet(5)) || CanFateAttack(sheet, natural, feet(5)) {
		t.Fatal("a miss or a natural 20 offered")
	}
	// 2d4 (3, 2) takes the total from 15 to 10, below Armor Class 11: a miss
	// with no damage. Only b is changed.
	attack := fateHit(15)
	if _, err := ResolveFateAttack(b, sheet, attack, 11, feet(61), &zeroFaces{3, 2}); err == nil || b.FeatSelection.FateSpent {
		t.Fatal("61 feet resolved")
	}
	r, err := ResolveFateAttack(b, sheet, attack, 11, feet(60), &zeroFaces{3, 2})
	if err != nil || r.Amount != 5 || !slices.Equal(r.Dice, []int{3, 2}) || r.Before != 15 || r.After != 10 || r.OutcomeBefore != "hit" || r.OutcomeAfter != "miss" || attack.Outcome != "miss" || attack.Damage != 0 || attack.Total != 10 || attack.Fate != r || !b.FeatSelection.FateSpent {
		t.Fatalf("penalty: %+v %+v %v", r, attack, err)
	}
	if note := r.Note(); !strings.Contains(note, "2d4 (3, 2) = -5, total 15 to 10. The hit becomes a miss.") {
		t.Errorf("note %q", note)
	}
	// A penalty that leaves the total at the Armor Class still hits.
	c := fateBuild(t, FeatBoonOfFate)
	held := fateHit(15)
	if r, err := ResolveFateAttack(c, mustFeatSheet(t, c, 19), held, 11, feet(5), &zeroFaces{2, 2}); err != nil || r.After != 11 || held.Outcome != "hit" || held.Damage != 7 {
		t.Fatalf("still hits: %+v %v", r, err)
	}

	// The use is spent: no second use, on an attack or a failed save.
	spent := mustFeatSheet(t, b, 19)
	if current, _ := FateUses(spent); current != 0 || CanFateAttack(spent, fateHit(15), feet(5)) || !strings.Contains(FateReason(spent), "spent until you roll Initiative") || slices.Contains(FailedSaveOptions(spent, nil, 0, nil), FailedSaveFate) {
		t.Fatalf("second use: %d %q", current, FateReason(spent))
	}
	if _, err := ResolveFateAttack(b, spent, fateHit(15), 11, feet(5), &zeroFaces{1, 1}); err == nil {
		t.Fatal("second use resolved")
	}

	// A rest that does not complete gives nothing back; any other event or a
	// preview recovers nothing either.
	for _, event := range []*RechargeEvent{nil, {Event: "initiative"}} {
		if recoverFate(b, event) != nil || !b.FeatSelection.FateSpent {
			t.Fatalf("%+v recovered", event)
		}
	}
	now := 20 * 3600
	b.FeatSelection.LastLongRest = &now
	if _, err := FeatureLongRest(b, spent, "", "rest-1", now+3600); err == nil || !b.FeatSelection.FateSpent {
		t.Fatal("a refused Long Rest recovered Improve Fate")
	}
	// A completed Short Rest does.
	r2, err := FeatureShortRest(b, spent, "", "rest-2", now+3600, nil)
	if err != nil || b.FeatSelection.FateSpent || !slices.Contains(r2.Recovered, ResourceChange{ID: FateResource, Label: "Improve Fate", Before: 0, After: 1}) {
		t.Fatalf("short rest: %+v %v", r2, err)
	}
	// So does rolling Initiative, once.
	b.FeatSelection.FateSpent = true
	if change := RecoverFateOnInitiative(b); change == nil || change.After != 1 || b.FeatSelection.FateSpent || RecoverFateOnInitiative(b) != nil {
		t.Fatalf("initiative: %+v", change)
	}

	// Without the boon there is no use, and a forged spent flag doesn't project.
	other := fateBuild(t, FeatBoonOfTruesight)
	if _, maximum := FateUses(mustFeatSheet(t, other, 19)); maximum != 0 || FateReason(mustFeatSheet(t, other, 19)) == "" {
		t.Fatal("use without the boon")
	}
	other.FeatSelection.FateSpent = true
	if _, err := featSheet(t, other, 19); err == nil {
		t.Fatal("a forged spent flag projected")
	}
}

// #397: on a failed declared save Improve Fate adds 2d4, which can turn the
// failure into a success.
func TestBoonOfFateOnAFailedSave(t *testing.T) {
	b := fateBuild(t, FeatBoonOfFate)
	sheet := mustFeatSheet(t, b, 19)
	// Constitution 16 (+3) with Fighter proficiency (+6): +9. DC 20; the d20
	// 6 gives 15, a failure.
	effect := SaveDamage{Ability: "constitution", DC: 20, DCKnown: true, DamageType: "fire", DiceCount: 2, DieSides: 6}
	options := FailedSaveOptions(sheet, nil, 0, nil)
	if !slices.Equal(options, []string{FailedSaveFate, FailedSaveAccept}) || FailedSaveLabel(FailedSaveFate) != "Improve Fate" {
		t.Fatalf("options %v", options)
	}
	r, err := ResolveSaveDamage(sheet, effect, &zeroFaces{6, 5, 6})
	if err != nil || r.Outcome != "failure" || r.Check.Total != 15 {
		t.Fatalf("save: %+v %v", r, err)
	}
	w, ok := OpenFailedSave(r, "c1", "s1", options)
	if !ok {
		t.Fatal("no window")
	}
	// 2d4 (4, 1) = 5: 20 meets the DC.
	got, err := ResolveFailedSave(sheet, *w, FailedSaveFate, Conditions{}, "", nil, 0, nil, &zeroFaces{4, 1})
	if err != nil || got.Outcome != "success" || got.Check.Total != 20 || got.Fate == nil || got.Fate.Apply != FateBonus || got.Fate.Before != 15 || got.Fate.OutcomeAfter != "success" || got.SaveDamage != 5 {
		t.Fatalf("success: %+v %v", got, err)
	}
	if !strings.Contains(got.Narrative("Mira"), "Improve Fate: 2d4 (4, 1) = +5, total 15 to 20. The failure becomes a success.") {
		t.Errorf("narrative: %s", got.Narrative("Mira"))
	}
	// 2d4 (1, 1) leaves it at 17: still a failure, full damage.
	if got, err = ResolveFailedSave(sheet, *w, FailedSaveFate, Conditions{}, "", nil, 0, nil, &zeroFaces{1, 1}); err != nil || got.Outcome != "failure" || got.Check.Total != 17 || got.SaveDamage != 11 {
		t.Fatalf("short: %+v %v", got, err)
	}
}
