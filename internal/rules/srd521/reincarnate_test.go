package srd521

import (
	"encoding/json"
	"slices"
	"testing"
)

// admitted is speciesCharacter with the record of its creation that a confirmed
// character keeps.
func admitted(t *testing.T, species, lineage, class string) (build *SupportedBuild, stats []byte) {
	t.Helper()
	build, stats = speciesCharacter(t, species, lineage, class)
	options, _ := CreationOptions().Class(class)
	c := firstSpeciesChoices(species, lineage, options, options.Background)
	origin := ClassOrigin{Class: class, Species: species, Background: options.Background, ClassSkills: c.ClassSkills}
	if skills := c.speciesSkills(options.Background); len(skills) > 0 {
		origin.SpeciesSkill, origin.SkilledFeat = skills[0], skills[1:]
	}
	var saved map[string]any
	if err := json.Unmarshal(stats, &saved); err != nil {
		t.Fatal(err)
	}
	saved["srd521_"+class+"_admission"] = map[string]any{"class": origin}
	saved["srd521_creation"] = map[string]any{"origin": SpeciesName(species), "background": options.Background}
	saved["srd521_size"] = "medium"
	stats, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	return build, stats
}

// bodyOf is a ruling with the first option of every choice, and this lineage.
func bodyOf(species, lineage string) NewBody {
	n := PlainBody(true, "")
	for _, p := range BodyPicks() {
		n.Take(p, p.Options[0].ID)
	}
	if lineage != "" {
		n.Lineages[species] = lineage
	}
	return n
}

