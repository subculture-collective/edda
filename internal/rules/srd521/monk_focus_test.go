package srd521

import (
	"encoding/json"
	"testing"
)

// focusMonk projects the isolated Monk with Dexterity 16, Strength 10 and
// the given Wisdom score and fixture.
func focusMonk(t *testing.T, level, wisdom int, f MonkFixture) (*Build, *CharacterSheet, error) {
	t.Helper()
	f.Profile, f.Entitled = MonkFixtureProfile, true
	b := &Build{Class: "monk", Armor: "none", HitDice: level, Skills: []string{"stealth"},
		Abilities: map[string]int{"strength": 10, "dexterity": 16, "constitution": 14, "intelligence": 10, "wisdom": wisdom, "charisma": 8},
		Monk:      &f}
	data, err := json.Marshal(map[string]any{"srd521": b})
	if err != nil {
		t.Fatal(err)
	}
	hp := 10 + (level-1)*7
	sheet, err := Project(data, level, hp-4, hp, experienceByLevel[level-1])
	return b, sheet, err
}

func mustMonk(t *testing.T, level, wisdom int, f MonkFixture) (*Build, *CharacterSheet) {
	t.Helper()
	b, sheet, err := focusMonk(t, level, wisdom, f)
	if err != nil {
		t.Fatal(err)
	}
	return b, sheet
}

