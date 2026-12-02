package srd521

import (
	"slices"
	"testing"
)

// #916: Searing Smite is 1d6 Fire, 1d6 more for each slot level above 1.
func TestSearingSmiteDice(t *testing.T) {
	rolls, total, err := RollSearingSmite(2, &seqDice{faces: []int{2, 5}})
	if err != nil || !slices.Equal(rolls, []int{2, 5}) || total != 7 {
		t.Fatalf("level 2: %v %d %v", rolls, total, err)
	}
	if SearingSmiteDice(1) != 1 || SearingSmiteDice(4) != 4 {
		t.Fatal("dice")
	}
	for _, slot := range []int{0, 10} {
		if _, _, err := RollSearingSmite(slot, &seqDice{faces: []int{1}}); err == nil {
			t.Errorf("slot %d rolled", slot)
		}
	}
	spell, ok := CohortSpellByID(SearingSmiteSpell)
	if !ok || spell.Casting != CastingBonusAction || spell.Somatic || spell.Concentration != 0 || spell.Level != 1 {
		t.Fatalf("contract: %+v", spell)
	}
}

// #928: Shining Smite is level 2 with Concentration: 2d6, 1d6 more for each
// slot level above 2.
func TestShiningSmiteDice(t *testing.T) {
	rolls, total, err := RollShiningSmite(3, &seqDice{faces: []int{1, 2, 3}})
	if err != nil || len(rolls) != 3 || total != 6 {
		t.Fatalf("level 3: %v %d %v", rolls, total, err)
	}
	if _, _, err := RollShiningSmite(1, &seqDice{faces: []int{1}}); err == nil {
		t.Fatal("a level 1 slot")
	}
	spell, ok := CohortSpellByID(ShiningSmiteSpell)
	if !ok || spell.Level != 2 || spell.Casting != CastingBonusAction || spell.Concentration != 60 || spell.Somatic {
		t.Fatalf("contract: %+v", spell)
	}
}

// #907: five words, one target for each slot level, Verbal only, 60 feet.
func TestCommandContract(t *testing.T) {
	spell, ok := CohortSpellByID(CommandSpell)
	if !ok || spell.Casting != CastingAction || spell.Somatic || spell.MaterialText != "" || spell.RangeFeet != 60 || !spell.ChoiceRequired() {
		t.Fatalf("contract: %+v", spell)
	}
	var words []string
	for _, c := range spell.Choices() {
		words = append(words, c.ID)
	}
	if !slices.Equal(words, []string{CommandApproach, CommandDrop, CommandFlee, CommandGrovel, CommandHalt}) {
		t.Fatalf("words %v", words)
	}
	if _, _, ok := ParseCohortEntry("command:dance"); ok {
		t.Fatal("a sixth word")
	}
	if CommandTargets(1) != 1 || CommandTargets(3) != 3 || CommandLine(CommandGrovel) != "on its next turn it has the Prone condition and ends its turn" || CommandLine("dance") != "" {
		t.Fatal("targets or line")
	}
}

// #491: the Light extra attack needs a Light weapon; Nick its chosen mastery.
func TestLightAttackReason(t *testing.T) {
	dagger, _ := LookupWeapon("dagger")
	shortsword, _ := LookupWeapon("shortsword")
	longsword, _ := LookupWeapon("longsword")
	for _, tc := range []struct {
		w       Weapon
		mastery string
		o       WeaponOptions
		ok      bool
	}{
		{dagger, "", WeaponOptions{}, true},
		{dagger, "", WeaponOptions{Light: true}, true},
		{longsword, "", WeaponOptions{Light: true}, false},
		{dagger, MasteryNick, WeaponOptions{Nick: true}, true},
		{dagger, "", WeaponOptions{Nick: true}, false},
		{dagger, MasteryNick, WeaponOptions{Nick: true, NoMastery: true}, false},
		{shortsword, MasteryVex, WeaponOptions{Nick: true}, false},
	} {
		if got := LightAttackReason(tc.w, tc.mastery, tc.o) == ""; got != tc.ok {
			t.Errorf("%s %s %+v: %t", tc.w.ID, tc.mastery, tc.o, got)
		}
	}
	if _, o, ok := ParseWeaponEntry("id+light+no-mastery"); !ok || !o.Light || !o.NoMastery {
		t.Fatal("light entry")
	}
	if _, _, ok := ParseWeaponEntry("id+light+nick"); ok {
		t.Fatal("light and nick together")
	}
}

// #1927 and #1929: Phantasmal Killer is 4d10 Psychic, 1d10 more for each slot
// level above 4.
func TestPhantasmalKillerDice(t *testing.T) {
	if PhantasmalDice(4) != 4 || PhantasmalDice(6) != 6 {
		t.Fatal("dice")
	}
	if _, _, err := RollPhantasmal(3, &seqDice{faces: []int{1}}); err == nil {
		t.Fatal("a level 3 slot")
	}
	spell, ok := CohortSpellByID(PhantasmalKillerSpell)
	if !ok || spell.Level != 4 || spell.Concentration != 60 || spell.RangeFeet != 120 || !spell.Somatic || spell.MaterialText != "" {
		t.Fatalf("contract: %+v", spell)
	}
}
