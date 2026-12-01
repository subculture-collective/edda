package srd521

import (
	"slices"
	"testing"
)

func TestFeatureLongRestRecoversAllAndWaitsSixteenHours(t *testing.T) {
	f := newFeatureBuild(t, "barbarian7")
	f.build.HitDice, f.build.Features.RageSpent = 2, 3
	sheet, err := Project(f.stats(nil), f.level, 5, f.hp, f.xp)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Lifecycle(&f.build, sheet, LongRest, "", "action-1", 1000, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.TimeAfter != 1000+8*3600 || r.HPAfter != f.hp || r.HitDiceAfter != 7 || f.build.HitDice != 7 || *f.build.Features.LastLongRest != r.TimeAfter {
		t.Fatalf("long rest: %+v", r)
	}
	if r.Recharge == nil || *r.Recharge != (RechargeEvent{Event: LongRestCompleted, ActionID: "action-1", CompletedAt: r.TimeAfter}) || r.Rage == nil || *r.Rage != (UsesChange{Before: 1, After: 4}) || f.build.Features.RageSpent != 0 {
		t.Fatalf("recharge %+v rage %+v", r.Recharge, r.Rage)
	}
	// The next Long Rest waits 16 hours after this one finished.
	if _, err := Lifecycle(&f.build, f.sheet(), LongRest, "", "action-2", r.TimeAfter+16*3600-1, nil); err == nil {
		t.Fatal("rested again within 16 hours")
	}
	if _, err := Lifecycle(&f.build, f.sheet(), LongRest, "", "action-2", r.TimeAfter+16*3600, nil); err != nil {
		t.Fatal(err)
	}
}

func TestFeatureLongRestInterruptions(t *testing.T) {
	// Each resumed interruption adds an hour.
	f := newFeatureBuild(t, "barbarian2")
	f.build.Features.RageSpent = 2
	r, err := FeatureLongRest(&f.build, f.sheet(), "resumed-2", "a", 0)
	if err != nil || r.TimeAfter != 10*3600 || r.Resumed != 2 || r.Recharge.Event != LongRestCompleted || f.build.Features.RageSpent != 0 {
		t.Fatalf("resumed: %+v %v", r, err)
	}
	// A rest stopped after an hour or more gives a Short Rest's benefits: one
	// Rage use, no Hit Dice or HP, and the 16-hour wait does not start.
	f = newFeatureBuild(t, "barbarian2")
	f.build.HitDice, f.build.Features.RageSpent = 0, 2
	sheet, err := Project(f.stats(nil), f.level, 3, f.hp, f.xp)
	if err != nil {
		t.Fatal(err)
	}
	r, err = FeatureLongRest(&f.build, sheet, "stopped-after-3", "a", 0)
	if err != nil || r.TimeAfter != 3*3600 || r.StoppedAfterHours != 3 || r.HPAfter != 3 || f.build.HitDice != 0 || r.Recharge.Event != RestCompleted || *r.Rage != (UsesChange{Before: 0, After: 1}) || f.build.Features.LastLongRest != nil {
		t.Fatalf("stopped: %+v %v", r, err)
	}
	for _, entry := range []string{"resumed-0", "resumed-9", "stopped-after-0", "stopped-after-8", "stopped-after-03", "hit-dice-1", "x"} {
		g := newFeatureBuild(t, "barbarian2")
		if _, err := FeatureLongRest(&g.build, g.sheet(), entry, "a", 0); err == nil {
			t.Errorf("%s accepted", entry)
		}
	}
	g := newFeatureBuild(t, "barbarian2")
	if _, err := FeatureLongRest(&g.build, g.sheet(), "", "", 0); err == nil {
		t.Error("no action ID")
	}
}

func TestRageRecoveryReadsOnlyCompletedRestEvents(t *testing.T) {
	f := newFeatureBuild(t, "barbarian18")
	f.build.Features.RageSpent = 5
	sheet := f.sheet()
	if c := RecoverRage(&f.build, sheet, &RechargeEvent{Event: RestCompleted}); *c != (UsesChange{Before: 1, After: 2}) {
		t.Fatalf("short: %+v", c)
	}
	if c := RecoverRage(&f.build, sheet, &RechargeEvent{Event: "rest-interrupted"}); c != nil || f.build.Features.RageSpent != 4 {
		t.Fatalf("other event: %+v", c)
	}
	if c := RecoverRage(&f.build, sheet, nil); c != nil {
		t.Fatal("no event")
	}
	monk := newFeatureBuild(t, "monk7")
	if c := RecoverRage(&monk.build, monk.sheet(), &RechargeEvent{Event: LongRestCompleted}); c != nil {
		t.Fatal("Monk Rage")
	}
}

func TestRageModifiers(t *testing.T) {
	for name, want := range map[string]int{"barbarian2": 2, "barbarian7": 2, "barbarian18": 4, "monk7": 0} {
		if got := RageDamage(newFeatureBuild(t, name).sheet()); got != want {
			t.Errorf("%s Rage Damage %d, want %d", name, got, want)
		}
	}
	// Resistance halves Bludgeoning, Piercing and Slashing once, even with a
	// second source of the same type.
	sources := append(RageResistances("r1"), ResistanceSource{ID: "other", DamageType: "slashing", Name: "Other", Origin: "Other", Ends: "never"})
	for damageType, want := range map[string]int{"bludgeoning": 4, "piercing": 4, "slashing": 4, "fire": 9} {
		got, _, err := ApplyResistance(sources, DamagePart{Type: damageType, Amount: 9})
		if err != nil || got != want {
			t.Errorf("%s: %d %v", damageType, got, err)
		}
	}
	// Rage Damage joins a Strength hit only.
	sheet := newFeatureBuild(t, "barbarian2").sheet()
	hit := &AttackReceipt{Outcome: "hit", Damage: 4, DamageModifier: 4}
	ApplyRageDamage(sheet, hit)
	if hit.Damage != 6 || hit.DamageModifier != 6 || hit.RageDamage != 2 || !slices.Contains(hit.SourceIDs, rageSource) {
		t.Fatalf("hit: %+v", hit)
	}
	miss := &AttackReceipt{Outcome: "miss"}
	ApplyRageDamage(sheet, miss)
	if miss.Damage != 0 || miss.RageDamage != 0 {
		t.Fatalf("miss: %+v", miss)
	}
	// Advantage on Strength checks and saves, not Dexterity, and only while
	// raging.
	for _, tc := range []struct {
		check Check
		mode  string
	}{
		{Check{Kind: SavingThrow, Ability: "strength", Raging: true}, "advantage"},
		{Check{Kind: AbilityCheck, Ability: "strength", Skill: "athletics", Raging: true}, "advantage"},
		{Check{Kind: SavingThrow, Ability: "strength"}, "ordinary"},
		{Check{Kind: SavingThrow, Ability: "constitution", Raging: true}, "ordinary"},
	} {
		faces := zeroFaces{3, 15}
		resolution, err := ResolveCheck(sheet, tc.check, Difficulty{Value: 10}, &faces)
		if err != nil {
			t.Fatal(err)
		}
		r := resolution.PlayerReceipt()
		if r.Mode != tc.mode || slices.Contains(r.AdvantageFrom, RageAdvantage) != (tc.mode == "advantage") {
			t.Errorf("%+v: %+v", tc.check, r)
		}
	}
	monk := newFeatureBuild(t, "monk7").sheet()
	if RageCheckApplies(monk, Check{Kind: SavingThrow, Ability: "strength", Raging: true}) {
		t.Fatal("a forged Rage flag without the feature")
	}
}

func TestRecklessAndPounceEntries(t *testing.T) {
	if RecklessReason(newFeatureBuild(t, "barbarian2").sheet(), false) != "" || RecklessReason(newFeatureBuild(t, "barbarian2").sheet(), true) == "" || RecklessReason(newFeatureBuild(t, "monk7").sheet(), false) == "" {
		t.Fatal("reckless reason")
	}
	if HasFeature(newFeatureBuild(t, "barbarian2").sheet(), FeatureInstinctivePounce) || !HasFeature(newFeatureBuild(t, "barbarian7").sheet(), FeatureInstinctivePounce) {
		t.Fatal("pounce is a level 7 feature")
	}
	for entry, want := range map[string]int{"": 0, "pounce-5": 5, "pounce-15": 15} {
		if got, ok := ParsePounceEntry(entry); !ok || got != want {
			t.Errorf("%q: %d", entry, got)
		}
	}
	for _, entry := range []string{"pounce-0", "pounce-7", "pounce-05", "pounce-", "jump"} {
		if _, ok := ParsePounceEntry(entry); ok {
			t.Errorf("%q accepted", entry)
		}
	}
}