func TestReincarnateGivesEveryCharacterEverySpecies(t *testing.T) {
	for _, class := range CreationOptions().Classes {
		for _, from := range CreationOptions().Species {
			build, stats := admitted(t, from.ID, lineagesOf(&from)[0], class.ID)
			hp := build.StartingHP()
			before, err := Project(stats, 1, hp, hp, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, to := range CreationOptions().Species {
				for _, lineage := range lineagesOf(&to) {
					name := class.ID + ": " + from.ID + " to " + to.ID + " " + lineage
					body := bodyOf(to.ID, lineage)
					reborn, err := body.Reincarnate(stats, 1, to.ID)
					if err != nil {
						t.Fatalf("%s: %v", name, err)
					}
					sheet, err := Project(reborn.Stats, 1, hp+reborn.HitPoints, hp+reborn.HitPoints, 0)
					if err != nil {
						t.Fatalf("%s: %v", name, err)
					}
					want := SpeciesRecord{ID: to.ID, Lineage: lineage}
					if sheet.Species != want.Label() || reborn.Label != want.Label() || sheet.MaxHP.Value != hp+to.HitPoints-from.HitPoints || SpeciesNamed(reborn.Stats) != to.ID || OriginSpecies(reborn.Stats) != to.ID {
						t.Fatalf("%s: a %s with %d Hit Points (had %d)", name, sheet.Species, sheet.MaxHP.Value, hp)
					}
					for _, s := range want.spells(1) {
						if sheet.Spellcasting == nil || !slices.ContainsFunc(sheet.Spellcasting.Spells, func(spell Spell) bool { return spell.ID == s.id && spell.Playable }) {
							t.Errorf("%s: %s is not castable", name, s.id)
						}
					}
					if caster := slices.Contains(spellcastingClasses, class.ID) || class.ID == "warlock"; !caster && len(want.spells(1)) == 0 && sheet.Spellcasting != nil {
						t.Errorf("%s: it still casts", name)
					}
					if before.Abilities["strength"].Score != sheet.Abilities["strength"].Score || len(before.Capabilities) == 0 {
						t.Errorf("%s: it lost what it was", name)
					}
					// It can die and come back again.
					again, err := body.Reincarnate(reborn.Stats, 1, "dwarf")
					if err != nil {
						t.Fatalf("%s, then a Dwarf: %v", name, err)
					}
					dwarf := hp + reborn.HitPoints + again.HitPoints
					if sheet, err = Project(again.Stats, 1, dwarf, dwarf, 0); err != nil || sheet.Species != "Dwarf" {
						t.Fatalf("%s, then a Dwarf: %v", name, err)
					}
				}
			}
		}
	}
}

func TestReincarnateChangesTheSpeciesSkills(t *testing.T) {
	skills := func(stats []byte) []string {
		s := slices.Clone(readBuild(stats).Skills)
		slices.Sort(s)
		return s
	}
	_, human := admitted(t, "human", "", "fighter")
	had := skills(human)
	dwarf, err := bodyOf("dwarf", "").Reincarnate(human, 1, "dwarf")
	if err != nil {
		t.Fatal(err)
	}
	if left := skills(dwarf.Stats); len(left) != len(had)-4 || len(dwarf.Lost) != 4 || len(dwarf.Gained) != 0 {
		t.Fatalf("from %v to %v, lost %v", had, left, dwarf.Lost)
	}
	back, err := bodyOf("human", "").Reincarnate(dwarf.Stats, 1, "human")
	if err != nil || !slices.Equal(skills(back.Stats), had) || len(back.Gained) != 4 {
		t.Fatalf("%v, want %v: %v", skills(back.Stats), had, err)
	}
	// An Elf's skill that the character has already becomes another.
	body := bodyOf("elf", "drow")
	body.Skill = had[slices.IndexFunc(had, func(s string) bool { return slices.Contains(speciesTable["elf"].skills, s) })]
	elf, err := body.Reincarnate(dwarf.Stats, 1, "elf")
	if err != nil || len(elf.Gained) != 1 || len(skills(elf.Stats)) != len(had)-3 {
		t.Fatalf("%+v: %v", elf, err)
	}
	// The Human's skills end with the Human, but not one with Expertise.
	_, rogue := admitted(t, "human", "", "rogue")
	b := readBuild(rogue)
	taken, _ := speciesSkills(rogue, "rogue", *recordSpecies(rogue))
	b.Expertise = taken[:2]
	var saved map[string]any
	if err := json.Unmarshal(rogue, &saved); err != nil {
		t.Fatal(err)
	}
	saved["srd521"] = b
	if rogue, err = json.Marshal(saved); err != nil {
		t.Fatal(err)
	}
	orc, err := bodyOf("orc", "").Reincarnate(rogue, 1, "orc")
	if err != nil || len(orc.Lost) != 2 || !slices.Contains(skills(orc.Stats), taken[0]) || !slices.Contains(skills(orc.Stats), taken[1]) {
		t.Fatalf("%+v: %v", orc, err)
	}
}

func TestReincarnateRefusesAnUnknownOrigin(t *testing.T) {
	_, stats := speciesCharacter(t, "human", "", "fighter")
	if ReincarnationReason(stats) == "" {
		t.Error("a Human without the record of its creation gets a new body")
	}
	_, stats = speciesCharacter(t, "orc", "", "fighter")
	if reason := ReincarnationReason(stats); reason != "" {
		t.Error(reason)
	}
	if _, err := PlainBody(true, "").Reincarnate(stats, 1, "elf"); err == nil {
		t.Error("an Elf without a lineage")
	}
}

func TestReincarnationDie(t *testing.T) {
	rolls, species, err := PlainBody(true, "").RollReincarnation(&faceDice{faces: []int{1, 1, 4}})
	if err != nil || species != "elf" || !slices.Equal(rolls, []int{1, 1, 4}) {
		t.Errorf("%v %s: %v", rolls, species, err)
	}
	if rolls, species, err = PlainBody(true, "tiefling").RollReincarnation(nil); err != nil || species != "tiefling" || rolls != nil {
		t.Errorf("%v %s: %v", rolls, species, err)
	}
	for face, want := range map[int]string{2: "dragonborn", 3: "dwarf", 5: "gnome", 6: "goliath", 7: "halfling", 8: "human", 9: "orc", 10: "tiefling"} {
		if _, species, _ := PlainBody(true, "").RollReincarnation(&faceDice{faces: []int{face}}); species != want {
			t.Errorf("a %d is %s, not %s", face, species, want)
		}
	}
}

func TestReincarnatable(t *testing.T) {
	stats := func(cause string, willing, humanoid bool) []byte {
		raw, err := json.Marshal(map[string]any{DeathRecordKey: DeathRecord{Profile: deathRecordProfile, DiedAt: 100, Cause: cause}, ResurrectionKey: NewResurrection(false, willing, false), NewBodyKey: PlainBody(humanoid, "")})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	for _, c := range []struct {
		name     string
		data     []byte
		now      int
		eligible bool
	}{
		{"a killed Humanoid without its head", stats(DeathByDamage, true, true), 200, true},
		{"one that died of old age", stats(DeathByOldAge, true, true), 200, true},
		{"10 days", stats(DeathByDamage, true, true), 100 + 10*86400, true},
		{"more than 10 days", stats(DeathByDamage, true, true), 101 + 10*86400, false},
		{"dust", stats(DeathByDust, true, true), 200, false},
		{"an unwilling soul", stats(DeathByDamage, false, true), 200, false},
		{"a Beast", stats(DeathByDamage, true, false), 200, false},
	} {
		if got := Reincarnatable(c.data, c.now, false); got != c.eligible {
			t.Errorf("%s: %v", c.name, got)
		}
	}
	if Reincarnatable(stats(DeathByDamage, true, true), 200, true) {
		t.Error("a character whose player made no choices")
	}
}
