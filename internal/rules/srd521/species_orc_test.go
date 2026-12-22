package srd521

import (
	"strings"
	"testing"
)

func TestOrcTraitUses(t *testing.T) {
	b, sheet := speciesAt(t, "orc", "", "fighter", 1)
	if AdrenalineRushReason(b, sheet, 0) != "" || SpeciesUsesLeft(sheet, TraitAdrenalineRush) != 2 || SpeciesUsesLeft(sheet, TraitRelentlessEndurance) != 1 {
		t.Fatalf("level 1 Orc: %+v", sheet.Resources)
	}
	for range 2 {
		if err := SpendSpecies(b, 1, TraitAdrenalineRush); err != nil {
			t.Fatal(err)
		}
	}
	if SpendSpecies(b, 1, TraitAdrenalineRush) == nil {
		t.Fatal("rushed three times")
	}
	if !SpendRelentlessEndurance(b, sheet, 1, 0) {
		t.Fatal("Relentless Endurance did not answer")
	}
	spent := speciesSheet(t, b, 1)
	if AdrenalineRushReason(b, spent, 0) == "" || SpendRelentlessEndurance(b, spent, 1, 0) {
		t.Fatal("used a trait with no use left")
	}
	speciesRecovery(b, sheet, false, true)
	if b.Species.Used[TraitAdrenalineRush] != 0 || b.Species.Used[TraitRelentlessEndurance] != 1 {
		t.Fatalf("after a Short Rest: %v", b.Species.Used)
	}
	speciesRecovery(b, sheet, true, true)
	if len(b.Species.Used) != 0 {
		t.Fatalf("after a Long Rest: %v", b.Species.Used)
	}
	if b, sheet := speciesAt(t, "human", "", "fighter", 1); AdrenalineRushReason(b, sheet, 0) == "" || SpendRelentlessEndurance(b, sheet, 1, 0) {
		t.Fatal("a Human used an Orc's trait")
	}
}

// Damage 17 at 6 HP with a maximum of 12 leaves 11, a drop; 18 leaves 12,
// which kills outright and is no drop to endure.
func TestEnduranceDrop(t *testing.T) {
	hp, zero, err := ResolvePlayerDamage(6, 12, 17, false, DeathSaves{})
	if err != nil || hp != 0 || zero.Event != ZeroHPDropped {
		t.Fatalf("%d %+v %v", hp, zero, err)
	}
	r := EnduranceDrop(zero)
	if r.HPAfter != 1 || r.Event != ZeroHPEndurance || r.After != zero.Before || !strings.Contains(r.Reason, "Relentless Endurance") || zero.Event != ZeroHPDropped {
		t.Fatalf("%+v", r)
	}
	if _, zero, err := ResolvePlayerDamage(6, 12, 18, false, DeathSaves{}); err != nil || zero.Event != ZeroHPMassiveDamage {
		t.Fatalf("%+v %v", zero, err)
	}
}
