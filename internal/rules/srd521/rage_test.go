package srd521

import (
	"slices"
	"testing"
)

func TestRageEntrySpendsOneUse(t *testing.T) {
	f := newFeatureBuild(t, "barbarian7")
	sheet := f.sheet()
	state, receipt, err := EnterRage(&f.build, sheet, "action-1", 3)
	if err != nil || state.StartRound != 3 || state.Round != 3 || receipt.Mode != "enter" || receipt.UsesBefore != 4 || receipt.UsesAfter != 3 || receipt.LastsUntil != 4 || f.build.Features.RageSpent != 1 {
		t.Fatalf("enter: %+v %+v %v", state, receipt, err)
	}
	if current, maximum := RageUses(f.sheet()); current != 3 || maximum != 4 {
		t.Fatalf("uses %d/%d", current, maximum)
	}
	// The last use goes, and then none remains.
	f.build.Features.RageSpent = 3
	if _, _, err := EnterRage(&f.build, f.sheet(), "action-2", 1); err != nil {
		t.Fatal(err)
	}
	if reason := RageEntryReason(&f.build, f.sheet()); reason != "No Rage use remains." {
		t.Fatalf("spent: %q", reason)
	}
	for name, mutate := range map[string]func(*featureBuild){
		"monk":     func(f *featureBuild) { *f = *newFeatureBuild(t, "monk7") },
		"no actor": func(f *featureBuild) { f.build.Features = nil },
	} {
		g := newFeatureBuild(t, "barbarian2")
		sheet := g.sheet()
		mutate(g)
		if g.name == "monk7" {
			sheet = g.sheet()
		}
		if _, _, err := EnterRage(&g.build, sheet, "action", 1); err == nil {
			t.Errorf("%s entered a Rage", name)
		}
	}
	g := newFeatureBuild(t, "barbarian2")
	sheet = g.sheet()
	g.build.Armor = "chain-mail"
	if reason := RageEntryReason(&g.build, sheet); reason != "You can't enter a Rage while wearing Heavy armor." {
		t.Fatalf("heavy armor: %q", reason)
	}
	// A forged sheet capability outside the fixture grants nothing.
	forged := &CharacterSheet{Scope: "fighter-2", Capabilities: []Capability{{ID: FeatureRage, Playable: true}}, Resources: []Resource{{ID: FeatureRage, Current: 2, Maximum: 2}}}
	if current, _ := RageUses(forged); current != 0 {
		t.Fatal("forged Rage")
	}
}

func TestRageLastsUntilTheEndOfTheNextTurn(t *testing.T) {
	sheet := newFeatureBuild(t, "barbarian2").sheet()
	r := &RageState{ID: "a", StartRound: 2, Round: 2}
	if r.EndsAfterTurn(2) || !r.EndsAfterTurn(3) {
		t.Fatal("entry turn")
	}
	if _, err := ExtendRage(r, sheet, 2); err == nil {
		t.Fatal("extended on the entry turn")
	}
	receipt, err := ExtendRage(r, sheet, 3)
	if err != nil || receipt.Mode != "extend" || receipt.UsesBefore != receipt.UsesAfter || r.Round != 3 || r.EndsAfterTurn(3) || !r.EndsAfterTurn(4) {
		t.Fatalf("extend: %+v %+v %v", r, receipt, err)
	}
	// Ten minutes is 100 rounds: the last extension is in round 99 of the
	// Rage, and it ends after the player's turn in round 100.
	r = &RageState{ID: "a", StartRound: 1, Round: 98}
	if _, err := ExtendRage(r, sheet, 99); err != nil {
		t.Fatal(err)
	}
	if r.EndsAfterTurn(99) || !r.EndsAfterTurn(100) {
		t.Fatal("ten minutes")
	}
	if _, err := ExtendRage(r, sheet, 100); err == nil {
		t.Fatal("extended past ten minutes")
	}
	if _, err := ExtendRage(nil, sheet, 3); err == nil {
		t.Fatal("extended no Rage")
	}
}

