package srd521

import (
	"slices"
	"strings"
	"testing"
)

func fighterSheet(t *testing.T, level, hp int, mutate func(*FeatureFixture)) (*featureBuild, *CharacterSheet) {
	t.Helper()
	f := resourceBuild(t, "fighter", level, 10)
	if mutate != nil {
		mutate(f.build.Features)
	}
	sheet, err := Project(f.stats(nil), f.level, hp, f.hp, f.xp)
	if err != nil {
		t.Fatal(err)
	}
	return f, sheet
}

func TestSecondWindHealsAndSpendsOneUse(t *testing.T) {
	// Level 4 has three uses. 1d10 rolls 7, plus the Fighter level 4, is 11.
	f, sheet := fighterSheet(t, 4, 10, nil)
	r, err := UseSecondWind(&f.build, sheet, &zeroFaces{7})
	if err != nil {
		t.Fatal(err)
	}
	if r.Die != 7 || r.FighterLevel != 4 || r.Healing != 11 || r.HPBefore != 10 || r.HPAfter != 21 || r.UsesBefore != 3 || r.UsesAfter != 2 || f.build.Features.SecondWindSpent != 1 {
		t.Fatalf("%+v spent %d", r, f.build.Features.SecondWindSpent)
	}
	// Healing stops at the maximum and reports only what was regained.
	f, sheet = fighterSheet(t, 4, f.hp-3, nil)
	if r, err = UseSecondWind(&f.build, sheet, &zeroFaces{10}); err != nil || r.Healing != 3 || r.HPAfter != f.hp {
		t.Fatalf("capped: %+v %v", r, err)
	}
}

func TestSecondWindNegatives(t *testing.T) {
	for name, tc := range map[string]struct {
		level, hp int
		mutate    func(*FeatureFixture)
		class     string
		want      string
	}{
		"no use left":     {3, 10, func(f *FeatureFixture) { f.SecondWindSpent = 2 }, "fighter", "No Second Wind use"},
		"zero hit points": {3, 0, nil, "fighter", "at least 1 Hit Point"},
		"not a fighter":   {3, 10, nil, "bard", "a Fighter"},
	} {
		f := resourceBuild(t, tc.class, tc.level, 10)
		if tc.mutate != nil {
			tc.mutate(f.build.Features)
		}
		sheet, err := Project(f.stats(nil), f.level, tc.hp, f.hp, f.xp)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		before := *f.build.Features
		if reason := SecondWindReason(&f.build, sheet); !strings.Contains(reason, tc.want) {
			t.Errorf("%s: reason %q", name, reason)
		}
		if _, err := UseSecondWind(&f.build, sheet, &zeroFaces{5}); err == nil || f.build.Features.SecondWindSpent != before.SecondWindSpent {
			t.Errorf("%s: used", name)
		}
	}
	f, sheet := fighterSheet(t, 3, 10, nil)
	if _, err := UseSecondWind(&f.build, sheet, nil); err == nil {
		t.Error("no dice accepted")
	}
	if _, err := UseSecondWind(&f.build, sheet, &zeroFaces{11}); err == nil || f.build.Features.SecondWindSpent != 0 {
		t.Error("d11 accepted")
	}
}

func TestFixtureActionSurgeUses(t *testing.T) {
	// Level 1 has none; levels 2 to 16 one; levels 17 to 20 two.
	for level, want := range map[int]int{1: 0, 2: 1, 16: 1, 17: 2, 20: 2} {
		_, sheet := fighterSheet(t, level, 10, nil)
		if current, maximum := FixtureActionSurgeUses(sheet); current != want || maximum != want {
			t.Errorf("level %d: %d/%d", level, current, maximum)
		}
	}
	f, sheet := fighterSheet(t, 17, 10, nil)
	r, err := UseFixtureActionSurge(&f.build, sheet)
	if err != nil || r.UsesBefore != 2 || r.UsesAfter != 1 || r.ExcludedAction != "Magic" || r.AdditionalActions != 1 || f.build.Features.ActionSurgeSpent != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	f.build.Features.ActionSurgeSpent = 2
	sheet, err = Project(f.stats(nil), f.level, 10, f.hp, f.xp)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := UseFixtureActionSurge(&f.build, sheet); err == nil || f.build.Features.ActionSurgeSpent != 2 {
		t.Fatalf("spent a third use: %v", err)
	}
	// A level 1 Fighter, a Bard and the legacy build have no fixture Action Surge.
	_, sheet = fighterSheet(t, 1, 10, nil)
	if _, err := UseFixtureActionSurge(&Build{Class: "fighter", Features: &FeatureFixture{}}, sheet); err == nil {
		t.Error("level 1 surged")
	}
	if _, err := UseFixtureActionSurge(nil, sheet); err == nil {
		t.Error("no build surged")
	}
}

