package srd521

import (
	"slices"
	"testing"
)

func TestChampionCriticalTypedBoundaries(t *testing.T) {
	b := creationBuild("fighter")
	b.CreationChoices.Subclass = "champion"
	s, err := projectCreation(b, creationVitals{15, 124, 165000})
	if err != nil || ChampionCriticalMinimum(s) != 18 {
		t.Fatalf("Champion projection: %v %+v", err, s)
	}
	w, _ := LookupWeapon("dagger")
	for _, tc := range []struct {
		faces    []int
		fact     IncomingAttack
		critical bool
	}{
		{[]int{17, 2, 3}, IncomingAttack{}, true},
		{[]int{18, 16}, IncomingAttack{Disadvantage: []string{"fixture"}}, false},
		{[]int{15, 18, 2, 3}, IncomingAttack{Advantage: []string{"fixture"}}, true},
		{[]int{16}, IncomingAttack{}, false},
	} {
		r, err := ResolveWeaponAttack(s, w, 99, tc.fact, &attackDice{values: tc.faces})
		if err != nil || (r.Outcome == "critical-hit") != tc.critical {
			t.Fatalf("%v: %+v %v", tc.faces, r, err)
		}
		if tc.critical && (!slices.Contains(r.SourceIDs, championCriticalSource(18)) || r.DamageModifier != 2 || len(r.DamageDice) != 2) {
			t.Fatalf("receipt: %+v", r)
		}
	}
	// A weapon threshold cannot carry into spell/NPC wrappers.
	plain, err := resolveAttackRoll("srd-5.2.1", "Spell", Value{}, 0, 8, "radiant", 99, IncomingAttack{}, &attackDice{values: []int{18}})
	if err != nil || plain.Outcome != "miss" {
		t.Fatalf("nonphysical: %+v %v", plain, err)
	}
	// An unselected Fighter or a wrong source cannot supply the threshold.
	open := creationBuild("fighter")
	unselected, err := projectCreation(open, creationVitals{3, 28, 900})
	if err != nil || ChampionCriticalMinimum(unselected) != 20 {
		t.Fatalf("unselected: %+v %v", unselected, err)
	}
	s.Scope = "paladin-15-creation-choices-isolated-fixture"
	if ChampionCriticalMinimum(s) != 20 {
		t.Fatal("foreign class inherited Champion")
	}
}
