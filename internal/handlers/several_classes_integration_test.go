//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// eligible raises the scores a class asks for before a character can take a
// level in it.
func (p *playthrough) eligible() {
	p.t.Helper()
	p.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities}',(SELECT jsonb_object_agg(key,CASE WHEN key='constitution' THEN value ELSE to_jsonb(GREATEST(13,value::int)) END) FROM jsonb_each(stats#>'{srd521,abilities}'))) WHERE id=$1`, p.actor)
}

// inClass is the entry of the character's next level in class, with the first
// free options of everything it asks.
func (p *playthrough) inClass(method string, sheet *srd521.CharacterSheet, class string) string {
	p.t.Helper()
	i := slices.IndexFunc(sheet.ClassOptions, func(o srd521.ClassOption) bool { return o.Class == class })
	if i < 0 || sheet.ClassOptions[i].Reason != "" {
		p.t.Fatalf("%s isn’t offered: %+v", class, sheet.ClassOptions)
	}
	option := sheet.ClassOptions[i]
	if option.Level > 1 {
		return class + ":" + p.levelEntry(method, sheet.As(class), option.Level)
	}
	parts, taken := []string{method}, map[string]bool{}
	for _, g := range option.Choices {
		if g.Needs != "" && !taken[g.Needs] {
			continue
		}
		pick := []string{g.Verb}
		for _, id := range g.Options {
			if len(pick) <= g.Count && !(strings.HasPrefix(g.Verb, "extra-") && taken[strings.TrimPrefix(g.Verb, "extra-")+"/"+id]) {
				pick = append(pick, id)
				taken[g.Verb+"/"+id] = true
			}
		}
		parts = append(parts, strings.Join(pick, "/"))
	}
	return class + ":" + strings.Join(parts, "+")
}

// take gives the character its next level in class.
func (p *playthrough) take(class string) *srd521.CharacterSheet {
	p.t.Helper()
	level := p.level() + 1
	p.exec(`UPDATE player_characters SET experience=$2 WHERE id=$1`, p.actor, classLevelXP[level])
	before := p.sheet()
	method, dice := "fixed", []int{}
	if level%2 == 0 {
		method, dice = "roll", []int{level % 6}
	}
	intent := game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: p.inClass(method, before, class)}
	preview := p.prepare(intent)
	if !preview.Available {
		p.t.Fatalf("level %d %s: %s", level, intent.EntryID, preview.Reason)
	}
	p.confirm(p.request(intent, uuid.Nil), dice...)
	if got := p.level(); got != level {
		p.t.Fatalf("level %d after %s, want %d", got, intent.EntryID, level)
	}
	p.openChoices()
	after := p.sheet()
	if after.MaxHP.Value <= before.MaxHP.Value {
		p.t.Fatalf("maximum HP %d after %d", after.MaxHP.Value, before.MaxHP.Value)
	}
	return after
}

// A character of any class takes levels in others with only what its sheet
// offers, and still wins its fights.
func TestIntegrationLevelsInSeveralClasses(t *testing.T) {
	for _, tc := range []struct{ classes, species, lineage string }{
		{"barbarian bard cleric", "orc", ""},
		{"bard sorcerer warlock", "tiefling", "infernal"},
		{"cleric paladin druid", "dwarf", ""},
		{"druid monk ranger", "gnome", "forest-gnome"},
		{"fighter wizard rogue", "goliath", "stone"},
		{"monk cleric fighter", "human", ""},
		{"paladin warlock sorcerer", "dragonborn", "red"},
		{"ranger druid barbarian", "elf", "wood-elf"},
		{"rogue ranger bard", "halfling", ""},
		{"sorcerer wizard monk", "tiefling", "abyssal"},
		{"warlock fighter paladin", "elf", "drow"},
		{"wizard rogue sorcerer", "elf", "high-elf"},
	} {
		classes := strings.Fields(tc.classes)
		t.Run(tc.classes, func(t *testing.T) {
			table, _, _ := newSpeciesTable(t, classes[0], tc.species, tc.lineage)
			p := &playthrough{classTable: table}
			p.confirm(p.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}, uuid.Nil))
			p.eligible()
			p.openChoices()
			levels := map[string]int{classes[0]: 1}
			var sheet *srd521.CharacterSheet
			for _, i := range []int{1, 0, 0, 1, 1, 2, 2, 0, 2, 1} {
				sheet = p.take(classes[i])
				levels[classes[i]]++
				for _, c := range sheet.Classes {
					if c.Level != levels[c.Class] {
						t.Fatalf("%s %d, want %v", c.Class, c.Level, levels)
					}
				}
			}
			if len(sheet.Classes) != 3 {
				t.Fatalf("classes %+v", sheet.Classes)
			}
			p.fight(p.ready())
		})
	}
}