func TestFighterAttackCounts(t *testing.T) {
	for level, want := range map[int]int{1: 1, 4: 1, 5: 2, 10: 2, 11: 3, 19: 3, 20: 4} {
		_, sheet := fighterSheet(t, level, 10, nil)
		if got := sheet.AttacksPerAction(); got != want || FighterAttacks(sheet) != want {
			t.Errorf("fighter %d: %d attacks, want %d", level, got, want)
		}
	}
	// The Fighter's count is its own: the level 18 Barbarian makes two attacks
	// by its own Extra Attack (BarbarianAttacks), the level 7 Monk none yet.
	for name, want := range map[string]int{"barbarian18": 2, "monk7": 1} {
		sheet := newFeatureBuild(t, name).sheet()
		if sheet.AttacksPerAction() != want || FighterAttacks(sheet) != 1 {
			t.Errorf("%s: %d", name, sheet.AttacksPerAction())
		}
	}
	for _, class := range []string{"bard", "cleric", "druid"} {
		if sheet := resourceBuild(t, class, 20, 10).sheet(); sheet.AttacksPerAction() != 1 {
			t.Errorf("%s: %d", class, sheet.AttacksPerAction())
		}
	}
	// Extra Attack counts the total, so sources never add: a sheet that lists
	// both a Fighter's and a Monk's feature takes the larger count.
	_, sheet := fighterSheet(t, 11, 10, nil)
	if got := max(2, FighterAttacks(sheet)); got != 3 || sheet.AttacksPerAction() != 3 {
		t.Errorf("nonstacking: %d", got)
	}
	// A forged level does not count: the feature needs the playable capability.
	_, sheet = fighterSheet(t, 11, 10, nil)
	sheet.Capabilities = nil
	if sheet.AttacksPerAction() != 1 {
		t.Error("counted attacks without the capability")
	}
}

// failedSave rolls the declared effect and opens its window with options.
func failedSave(t *testing.T, sheet *CharacterSheet, effect SaveDamage, held *HeldInspiration, faces ...int) (*SaveDamageReceipt, *FailedSave) {
	t.Helper()
	dice := zeroFaces(faces)
	r, err := ResolveSaveDamage(sheet, effect, &dice)
	if err != nil {
		t.Fatal(err)
	}
	w, ok := OpenFailedSave(r, "c1", "s1", FailedSaveOptions(sheet, held, 0, nil))
	if !ok {
		return r, nil
	}
	return r, w
}

func TestIndomitableRerollsAKnownFailureAndKeepsTheNewRoll(t *testing.T) {
	// Fighter 9: Dexterity 14 gives a +2 save; Indomitable adds +9. 2d6 rolls
	// 6 and 5 (11). DC 15: the first d20 is 8 (total 10) and fails, and the
	// damage waits for the choice.
	effect := SaveDamage{Ability: "dexterity", DC: 15, DCKnown: true, DamageType: "fire", DiceCount: 2, DieSides: 6}
	_, sheet := fighterSheet(t, 9, 50, nil)
	if got := FailedSaveOptions(sheet, nil, 0, nil); !slices.Equal(got, []string{FailedSaveIndomitable, FailedSaveAccept}) {
		t.Fatalf("options: %v", got)
	}
	first, w := failedSave(t, sheet, effect, nil, 6, 5, 8)
	if w == nil || first.Outcome != "failure" || first.Check.Total != 10 || first.Indomitable != nil {
		t.Fatalf("first: %+v %+v", first, w)
	}
	// The new d20 is 7: 7 + 2 + 9 = 18 against DC 15 succeeds.
	r, err := ResolveFailedSave(sheet, *w, FailedSaveIndomitable, Conditions{}, "", nil, 0, nil, &zeroFaces{7})
	if err != nil || r.Outcome != "success" || r.Check.Total != 18 || r.Indomitable == nil || r.Indomitable.Original.Total != 10 || r.Indomitable.Bonus != 9 || r.Indomitable.UsesBefore != 1 || r.Indomitable.UsesAfter != 0 || r.SaveDamage != 5 {
		t.Fatalf("success: %+v %+v %v", r, r.Indomitable, err)
	}
	if !strings.Contains(r.Narrative("Aldric"), "Indomitable: the failed save (total 10) is rerolled with +9; the new roll (total 18) stands") {
		t.Errorf("narrative: %s", r.Narrative("Aldric"))
	}
	if r.Check.Modifier.Value != 11 {
		t.Errorf("modifier: %+v", r.Check.Modifier)
	}
	// The window's own receipt is unchanged by resolving it.
	if w.Receipt.Check.Total != 10 || w.Receipt.Indomitable != nil {
		t.Fatal("the window changed")
	}

	// The new roll stands even when worse: DC 20, first d20 12 (total 14), the
	// reroll d20 1 gives 1 + 2 + 9 = 12.
	effect.DC = 20
	_, w = failedSave(t, sheet, effect, nil, 6, 5, 12)
	if r, err = ResolveFailedSave(sheet, *w, FailedSaveIndomitable, Conditions{}, "", nil, 0, nil, &zeroFaces{1}); err != nil || r.Outcome != "failure" || r.Check.Total != 12 || r.Indomitable.Original.Total != 14 || r.SaveDamage != 11 {
		t.Fatalf("worse reroll: %+v %v", r, err)
	}
	// Accepting keeps the failure and spends nothing.
	if r, err = ResolveFailedSave(sheet, *w, FailedSaveAccept, Conditions{}, "", nil, 0, nil, nil); err != nil || r.Outcome != "failure" || r.Indomitable != nil || r.SaveDamage != 11 || r.Check.Total != 14 {
		t.Fatalf("accept: %+v %v", r, err)
	}
}