func TestFeatureShortRestSpendsHitDiceOneAtATime(t *testing.T) {
	for _, tc := range []struct {
		name, fixture, entry string
		hp, constitution     int
		faces                zeroFaces
		hpAfter, diceAfter   int
		rolled               []int
	}{
		// d12 + 2 each, capped at the 68 maximum.
		{"two dice", "barbarian7", "hit-dice-2", 40, 0, zeroFaces{5, 9}, 58, 5, []int{5, 9}},
		{"stops at maximum", "barbarian7", "hit-dice-3", 60, 0, zeroFaces{12}, 68, 6, []int{12}},
		{"no dice", "barbarian7", "", 40, 0, nil, 40, 7, nil},
		{"monk d8", "monk7", "hit-dice-1", 10, 0, zeroFaces{8}, 20, 6, []int{8}},
		// Constitution 6 (-2): a 1 on the d12 still heals 1.
		{"minimum one", "barbarian2", "hit-dice-1", 5, 6, zeroFaces{1}, 6, 1, []int{1}},
	} {
		f := newFeatureBuild(t, tc.fixture)
		if tc.constitution != 0 {
			// Maximum HP 10 + 5 at level 2.
			f.build.Abilities["constitution"], f.hp = tc.constitution, 15
		}
		sheet, err := Project(f.stats(nil), f.level, tc.hp, f.hp, f.xp)
		if err != nil {
			t.Fatal(err)
		}
		faces := slices.Clone(tc.faces)
		r, err := Lifecycle(&f.build, sheet, ShortRest, tc.entry, "action-1", 100, &faces)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if len(faces) != 0 || r.HPAfter != tc.hpAfter || r.HitDiceAfter != tc.diceAfter || f.build.HitDice != tc.diceAfter || !slices.Equal(r.HealingDice, tc.rolled) || r.TimeAfter != 3700 {
			t.Errorf("%s: %+v", tc.name, r)
		}
		if r.Recharge == nil || *r.Recharge != (RechargeEvent{Event: RestCompleted, ActionID: "action-1", CompletedAt: 3700}) {
			t.Errorf("%s: recharge %+v", tc.name, r.Recharge)
		}
		// Nothing was spent, so nothing is recovered.
		_, rages := RageUses(sheet)
		if f.build.Features.RageSpent != 0 || (rages == 0) != (r.Rage == nil) || (r.Rage != nil && *r.Rage != (UsesChange{Before: rages, After: rages})) {
			t.Errorf("%s: Rage %+v", tc.name, r.Rage)
		}
	}
	f := newFeatureBuild(t, "barbarian2")
	f.build.Features.RageSpent = 1
	sheet := f.sheet()
	for name, tc := range map[string]struct {
		kind, entry string
		hp          int
	}{
		"too many dice":   {ShortRest, "hit-dice-3", 23},
		"zero dice":       {ShortRest, "hit-dice-0", 23},
		"padded entry":    {ShortRest, "hit-dice-01", 23},
		"other entry":     {ShortRest, "hit-die", 23},
		"long rest entry": {LongRest, "hit-dice-1", 23},
		"long at 0 HP":    {LongRest, "", 0},
		"at 0 HP":         {ShortRest, "", 0},
		"wait one minute": {WaitMinute, "", 23},
	} {
		s := *sheet
		s.HP.Value = tc.hp
		faces := zeroFaces{4, 4, 4}
		before := f.build
		if _, err := Lifecycle(&f.build, &s, tc.kind, tc.entry, "action", 0, &faces); err == nil || len(faces) != 3 || f.build.HitDice != before.HitDice {
			t.Errorf("%s: accepted or rolled: %v", name, err)
		}
	}
	if f.build.Features.RageSpent != 1 {
		t.Fatal("a refused rest changed Rage")
	}
}

func TestIndomitableMightReplacesALowStrengthTotal(t *testing.T) {
	high := newFeatureBuild(t, "barbarian18").sheet()
	seven := newFeatureBuild(t, "barbarian7").sheet()
	for _, tc := range []struct {
		name   string
		sheet  *CharacterSheet
		check  Check
		face   int
		total  int
		rolled int
	}{
		// Strength 20: save +11, check +5, Athletics +11.
		{"low save", high, Check{Kind: SavingThrow, Ability: "strength"}, 2, 20, 13},
		{"low check", high, Check{Kind: AbilityCheck, Ability: "strength"}, 9, 20, 14},
		{"athletics", high, Check{Kind: AbilityCheck, Ability: "strength", Skill: "athletics"}, 3, 20, 14},
		{"equal keeps the roll", high, Check{Kind: AbilityCheck, Ability: "strength"}, 15, 20, 0},
		{"high keeps the roll", high, Check{Kind: SavingThrow, Ability: "strength"}, 12, 23, 0},
		{"dexterity", high, Check{Kind: SavingThrow, Ability: "dexterity"}, 2, 4, 0},
		{"level 7", seven, Check{Kind: SavingThrow, Ability: "strength"}, 2, 8, 0},
	} {
		faces := zeroFaces{tc.face}
		resolution, err := ResolveCheck(tc.sheet, tc.check, Difficulty{Value: 20, OutcomeKnown: true}, &faces)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		r := resolution.PlayerReceipt()
		replaced := r.IndomitableMight != nil
		if r.Total != tc.total || replaced != (tc.rolled != 0) || (replaced && (r.IndomitableMight.RolledTotal != tc.rolled || r.IndomitableMight.Score != 20 || r.Dice[0].Value != tc.face)) || slices.Contains(r.SourceIDs, prefix+"barbarian/indomitable-might") != replaced {
			t.Errorf("%s: %+v", tc.name, r)
		}
		if replaced && (!resolution.Success() || r.Outcome != "success") {
			t.Errorf("%s: the score did not meet DC 20", tc.name)
		}
	}
}

// #463: from level 6 a Berserker's Rage keeps Charmed and Frightened away, and no other
// condition. A Barbarian of a lower level, or without that subclass, keeps none away.
func TestMindlessRageKeepsTwoConditionsAway(t *testing.T) {
	raging := func(level int) *RageState {
		f := barbarianAdvancer(t, level)
		state, _, err := EnterRage(&f.build, f.sheet(), "action", 1)
		if err != nil {
			t.Fatal(err)
		}
		return state
	}
	rage := raging(6)
	for condition, want := range map[string]bool{ConditionCharmed: true, ConditionFrightened: true, ConditionBlinded: false, ConditionPoisoned: false, ConditionStunned: false} {
		if rage.Immune(condition) != want {
			t.Errorf("%s: immune %t", condition, !want)
		}
	}
	if !slices.Equal(MindlessRageConditions, []string{ConditionCharmed, ConditionFrightened}) {
		t.Errorf("the Rage ends %v", MindlessRageConditions)
	}
	if raging(5).Immune(ConditionCharmed) || raging(2).Immune(ConditionFrightened) || (*RageState)(nil).Immune(ConditionCharmed) {
		t.Error("someone else has Mindless Rage")
	}
}
