package srd521

import "testing"

func TestFamiliarTouchEntryPreservesNormalSpellChoice(t *testing.T) {
	entry := "protection-from-energy:familiar-touch-fire"
	spell, choice, ok := ParseCohortEntry(entry)
	if !ok || spell.ID != ProtectionFromEnergySpell || choice != "fire" || !FamiliarTouchEntry(entry) {
		t.Fatalf("entry %s %s %v", spell.ID, choice, ok)
	}
	for _, bad := range []string{"fire-bolt:familiar-touch-fire", "protection-from-energy:familiar-touch-", "protection-from-energy:familiar-touch-psychic"} {
		if _, _, valid := ParseCohortEntry(bad); valid {
			t.Fatal(bad)
		}
	}
}