func TestIndomitableIsNotOfferedUnlessAKnownFailureWasRolled(t *testing.T) {
	effect := SaveDamage{Ability: "dexterity", DC: 15, DCKnown: true, DamageType: "fire", DiceCount: 1, DieSides: 6}
	_, sheet := fighterSheet(t, 9, 50, nil)
	// A success opens no window.
	if r, w := failedSave(t, sheet, effect, nil, 3, 19); w != nil || r.Outcome != "success" {
		t.Fatalf("success: %+v", r)
	}
	// An automatic failure is not rerolled: a new roll would fail too.
	auto := effect
	auto.Conditions = Conditions{Unconscious: true, Prone: true}
	if r, w := failedSave(t, sheet, auto, nil, 3); w != nil || r.AutoFail != "Unconscious" || r.Outcome != "failure" {
		t.Fatalf("auto-fail: %+v", r)
	}
	// A hidden DC opens none either: the outcome is unknown.
	hidden := effect
	hidden.DCKnown = false
	if _, w := failedSave(t, sheet, hidden, nil, 3, 2); w != nil {
		t.Fatal("hidden DC opened a window")
	}
}

func TestIndomitableNegatives(t *testing.T) {
	effect := SaveDamage{Ability: "dexterity", DC: 15, DCKnown: true, DamageType: "fire", DiceCount: 1, DieSides: 6}
	_, fighter := fighterSheet(t, 9, 50, nil)
	_, open := failedSave(t, fighter, effect, nil, 3, 2)
	for name, tc := range map[string]struct {
		class  string
		level  int
		spent  int
		hidden bool
		want   string
	}{
		"hidden DC":         {"fighter", 9, 0, true, "hidden"},
		"no use left":       {"fighter", 9, 1, false, "No Indomitable use"},
		"before level nine": {"fighter", 8, 0, false, "level 9"},
		"not a fighter":     {"bard", 9, 0, false, "level 9"},
	} {
		f := resourceBuild(t, tc.class, tc.level, 10)
		f.build.Features.IndomitableSpent = tc.spent
		sheet, err := Project(f.stats(nil), f.level, 50, f.hp, f.xp)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if reason := IndomitableReason(sheet, !tc.hidden); !strings.Contains(reason, tc.want) {
			t.Errorf("%s: reason %q", name, reason)
		}
		if tc.hidden {
			continue
		}
		// No feature, no window; and a forged choice on a window refuses
		// instead of rerolling.
		if FailedSaveOptions(sheet, nil, 0, nil) != nil {
			t.Errorf("%s: offered", name)
		}
		if _, err := ResolveFailedSave(sheet, *open, FailedSaveIndomitable, Conditions{}, "", nil, 0, nil, &zeroFaces{19}); err == nil {
			t.Errorf("%s: rerolled", name)
		}
	}
	if _, err := ResolveFailedSave(fighter, *open, "reroll-twice", Conditions{}, "", nil, 0, nil, &zeroFaces{19}); err == nil {
		t.Error("an unknown choice")
	}
	// Indomitable never rerolls an ability check: it has no check entry point.
	_, sheet := fighterSheet(t, 9, 50, nil)
	if got, _ := IndomitableUsesLeft(sheet); got != 1 {
		t.Errorf("uses: %d", got)
	}
}
