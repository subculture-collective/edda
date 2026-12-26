package srd521

import (
	"slices"
	"testing"
)

func TestElementalSpirit(t *testing.T) {
	spell, _ := CohortSpellByID(ConjureElementalSpell)
	damage := []string{}
	for _, c := range spell.Choices() {
		if d := ElementalDamage(c.ID); d != "" {
			damage = append(damage, d)
		} else if !ConjuredChoice(c.ID) {
			t.Errorf("%s is no spirit and no later use", c.ID)
		}
	}
	if !slices.Equal(damage, []string{"lightning", "thunder", "fire", "cold"}) || ElementalDamage("") != "" || !spell.ChoiceRequired() || !WaitingArea(spell.ID) {
		t.Fatalf("spirits deal %v", damage)
	}
	for _, tc := range []struct{ slot, seize, hold int }{{5, 8, 4}, {6, 9, 5}, {9, 12, 8}} {
		if got := ElementalDice(tc.slot, false); got != tc.seize {
			t.Errorf("slot %d seizes for %dd8", tc.slot, got)
		}
		if got := ElementalDice(tc.slot, true); got != tc.hold {
			t.Errorf("slot %d holds for %dd8", tc.slot, got)
		}
	}
	// A saved spirit keeps its element.
	c := &Concentration{Spell: spell.ID, ExpiresAt: 600, Choice: "elemental-water"}
	if !validCohortConcentration(c) {
		t.Error("a water spirit is refused")
	}
	if c.Choice = ""; validCohortConcentration(c) {
		t.Error("a spirit of no element is kept")
	}
}

func TestSpectralPack(t *testing.T) {
	spell, _ := CohortSpellByID(ConjureAnimalsSpell)
	area, _ := spell.Area()
	// It hurts nobody as it appears, so the cast rolls nothing.
	if !WaitingArea(spell.ID) || CastDealsDamage(spell.ID) || spell.ChoiceRequired() || area.SizeAt(3, 5) != PackReach || spell.Concentration != 600 {
		t.Fatalf("%+v", spell)
	}
	if got := ZoneDamage(spell, 5); got != (DamageDice{"slashing", 5, 10}) {
		t.Errorf("a level 5 slot deals %v", got)
	}
	for _, choice := range []string{PackMove, ConjuredSpare, ConjuredForce} {
		if !FollowUp(choice) || !slices.ContainsFunc(spell.Choices(), func(c SpellChoice) bool { return c.ID == choice && c.Slotless }) {
			t.Errorf("%s is no later use", choice)
		}
	}
	if move, ok := AreaMoveOf(spell.ID); !ok || move.Later || move.Casting != "" || !move.Catches || !MovesArea(PackMove) || !StaysPut(spell.ID) {
		t.Errorf("%+v", move)
	}
	rule, _ := ZoneRuleFor(spell.ID)
	if !rule.Forces(ZoneEnters) || !rule.Forces(ZoneTurnEnd) || rule.Forces(ZoneTurnStart) || !rule.Damage {
		t.Errorf("%+v", rule)
	}
}

func TestDelayedBlastBead(t *testing.T) {
	for _, tc := range []struct{ slot, turns, want int }{{7, 0, 12}, {7, 10, 22}, {8, 1, 14}, {9, 3, 17}} {
		if got := BeadDice(tc.slot, tc.turns); got != tc.want {
			t.Errorf("slot %d after %d turns: %dd6", tc.slot, tc.turns, got)
		}
	}
	c := &Concentration{ID: "one", Spell: DelayedBlastSpell, StartedAt: 100, ExpiresAt: 160}
	for now, want := range map[int]int{90: 0, 100: 0, 105: 0, 106: 1, 130: 5, 160: 10, 1000: 10} {
		if got := BeadGrowth(c, now); got != want {
			t.Errorf("at %d the bead grew %d times", now, got)
		}
	}
	if BeadGrowth(nil, 130) != 0 || BeadGrowth(&Concentration{Spell: FireballSpell, StartedAt: 100, ExpiresAt: 160}, 130) != 0 {
		t.Error("something else grew")
	}
	if got := c.ExpiryNote(); got != "Delayed Blast Fireball expired, and its bead exploded where it hung." {
		t.Error(got)
	}
	for _, choice := range []string{BeadExplode, BeadTouch} {
		if !BeadChoice(choice) || !FollowUp(choice) {
			t.Errorf("%s is no later use", choice)
		}
	}
	if CastDealsDamage(DelayedBlastSpell) {
		t.Error("the cast rolls damage")
	}

	cast := &AreaCast{CastID: "one", SlotLevel: 7}
	if spared, by := cast.Spares(); len(spared) != 0 || by != "Sculpt Spells" && by != "" || BeadType(cast) != "fire" || BeadType(nil) != "fire" {
		t.Errorf("a plain bead spares %v by %q", spared, by)
	}
	cast.Sculpted = []string{"a"}
	if spared, by := cast.Spares(); !slices.Equal(spared, []string{"a"}) || by != "Sculpt Spells" {
		t.Errorf("%v by %q", spared, by)
	}
	cast.Careful, cast.Type = []string{"b"}, "cold"
	if spared, by := cast.Spares(); !slices.Equal(spared, []string{"b"}) || by != "Careful Spell" || BeadType(cast) != "cold" {
		t.Errorf("%v by %q", spared, by)
	}

	b := &Build{Casting: &CastingBuild{Concentration: c, SpellCohort: &SpellCohortFixture{Area: cast}}}
	b.EndBead()
	if b.Casting.Concentration != nil || b.Casting.SpellCohort.Area != nil {
		t.Error("the bead outlived its explosion")
	}
	b.Casting.Concentration = &Concentration{Spell: WebSpell}
	b.EndBead()
	if b.Casting.Concentration == nil {
		t.Error("EndBead ended another spell")
	}
	(&Build{}).EndBead()
}
