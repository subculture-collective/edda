package combat

import (
	"testing"

	"github.com/google/uuid"
)

// #880: Smite of Protection is Half Cover that never replaces better cover and
// ends at the start of the Paladin's next turn.
func TestSmiteProtectionIsHalfCoverUntilTheNextTurn(t *testing.T) {
	e, player, foe := shieldEncounter(true)
	if e.CoverOf(player.ID, "none") != "none" {
		t.Fatal("cover without a smite")
	}
	e.AddSmiteProtection(player.ID, "cast-1", 10)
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
	e.AddSmiteProtection(player.ID, "cast-1", 10)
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

// The aura covers the Paladin's living allies within its radius, by their
// ruled distance, and never a foe.
func TestSmiteProtectionCoversAlliesInTheAura(t *testing.T) {
	e, player, _ := shieldEncounter(true)
	allyAt := func(feet *int, hp int) uuid.UUID {
		id := uuid.New()
		e.Actors = append(e.Actors, EncounterActor{ID: id, Name: "Hound", HP: hp, Ally: true, Foe: &FoeFacts{Space: &Space{DistanceFeet: feet}}})
		return id
	}
	feet := func(n int) *int { return &n }
	near, edge := allyAt(feet(5), 10), allyAt(feet(30), 10)
	// Out of reach, of unknown distance, and fallen: never covered.
	allyAt(feet(31), 10)
	allyAt(nil, 10)
	allyAt(feet(5), 0)
	for _, id := range []uuid.UUID{near, edge} {
		if e.CoverOf(id, "none") != "none" {
			t.Fatal("cover without a smite")
		}
	}
	covered := func(radius int, want map[uuid.UUID]string) {
		t.Helper()
		e.AddSmiteProtection(player.ID, "cast-1", radius)
		for _, a := range e.Actors {
			expect := want[a.ID]
			if expect == "" {
				expect = "none"
			}
			if got := e.CoverOf(a.ID, "none"); got != expect {
				t.Errorf("radius %d, %s at %d feet: %q", radius, a.Name, e.DistanceTo(a.ID), got)
			}
		}
	}
	covered(10, map[uuid.UUID]string{player.ID: "half", near: "half"})
	covered(30, map[uuid.UUID]string{player.ID: "half", near: "half", edge: "half"})
	if got := e.CoverOf(near, "three-quarters"); got != "three-quarters" {
		t.Errorf("better cover: %q", got)
	}
	// The ally leaves the aura, and the aura stops with its Paladin.
	*e.Actors[2].Foe.Space.DistanceFeet = 35
	if got := e.CoverOf(near, "none"); got != "none" {
		t.Errorf("outside the aura: %q", got)
	}
	*e.Actors[2].Foe.Space.DistanceFeet = 5
	e.Actors[0].Incapacitated = true
	if got := e.CoverOf(near, "none"); got != "none" {
		t.Errorf("Incapacitated Paladin: %q", got)
	}
}
