package srd521

import (
	"slices"
	"testing"
)

// Contingency holds spells that are cast with an action, on the caster alone, with
// a slot of level 5 or lower.
func TestContingencyHolds(t *testing.T) {
	for id := range contingentSpells {
		spell, ok := CohortSpellByID(id)
		if !ok || spell.Level < 1 || spell.Level > ContingencyMaxLevel || spell.Casting != CastingAction {
			t.Errorf("%s: %+v", id, spell)
			continue
		}
		story, _ := StorySpellByID(id)
		if story.Asks != "" {
			t.Errorf("%s asks a question about the scene", id)
		}
	}
	for _, id := range []string{ShieldSpell, FireballSpell, DisintegrateSpell, ContingencySpell, "nothing"} {
		if ContingencyHolds(id) || (HeldSpell{ID: id, Slot: 5}).Valid() {
			t.Errorf("it holds %s", id)
		}
	}
}

// The player's answer names the spell, its option and its slot.
func TestHeldSpellKeys(t *testing.T) {
	for key, want := range map[string]struct {
		name  string
		valid bool
	}{
		"fly::3":                              {"Fly", true},
		"fly::5":                              {"Fly", true},
		"fly::6":                              {"", false},
		"fly::2":                              {"", false},
		"fly:fire:3":                          {"", false},
		"fly:3":                               {"", false},
		"fly::x":                              {"", false},
		"fireball::3":                         {"", false},
		ProtectionFromEnergySpell + ":fire:3": {"Protection from Energy (Fire)", true},
		ProtectionFromEnergySpell + "::3":     {"", false},
		AlterSelfSpell + ":appearance:2":      {"", false},
	} {
		h, ok := HeldSpellNamed(key)
		if ok = ok && h.Valid(); ok != want.valid {
			t.Errorf("%s: valid %v", key, ok)
			continue
		}
		if ok && (h.Name() != want.name || h.Key() != key) {
			t.Errorf("%s: %q, %q", key, h.Name(), h.Key())
		}
	}
	if c := (HeldSpell{ID: ProtectionFromEnergySpell, Choice: "fire", Slot: 4}).Casting(ContingencySpell); !c.Self || !c.Contingent || c.Level != 4 || !slices.Equal(c.Choices, []string{"fire"}) {
		t.Errorf("casting %+v", c)
	}
	if entry := (HeldSpell{ID: FlySpell, Slot: 3}).Entry(); entry != FlySpell {
		t.Errorf("entry %q", entry)
	}
}

// Only prepared spells with a slot left are offered, and only those that gain from it
// at higher levels.
func TestHoldable(t *testing.T) {
	sheet := &CharacterSheet{
		Spellcasting: &Spellcasting{Spells: []Spell{{ID: FlySpell, Prepared: true}, {ID: FalseLifeSpell, Prepared: true}, {ID: HasteSpell}, {ID: FireballSpell, Prepared: true}, {ID: EnlargeReduceSpell, Prepared: true}}},
		Resources:    []Resource{{ID: "spell-slot-1", Current: 1}, {ID: "spell-slot-2"}, {ID: "spell-slot-3", Current: 2}, {ID: "spell-slot-4"}, {ID: "spell-slot-5", Current: 1}, {ID: "spell-slot-6", Current: 1}},
	}
	got := []string{}
	for _, h := range Holdable(sheet) {
		got = append(got, h.Key())
	}
	want := []string{"fly::3", "false-life::1", "false-life::3", "false-life::5", "enlarge-reduce:enlarge:3", "enlarge-reduce:reduce:3"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if len(Holdable(nil)) != 0 || len(Holdable(&CharacterSheet{})) != 0 {
		t.Error("someone who casts nothing holds a spell")
	}
}
