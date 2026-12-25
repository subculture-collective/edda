package srd521

import (
	"slices"
	"testing"
)

func TestDivineWordAt(t *testing.T) {
	for _, c := range []struct {
		hp         int
		dies       bool
		conditions int
		seconds    int
	}{
		{0, true, 0, 0}, {20, true, 0, 0}, {21, false, 3, 3600}, {30, false, 3, 3600}, {31, false, 2, 600}, {40, false, 2, 600}, {41, false, 1, 60}, {50, false, 1, 60}, {51, false, 0, 0},
	} {
		if got := DivineWordAt(c.hp); got.Dies != c.dies || len(got.Conditions) != c.conditions || got.Seconds != c.seconds || (got.Span == "") != (c.seconds == 0) {
			t.Errorf("%d Hit Points: %+v", c.hp, got)
		}
	}
}

func TestPlanesOfOrigin(t *testing.T) {
	// Banishment lists Aberrations; Divine Word doesn't.
	for kind, want := range map[string][2]bool{"aberration": {true, false}, "celestial": {true, true}, "elemental": {true, true}, "fey": {true, true}, "fiend": {true, true}, "humanoid": {}, "undead": {}, "": {}} {
		if Extraplanar(kind) != want[0] || ForcedHome(kind) != want[1] {
			t.Errorf("%q: banished for good %v, forced home %v", kind, Extraplanar(kind), ForcedHome(kind))
		}
	}
}

func TestSaveSpellsScale(t *testing.T) {
	for _, c := range []struct{ slot, banished, heat int }{{2, 1, 2}, {4, 1, 4}, {5, 2, 5}, {9, 6, 9}} {
		if BanishmentTargets(c.slot) != c.banished || HeatMetalDice(c.slot) != c.heat {
			t.Errorf("slot %d: %d creatures, %dd8", c.slot, BanishmentTargets(c.slot), HeatMetalDice(c.slot))
		}
	}
}

func TestHeatedGear(t *testing.T) {
	gear := []string{"Chain Shirt", "Holy Symbol", "Daggers (3)", "Quarterstaff", "Shield"}
	if got := HeatedGear(gear, HeatWeapon); got != "Daggers" {
		t.Errorf("weapon %q", got)
	}
	if got := HeatedGear(gear, HeatArmor); got != "Chain Shirt" {
		t.Errorf("armor %q", got)
	}
	// A Quarterstaff and Leather Armor aren't metal, and the repeat names none.
	for _, choice := range []string{HeatWeapon, HeatArmor, CohortRepeat} {
		if got := HeatedGear([]string{"Quarterstaff", "Leather Armor", "Longbow"}, choice); got != "" {
			t.Errorf("%s: %q", choice, got)
		}
	}
}

// Every metal name is one the weapon table has.
func TestMetalGearIsInTheTables(t *testing.T) {
	for _, slug := range metalWeapons {
		if _, ok := LookupWeapon(slug); !ok && slug != "daggers" {
			t.Errorf("no weapon %q", slug)
		}
	}
}

func TestSaveSpellChoices(t *testing.T) {
	for _, spell := range saveSpells {
		if _, ok := CohortSpellByID(spell.ID); !ok {
			t.Errorf("%s isn't registered", spell.ID)
		}
		if saveChoiceRequired(spell.ID) && len(saveChoices(spell.ID)) == 0 {
			t.Errorf("%s needs a choice and has none", spell.ID)
		}
	}
	if got := saveChoices(CompulsionSpell); len(got) != 3 || slices.ContainsFunc(got, func(c SpellChoice) bool { return !c.Slotless || !Compels(c.ID) }) || Compels(ContagionSpell) {
		t.Errorf("Compulsion: %+v", got)
	}
	if got := saveChoices(ContagionSpell); len(got) != 6 || !slices.ContainsFunc(got, func(c SpellChoice) bool { return c.ID == "wisdom" }) {
		t.Errorf("Contagion: %+v", got)
	}
}

func TestAsideFeet(t *testing.T) {
	for _, c := range []struct{ from, moved, want int }{{5, 0, 5}, {5, 5, 5}, {5, 10, 10}, {5, 30, 30}, {30, 5, 30}, {30, 15, 35}, {30, 30, 40}, {0, 20, 20}} {
		if got := AsideFeet(c.from, c.moved); got != c.want {
			t.Errorf("%d feet away and %d to one side: %d feet, want %d", c.from, c.moved, got, c.want)
		}
	}
}

// Whoever keeps the red-hot metal has Disadvantage on ability checks, and not on saving
// throws.
func TestSearedChecks(t *testing.T) {
	seared := *rangerSheet(t)
	seared.Seared = true
	for kind, mode := range map[string]string{AbilityCheck: "disadvantage", SavingThrow: "ordinary"} {
		r, err := ResolveCheck(&seared, Check{Kind: kind, Ability: "wisdom"}, Difficulty{}, cohortFace(7))
		if err != nil {
			t.Fatal(err)
		}
		if receipt := r.PlayerReceipt(); receipt.Mode != mode || slices.Contains(receipt.DisadvantageFrom, SearedDisadvantage) != (kind == AbilityCheck) || slices.Contains(receipt.SourceIDs, SourceID(HeatMetalSpell)) != (kind == AbilityCheck) {
			t.Errorf("%s: %+v", kind, receipt)
		}
	}
}
