package srd521

import (
	"slices"
	"strings"
	"testing"
)

func TestResizeMovesOneCategory(t *testing.T) {
	for _, tc := range []struct{ size, choice, want string }{
		{"medium", EnlargeChoice, "large"}, {"medium", ReduceChoice, "small"}, {"medium", "", "medium"},
		{"gargantuan", EnlargeChoice, "gargantuan"}, {"tiny", ReduceChoice, "tiny"}, {"", EnlargeChoice, ""}, {"medium", EnlargeObject, "medium"},
	} {
		if got := Resize(tc.size, tc.choice); got != tc.want {
			t.Errorf("%q with %q is %q, want %q", tc.size, tc.choice, got, tc.want)
		}
	}
	if SizeRank("tiny") != 0 || SizeRank("gargantuan") != 5 || SizeRank("") != -1 {
		t.Fatal("size order")
	}
}

// The hit of an enlarged creature deals a d4 more and that of a reduced one a d4 less,
// at least 1. Only Bludgeoning, Piercing and Slashing damage counts as a weapon's.
func TestApplyResize(t *testing.T) {
	for _, tc := range []struct {
		choice, outcome, kind string
		damage, want          int
		dice                  []int
	}{
		{EnlargeChoice, "hit", "slashing", 7, 10, []int{3}},
		{EnlargeChoice, "critical-hit", "Bludgeoning", 7, 13, []int{3, 3}},
		{ReduceChoice, "hit", "piercing", 7, 4, []int{3}},
		{ReduceChoice, "critical-hit", "piercing", 7, 4, []int{3}},
		{ReduceChoice, "hit", "slashing", 2, 1, []int{3}},
		{EnlargeChoice, "miss", "slashing", 0, 0, nil},
		{EnlargeChoice, "hit", "necrotic", 7, 7, nil},
		{"", "hit", "slashing", 7, 7, nil},
	} {
		r := &AttackReceipt{Outcome: tc.outcome, DamageType: tc.kind, Damage: tc.damage}
		if err := ApplyResize(r, tc.choice, cohortFace(3)); err != nil {
			t.Fatal(err)
		}
		if r.Damage != tc.want || (r.Resized == nil) != (tc.dice == nil) {
			t.Fatalf("%+v: %d damage, %+v", tc, r.Damage, r.Resized)
		}
		if r.Resized == nil {
			continue
		}
		if !slices.Equal(r.Resized.Dice, tc.dice) || r.Resized.Before != tc.damage || r.Resized.After != tc.want || !slices.Contains(r.SourceIDs, EnlargeSource) {
			t.Fatalf("%+v: %+v", tc, r.Resized)
		}
		word := map[string]string{EnlargeChoice: "Enlarge adds 3", ReduceChoice: "Reduce subtracts 3"}[tc.choice]
		if !strings.Contains(r.RollNote(), word) {
			t.Fatalf("told %q", r.RollNote())
		}
	}
	if err := ApplyResize(nil, EnlargeChoice, cohortFace(3)); err != nil {
		t.Fatal(err)
	}
}

func TestHasResized(t *testing.T) {
	stats := []byte(`{"srd521_resized_gear":{"cast":"c","items":{"sword":1,"dagger":0}}}`)
	for item, want := range map[string]bool{"sword": true, "dagger": false, "found": false} {
		if HasResized(stats, "c", item) != want {
			t.Errorf("%s: want %v", item, want)
		}
	}
	if !HasResized(stats, "another cast", "found") || !HasResized([]byte(`{}`), "c", "found") {
		t.Fatal("without a record of the cast, everything changed size")
	}
}

// Enlarge gives a target's Strength save Advantage and Reduce Disadvantage, which its
// choice between Strength and Dexterity counts.
func TestTargetSaveOfAResizedCreature(t *testing.T) {
	saves := map[string]int{"strength": 1, "dexterity": 4}
	for _, tc := range []struct {
		choice, ability, mode, outcome string
		dice                           []int
	}{
		{"", "dexterity", "ordinary", "failure", []int{2}},
		{EnlargeChoice, "strength", "advantage", "success", []int{2, 19}},
		{ReduceChoice, "dexterity", "ordinary", "failure", []int{2}},
	} {
		save, err := ResolveTargetSave(saves, Conditions{}.WithResize(tc.choice), "", 13, &seqDice{faces: []int{2, 19}})
		if err != nil || save.Ability != tc.ability || save.Mode != tc.mode || save.Outcome != tc.outcome || !slices.Equal(save.Dice, tc.dice) {
			t.Fatalf("%q: %+v, %v", tc.choice, save, err)
		}
	}
	save, err := ResolveTargetSaveOf("strength", 1, Conditions{}.WithResize(ReduceChoice), "", 13, &seqDice{faces: []int{19, 2}})
	if err != nil || save.Mode != "disadvantage" || save.Outcome != "failure" || !slices.Equal(save.DisadvantageFrom, []string{"Reduce"}) {
		t.Fatalf("%+v, %v", save, err)
	}
	// With a Staggering Blow's Disadvantage it is an ordinary roll.
	save, err = ResolveTargetSaveOf("strength", 1, Conditions{}.WithResize(EnlargeChoice).WithSaveRider(StaggeringBlowSave), "", 13, &seqDice{faces: []int{12, 1}})
	if err != nil || save.Mode != "ordinary" || len(save.Dice) != 1 || save.Outcome != "success" {
		t.Fatalf("%+v, %v", save, err)
	}
}

// An object that changes size is the storyteller's: a story spell's form and record, a
// Concentration with no creature, and nothing that Contingency could hold.
func TestEnlargeReduceOnAnObject(t *testing.T) {
	for _, choice := range []string{EnlargeObject, ReduceObject} {
		s, ok := AskedSpellByID(EnlargeReduceSpell, choice)
		if !ok || s.Asks == "" || s.Tells == "" || s.EffectFor(choice, 2) == "" {
			t.Fatalf("%s: %+v", choice, s)
		}
		if _, _, ok := ParseCohortEntry(EnlargeReduceSpell + ":" + choice); !ok {
			t.Fatal(choice)
		}
		if slices.ContainsFunc(contingentChoices(EnlargeReduceSpell), func(c SpellChoice) bool { return c.ID == choice }) {
			t.Fatal("Contingency holds it")
		}
		c := &Concentration{ID: "c", Spell: EnlargeReduceSpell, ExpiresAt: EnlargeSeconds, Choice: choice}
		if !validCohortConcentration(c) {
			t.Fatal("an object needs no recipient")
		}
		if c.RecipientIDs = []string{"a"}; validCohortConcentration(c) {
			t.Fatal("an object is no creature")
		}
	}
	if _, ok := AskedSpellByID(EnlargeReduceSpell, EnlargeChoice); ok {
		t.Fatal("a creature is Edda's")
	}
}
