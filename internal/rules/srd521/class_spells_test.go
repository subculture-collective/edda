package srd521

import "testing"

// casterClasses are the classes that prepare spells from a printed list.
var casterClasses = []string{"bard", "cleric", "druid", "paladin", "ranger", "sorcerer", "warlock", "wizard"}

// classPrintedSpells lists the class's printed spells that Edda can cast, with
// the first class level that can hold each.
func classPrintedSpells(class string) map[string]int {
	out := map[string]int{}
	add := func(id string, level int) {
		if _, ok := CohortSpellByID(id); !ok {
			return
		}
		for at := 1; at <= 20; at++ {
			slots := FullCasterSlots(at)
			switch class {
			case "paladin", "ranger":
				slots = RangerSlots(at)
			case "warlock":
				slots = [9]int{}
				if PactSlotLevel(at) >= level || level > 5 && at >= 2*level-1 {
					out[id] = at
					return
				}
			}
			if level == 0 || slots[level-1] > 0 {
				out[id] = at
				return
			}
		}
	}
	for _, s := range ClassSpellList(class) {
		add(s.ID, s.Level)
	}
	return out
}

// A class that holds a spell from its own printed list can cast it, from the
// first level that can hold the spell to level 20.
func TestEveryClassCastsItsPrintedSpells(t *testing.T) {
	for _, class := range casterClasses {
		spells := classPrintedSpells(class)
		if len(spells) == 0 {
			t.Fatalf("%s has no castable spells", class)
		}
		ids := sortedKeys(spells)
		for _, id := range ids {
			spell, _ := CohortSpellByID(id)
			for level := spells[id]; level <= 20; level++ {
				b := &Build{Class: class, Features: &FeatureFixture{}, Casting: &CastingBuild{SpellCohort: &SpellCohortFixture{Spells: []string{id}}}}
				if class == "wizard" {
					b.Features.Spellbook = &WizardSpellbook{Book: []string{id}, Prepared: []string{id}}
				}
				if class == "warlock" && spell.Level > 5 {
					b.Casting.SpellCohort.Spells, b.Features.MysticArcanum = nil, []string{id}
				}
				if !CohortEntitledFor(b, level, spell, "") {
					t.Errorf("level %d %s cannot cast %s", level, class, id)
					break
				}
			}
		}
	}
}