func TestMonkFocusCapacityAndSaveDC(t *testing.T) {
	// Level 1 has no Focus at all: no zero-capacity resource and no DC.
	_, one := mustMonk(t, 1, 16, MonkFixture{})
	if _, maximum := resourceUses(one, FeatureMonksFocus); maximum != 0 || one.FocusSaveDC != nil || HasFeature(one, FeatureMonksFocus) {
		t.Fatalf("level 1: %+v %+v", one.Resources, one.FocusSaveDC)
	}
	// Level 5, Wisdom 16 (+3), Proficiency Bonus 3: DC 14 and 5 points.
	_, five := mustMonk(t, 5, 16, MonkFixture{FocusSpent: 2})
	if current, maximum := resourceUses(five, FeatureMonksFocus); current != 3 || maximum != 5 || five.FocusSaveDC == nil || five.FocusSaveDC.Value != 14 || !HasFeature(five, FeatureMonksFocus) {
		t.Fatalf("level 5: %d/%d %+v", current, maximum, five.FocusSaveDC)
	}
	// The capacity follows the Monk level only.
	for level, want := range map[int]int{0: 0, 1: 0, 2: 2, 11: 11, 20: 20, 21: 0} {
		if got := FocusPoints(level); got != want {
			t.Errorf("focus at %d: %d, want %d", level, got, want)
		}
	}
	// Spending more than the capacity is a forged build.
	for name, f := range map[string]MonkFixture{"above capacity": {FocusSpent: 6}, "negative": {FocusSpent: -1}} {
		if _, _, err := focusMonk(t, 5, 16, f); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, _, err := focusMonk(t, 1, 16, MonkFixture{FocusSpent: 1}); err == nil {
		t.Error("level 1 spent Focus")
	}
}

func TestMonkRestsRestoreFocusAndWholeness(t *testing.T) {
	b, sheet := mustMonk(t, 6, 16, MonkFixture{Subclass: OpenHand, FocusSpent: 4, WholenessSpent: 2})
	b.HitDice = 6
	// A Short Rest restores every Focus Point and no Wholeness of Body use.
	r, err := Lifecycle(b, sheet, ShortRest, "", "rest-1", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Focus == nil || *r.Focus != (UsesChange{Before: 2, After: 6}) || r.Wholeness != nil || b.Monk.FocusSpent != 0 || b.Monk.WholenessSpent != 2 || r.Recharge.Event != RestCompleted {
		t.Fatalf("short rest: %+v %+v", r, b.Monk)
	}
	// A stopped Long Rest is a Short Rest's benefits.
	b.Monk.FocusSpent = 1
	if r, err = Lifecycle(b, mustProject(t, b, 6), LongRest, "stopped-after-2", "rest-2", 0, nil); err != nil || r.Wholeness != nil || b.Monk.WholenessSpent != 2 || b.Monk.FocusSpent != 0 || b.Monk.LastLongRest != nil {
		t.Fatalf("stopped: %+v %v", r, err)
	}
	// A completed Long Rest restores both and starts the 16-hour wait.
	b.Monk.FocusSpent = 3
	if r, err = Lifecycle(b, mustProject(t, b, 6), LongRest, "", "rest-3", 100, nil); err != nil || *r.Wholeness != (UsesChange{Before: 1, After: 3}) || *r.Focus != (UsesChange{Before: 3, After: 6}) || b.Monk.WholenessSpent != 0 || b.Monk.LastLongRest == nil || *b.Monk.LastLongRest != 100+8*3600 {
		t.Fatalf("long rest: %+v %v", r, err)
	}
	if _, err := Lifecycle(b, mustProject(t, b, 6), LongRest, "", "rest-4", 100+8*3600+1, nil); err == nil {
		t.Fatal("rested again within 16 hours")
	}
	// Nothing else recovers them: an event the Monk does not read changes nothing.
	b.Monk.FocusSpent = 2
	if focus, wholeness := RecoverMonk(b, mustProject(t, b, 6), &RechargeEvent{Event: "turn-started"}); focus != nil || wholeness != nil || b.Monk.FocusSpent != 2 {
		t.Fatal("an unknown event recovered Focus")
	}
}

func mustProject(t *testing.T, b *Build, level int) *CharacterSheet {
	t.Helper()
	data, err := json.Marshal(map[string]any{"srd521": b})
	if err != nil {
		t.Fatal(err)
	}
	hp := 10 + (level-1)*7
	sheet, err := Project(data, level, hp-4, hp, experienceByLevel[level-1])
	if err != nil {
		t.Fatal(err)
	}
	return sheet
}

func TestWholenessOfBody(t *testing.T) {
	// Level 6 Open Hand, Wisdom 16 (+3): a d8 roll of 2 heals 5, of 3 uses.
	b, sheet := mustMonk(t, 6, 16, MonkFixture{Subclass: OpenHand})
	r, err := ResolveWholeness(b, sheet, &zeroFaces{2})
	if err != nil || r.Sides != 8 || r.Die != 2 || r.Healing != 5 || r.HPAfter != r.HPBefore+4 || r.UsesBefore != 3 || r.UsesAfter != 2 || b.Monk.WholenessSpent != 1 {
		t.Fatalf("heal (capped at maximum HP): %+v %v", r, err)
	}
	// Wisdom 10: one use, so a second is refused.
	b, sheet = mustMonk(t, 6, 10, MonkFixture{Subclass: OpenHand})
	if _, err := ResolveWholeness(b, sheet, &zeroFaces{1}); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveWholeness(b, mustProject(t, b, 6), &zeroFaces{1}); err == nil {
		t.Fatal("second use with Wisdom 10")
	}
	// Wisdom 8 still heals at least 1 and has one use.
	b, sheet = mustMonk(t, 6, 8, MonkFixture{Subclass: OpenHand})
	if r, err := ResolveWholeness(b, sheet, &zeroFaces{1}); err != nil || r.Healing != 1 || r.UsesBefore != 1 {
		t.Fatalf("minimum: %+v %v", r, err)
	}
	// It needs the subclass and Monk level 6.
	for name, tc := range map[string]struct {
		level int
		f     MonkFixture
	}{"no subclass": {6, MonkFixture{}}, "level 5": {5, MonkFixture{Subclass: OpenHand}}} {
		b, sheet := mustMonk(t, tc.level, 16, tc.f)
		if WholenessReason(sheet) == "" || HasFeature(sheet, FeatureWholenessOfBody) {
			t.Errorf("%s offered Wholeness of Body", name)
		}
		if _, err := ResolveWholeness(b, sheet, &zeroFaces{1}); err == nil {
			t.Errorf("%s used Wholeness of Body", name)
		}
	}
	// A subclass before level 3, an unknown subclass or overspent uses are forged.
	for name, tc := range map[string]struct {
		level int
		f     MonkFixture
	}{"level 2 subclass": {2, MonkFixture{Subclass: OpenHand}}, "unknown subclass": {6, MonkFixture{Subclass: "way-of-shadow"}}, "overspent": {6, MonkFixture{Subclass: OpenHand, WholenessSpent: 4}}} {
		if _, _, err := focusMonk(t, tc.level, 16, tc.f); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestMartialArtsDexterityAndBonusEntries(t *testing.T) {
	// Dexterity 16 and Strength 10 at Proficiency Bonus 2: DC 13.
	_, monk := mustMonk(t, 3, 14, MonkFixture{})
	if UnarmedDC(monk, "dexterity") != 13 || UnarmedDC(monk, "strength") != 10 {
		t.Fatalf("DCs %d %d", UnarmedDC(monk, "dexterity"), UnarmedDC(monk, "strength"))
	}
	r, err := ResolveUnarmedStrike(monk, 12, IncomingAttack{}, "damage+dex", &zeroFaces{10})
	if err != nil || r.Modifier.Value != 5 || r.Damage != 4 || r.Outcome != "hit" {
		t.Fatalf("Dexterity strike: %+v %v", r, err)
	}
	r, err = ResolveUnarmedStrike(monk, 12, IncomingAttack{}, "martial-arts+dex+bonus", &zeroFaces{10, 4})
	if err != nil || r.Damage != 7 || r.DamageModifier != 3 {
		t.Fatalf("Martial Arts Dexterity: %+v %v", r, err)
	}
	// Choosing Strength is still allowed: no substitution is compulsory.
	if r, err := ResolveUnarmedStrike(monk, 12, IncomingAttack{}, "martial-arts+bonus", &zeroFaces{10, 4}); err != nil || r.Damage != 4 {
		t.Fatalf("Martial Arts Strength: %+v %v", r, err)
	}
	for entry, ok := range map[string]bool{
		"damage+dex": true, "grapple+dex+bonus": true, "shove-prone+bonus": true, "martial-arts-force+dex+bonus": true,
		"damage-reckless+brutal-forceful-blow": true, "damage+brutal-hamstring-blow": true,
		"damage+bonus+dex": false, "damage+dex+dex": false, "damage-reckless+dex": false, "grapple+brutal-forceful-blow": false,
		"damage+dex+brutal-forceful-blow": false, "damage+brutal-sundering-blow": false, "damage+": false, "+dex": false, "damage+strength": false,
	} {
		if _, got := ParseUnarmedEntry(entry); got != ok {
			t.Errorf("%s parsed %t, want %t", entry, got, ok)
		}
	}
	// A Shield withholds Martial Arts, so neither Dexterity nor the Bonus
	// Action strike resolves; a non-Monk has neither.
	for _, sheet := range []*CharacterSheet{strongMonk(t, 3, 900, "none", true), newFeatureBuild(t, "barbarian7").sheet()} {
		for _, entry := range []string{"damage+dex", "damage+bonus"} {
			if _, err := ResolveUnarmedStrike(sheet, 12, IncomingAttack{}, entry, &zeroFaces{10}); err == nil {
				t.Errorf("%s resolved %s", sheet.Scope, entry)
			}
		}
	}
}
