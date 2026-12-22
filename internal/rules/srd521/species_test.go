package srd521

import (
	"encoding/json"
	"slices"
	"testing"
)

// lineagesOf are a species' lineages, or one empty name for a species without.
func lineagesOf(species *SpeciesCreation) []string {
	for _, p := range species.Picks {
		if p.Field == "lineage" {
			ids := []string{}
			for _, o := range p.Options {
				ids = append(ids, o.ID)
			}
			return ids
		}
	}
	return []string{""}
}

// speciesCharacter is a confirmed character of one species, lineage and class.
func speciesCharacter(t *testing.T, species, lineage, class string) (*SupportedBuild, []byte) {
	t.Helper()
	options, _ := CreationOptions().Class(class)
	build, err := SupportedBuildForChoices(class, options.Background, firstSpeciesChoices(species, lineage, options, options.Background))
	if err != nil {
		t.Fatal(err)
	}
	return build, confirmed(t, build)
}

func TestCreationMakesEverySpeciesOfEveryClass(t *testing.T) {
	catalogue := CreationOptions()
	if len(catalogue.Species) != 9 {
		t.Fatalf("%d species", len(catalogue.Species))
	}
	for _, species := range catalogue.Species {
		for _, lineage := range lineagesOf(&species) {
			for _, class := range catalogue.Classes {
				t.Run(species.ID+"/"+lineage+"/"+class.ID, func(t *testing.T) {
					build, stats := speciesCharacter(t, species.ID, lineage, class.ID)
					hp := build.StartingHP()
					sheet, err := Project(stats, 1, hp, hp, 0)
					if err != nil {
						t.Fatal(err)
					}
					record := SpeciesRecord{ID: species.ID, Lineage: lineage}
					if sheet.Species != record.Label() || sheet.MaxHP.Value != hp {
						t.Fatalf("sheet %q with %d HP, want %q with %d", sheet.Species, sheet.MaxHP.Value, record.Label(), hp)
					}
					if sheet.Speed == nil || sheet.Speed.Value < record.speed() {
						t.Fatalf("speed %+v", sheet.Speed)
					}
					// Every spell of the species is on the sheet and castable now.
					for _, s := range record.spells(1) {
						if sheet.Spellcasting == nil {
							t.Fatal("no spells")
						}
						i := slices.IndexFunc(sheet.Spellcasting.Spells, func(spell Spell) bool { return spell.ID == s.id })
						if i < 0 || !sheet.Spellcasting.Spells[i].Playable {
							t.Errorf("%s is not castable", s.id)
						}
					}
				})
			}
		}
	}
}

// The level 3 and level 5 spells arrive with the level, and each has its own
// free cast that a Long Rest restores.
func TestSpeciesSpellsArriveWithTheLevel(t *testing.T) {
	for _, class := range []string{"fighter", "rogue", "monk", "barbarian", "wizard", "cleric", "warlock"} {
		for _, species := range CreationOptions().Species {
			for _, lineage := range lineagesOf(&species) {
				record := SpeciesRecord{ID: species.ID, Lineage: lineage}
				build, stats := speciesCharacter(t, species.ID, lineage, class)
				sheet, err := Project(stats, 1, build.StartingHP(), build.StartingHP(), 0)
				if err != nil {
					t.Fatal(err)
				}
				var env struct {
					Build Build `json:"srd521"`
				}
				if err := json.Unmarshal(stats, &env); err != nil {
					t.Fatal(err)
				}
				for _, s := range record.spells(5) {
					if s.uses == nil {
						continue
					}
					spell, ok := CohortSpellByID(s.id)
					if !ok {
						t.Fatalf("%s is no cohort spell", s.id)
					}
					if spell.ChoiceRequired() {
						t.Errorf("%s needs a choice, so its free cast has no room", s.id)
					}
					if s.level > 1 && initiateAccessReason(&env.Build, s.level-1, spell, CohortSpecies, spell.Level) == "" {
						t.Errorf("%s is free before level %d", s.id, s.level)
					}
					if reason := initiateAccessReason(&env.Build, s.level, spell, CohortSpecies, spell.Level); reason != "" {
						t.Errorf("%s: %s", s.id, reason)
					}
					if !CohortEntitledAt(&env.Build, s.level, s.id) {
						t.Errorf("%s %s: %s is refused when cast", class, lineage, s.id)
					}
					for range s.uses(s.level) {
						if err := spendInitiate(&env.Build, s.level, s.id, CohortSpecies); err != nil {
							t.Fatal(err)
						}
					}
					if initiateAccessReason(&env.Build, s.level, spell, CohortSpecies, spell.Level) == "" {
						t.Errorf("%s is free after its last use", s.id)
					}
				}
				speciesRecovery(&env.Build, sheet, false, true)
				spent := len(env.Build.Species.Used)
				if len(record.lineage().spells) > 0 && lineage != "rock-gnome" && spent == 0 {
					t.Errorf("%s: a Short Rest restored the free casts", lineage)
				}
				speciesRecovery(&env.Build, sheet, true, true)
				if len(env.Build.Species.Used) != 0 {
					t.Errorf("%s: a Long Rest left %v", lineage, env.Build.Species.Used)
				}
			}
		}
	}
}

