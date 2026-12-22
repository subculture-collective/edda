package combat

import "testing"

// #880: Smite of Protection is Half Cover that never replaces better cover and
// ends at the start of the Paladin's next turn.
func TestSmiteProtectionIsHalfCoverUntilTheNextTurn(t *testing.T) {
	e, player, foe := shieldEncounter(true)
	if e.CoverOf(player.ID, "none") != "none" {
		t.Fatal("cover without a smite")
	}
	e.AddSmiteProtection(player.ID, "cast-1")
	for declared, want := range map[string]string{"": "half", "none": "half", "half": "half", "three-quarters": "three-quarters", "total": "total"} {
		if got := e.CoverOf(player.ID, declared); got != want {
			t.Errorf("declared %q: %q", declared, got)
		}
	}
	if e.CoverOf(foe.ID, "none") != "none" || e.ArmorBonus(player.ID) != 0 {
		t.Error("the foe is covered, or the cover also adds an Armor Class bonus")
	}
	e.Advance()
	e.ExpireTurnEffects()
	if e.CoverOf(player.ID, "none") != "half" {
		t.Fatal("ended on the foe's turn")
	}
	e.Advance()
	e.ExpireTurnEffects()
	if !e.Active().Player || e.CoverOf(player.ID, "none") != "none" {
		t.Fatal("still covered on the Paladin's next turn")
	}
}

// Aura of Protection is inactive while its Paladin is Incapacitated, so the
// cover stops with it and comes back when the Paladin recovers.
func TestSmiteProtectionNeedsAnActiveAura(t *testing.T) {
	e, player, _ := shieldEncounter(true)
	e.AddSmiteProtection(player.ID, "cast-1")
	e.Actors[0].Incapacitated = true
	if got := e.CoverOf(player.ID, "none"); got != "none" {
		t.Errorf("Incapacitated: %q", got)
	}
	if got := e.CoverOf(player.ID, "half"); got != "half" {
		t.Errorf("declared cover while Incapacitated: %q", got)
	}
	e.Actors[0].Incapacitated = false
	if got := e.CoverOf(player.ID, "none"); got != "half" {
		t.Errorf("recovered: %q", got)
	}
}
