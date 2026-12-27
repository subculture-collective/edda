package srd521

import "testing"

// Potent Cantrip works on a miss with a cantrip that attacks and on a success
// against one that calls for a save, never on a leveled spell.
func TestPotentCantripAppliesToDamagingCantrips(t *testing.T) {
	sheet, young := evoker(t, 3).sheet(), wizardAt(t, 3).sheet()
	for id, want := range map[string]struct{ miss, save bool }{
		FireBoltSpell:       {miss: true},
		RayOfFrostSpell:     {miss: true},
		"chill-touch":       {miss: true},
		AcidSplashSpell:     {save: true},
		SacredFlameSpell:    {save: true},
		ViciousMockerySpell: {save: true},
		"light":             {},
		FireballSpell:       {},
		BurningHandsSpell:   {},
		"ray-of-sickness":   {},
		"guiding-bolt":      {},
	} {
		spell := cohortSpell(t, id)
		if got := EvokerPotentAttackEligible(sheet, spell); got != want.miss {
			t.Errorf("%s on a miss: %v", id, got)
		}
		if got := EvokerPotentSaveEligible(sheet, spell); got != want.save {
			t.Errorf("%s on a successful save: %v", id, got)
		}
		if EvokerPotentAttackEligible(young, spell) || EvokerPotentSaveEligible(young, spell) {
			t.Errorf("%s without the feature", id)
		}
	}
}