func TestSpeciesTraitsOnTheSheet(t *testing.T) {
	at := func(species, lineage, class string) (*CharacterSheet, []byte) {
		build, stats := speciesCharacter(t, species, lineage, class)
		hp := build.StartingHP()
		sheet, err := Project(stats, 1, hp, hp, 0)
		if err != nil {
			t.Fatal(err)
		}
		return sheet, stats
	}
	dwarf, stats := at("dwarf", "", "fighter")
	human, _ := at("human", "", "fighter")
	if dwarf.MaxHP.Value != human.MaxHP.Value+1 {
		t.Errorf("Dwarven Toughness: %d against %d", dwarf.MaxHP.Value, human.MaxHP.Value)
	}
	if !slices.ContainsFunc(dwarf.Resistances, func(r ResistanceSource) bool { return r.DamageType == "poison" }) {
		t.Errorf("no Poison Resistance: %+v", dwarf.Resistances)
	}
	if feet, known := SpeciesDarkvision(stats); !known || feet != 120 {
		t.Errorf("Darkvision %d, %v", feet, known)
	}
	elf, _ := at("elf", "wood-elf", "fighter")
	if elf.Speed.Value != 35 || elf.Skills["insight"].Value <= human.Abilities["wisdom"].Modifier.Value {
		t.Errorf("Wood Elf: speed %d, insight %d", elf.Speed.Value, elf.Skills["insight"].Value)
	}
	if goliath, _ := at("goliath", "stone", "monk"); goliath.Speed.Value != 35 {
		t.Errorf("Goliath speed %d", goliath.Speed.Value)
	}
}

func TestSpeciesRecordRefusesUnlawfulValues(t *testing.T) {
	for name, r := range map[string]SpeciesRecord{
		"unknown species":      {ID: "kobold"},
		"no lineage":           {ID: "elf", Ability: "wisdom"},
		"another's lineage":    {ID: "elf", Lineage: "infernal", Ability: "wisdom"},
		"lineage without need": {ID: "orc", Lineage: "drow"},
		"no spell ability":     {ID: "elf", Lineage: "drow"},
		"ability without need": {ID: "dwarf", Ability: "wisdom"},
		"swapped cantrip":      {ID: "elf", Lineage: "drow", Ability: "wisdom", Cantrip: FireBoltSpell},
		"too many uses":        {ID: "orc", Used: map[string]int{TraitRelentlessEndurance: 2}},
		"another's trait":      {ID: "orc", Used: map[string]int{TraitStonecunning: 1}},
	} {
		if r.validate(1) == nil {
			t.Errorf("%s: accepted %+v", name, r)
		}
	}
}
