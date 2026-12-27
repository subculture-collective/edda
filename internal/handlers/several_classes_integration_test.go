//go:build integration

package handlers_test

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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

// offers lists the class actions and spells of a sheet, with whether each can
// be used now or why not. A spell is cast with the highest slot that before has.
func (p *playthrough) offers(sheet, before *srd521.CharacterSheet) map[string]string {
	p.t.Helper()
	out := map[string]string{}
	add := func(name string, intent game.ActionIntent) {
		preview := p.prepare(intent)
		out[name] = preview.Reason
		if preview.Available {
			out[name] = "available: " + strings.Join(preview.Options, " ")
		}
	}
	for _, a := range sheet.ClassActions {
		add(a.Kind+":"+a.EntryID+":"+a.Label, game.ActionIntent{Kind: a.Kind, EntryID: a.EntryID, SlotLevel: a.SlotLevel})
	}
	if sheet.Spellcasting == nil {
		return out
	}
	for _, spell := range sheet.Spellcasting.Spells {
		slot := 0
		if before.Spellcasting != nil {
			if i := slices.IndexFunc(before.Spellcasting.Spells, func(s srd521.Spell) bool { return s.ID == spell.ID }); i >= 0 && len(before.Spellcasting.Spells[i].SlotLevels) > 0 {
				slot = slices.Max(before.Spellcasting.Spells[i].SlotLevels)
			}
		}
		add(spell.ID, castIntent(spell.ID, slot))
		// One form of each spell: the class of a cast goes by the spell.
		for _, choice := range spell.Choices[:min(1, len(spell.Choices))] {
			add(spell.ID+":"+choice.ID, castIntent(spell.ID+":"+choice.ID, slot))
		}
	}
	return out
}

// One level in another class takes nothing from what the first class can do.
func TestIntegrationClassActionsStayWithAnotherClass(t *testing.T) {
	for _, tc := range []struct {
		class, other, species, lineage string
		die                            int
	}{
		{"barbarian", "sorcerer", "orc", "", 12}, {"bard", "wizard", "tiefling", "infernal", 8}, {"cleric", "paladin", "dwarf", "", 8},
		{"druid", "cleric", "gnome", "forest-gnome", 8}, {"fighter", "warlock", "goliath", "stone", 10}, {"monk", "rogue", "human", "", 8},
		{"paladin", "cleric", "dragonborn", "red", 10}, {"ranger", "monk", "elf", "wood-elf", 10}, {"rogue", "bard", "halfling", "", 8},
		{"sorcerer", "druid", "tiefling", "abyssal", 6}, {"warlock", "barbarian", "elf", "drow", 8}, {"wizard", "ranger", "elf", "high-elf", 6},
	} {
		t.Run(tc.class+" "+tc.other, func(t *testing.T) {
			table, _, _ := newSpeciesTable(t, tc.class, tc.species, tc.lineage)
			p := &playthrough{classTable: table}
			p.confirm(p.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}, uuid.Nil))
			p.eligible()
			p.toLevel(19, tc.class, tc.die)
			// The new level raises the maximum, and beside another class Pact Magic's slots have a name of their own.
			maximum := regexp.MustCompile(`maximum of \d+`)
			before := p.sheet()
			offered := p.offers(before, before)
			after := p.take(tc.other)
			still := p.offers(after, before)
			for key, text := range offered {
				if got, ok := still[key]; !ok {
					t.Errorf("%s is gone", key)
				} else if maximum.ReplaceAllString(got, "") != maximum.ReplaceAllString(text, "") {
					t.Errorf("%s:\n  before %s\n  after  %s", key, text, got)
				}
			}
			p.usesAll(before)
			for _, r := range before.Resources {
				if tc.class == "warlock" {
					r.ID = strings.Replace(r.ID, "spell-slot-", "pact-slot-", 1)
				}
				if !slices.ContainsFunc(after.Resources, func(a srd521.Resource) bool { return a.ID == r.ID && a.Maximum >= r.Maximum && a.Current >= r.Current }) {
					t.Errorf("%+v isn’t in %+v", r, after.Resources)
				}
			}
			if before.Spellcasting == nil {
				return
			}
			for _, spell := range before.Spellcasting.Spells {
				i := slices.IndexFunc(after.Spellcasting.Spells, func(s srd521.Spell) bool { return s.ID == spell.ID })
				if i < 0 {
					t.Errorf("%s is gone", spell.ID)
					continue
				}
				if got := after.Spellcasting.Spells[i]; got.Playable != spell.Playable || got.Prepared != spell.Prepared || len(got.SlotLevels) < len(spell.SlotLevels) {
					t.Errorf("%s: %+v, was %+v", spell.ID, got, spell)
				}
			}
		})
	}
}

// usesAll uses each class action of the character that a fight allows, a turn
// each. The record keeps every feature, and what only the new class has is
// spent only when the preview says so. before is the sheet without that class.
func (p *playthrough) usesAll(before *srd521.CharacterSheet) {
	p.t.Helper()
	f := p.fighting()
	p.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, p.actor)
	foe := f.ruled("knight", 5, "Bram")[0]
	f.fight(foe)
	record := func() map[string]any {
		var raw []byte
		p.must(testPool.QueryRow(p.t.Context(), `SELECT stats->'srd521' FROM player_characters WHERE id=$1`, p.actor).Scan(&raw))
		var saved struct {
			Features map[string]any   `json:"features"`
			Classes  []map[string]any `json:"classes"`
		}
		p.must(json.Unmarshal(raw, &saved))
		if len(saved.Classes) != 2 {
			p.t.Fatalf("classes %+v", saved.Classes)
		}
		return saved.Features
	}
	used := 0
	for _, a := range p.sheet().ClassActions {
		f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
			f.exec(`UPDATE npcs SET hp=200 WHERE id=$1`, foe)
			e.SetHP(foe, 200)
			return nil
		})
		f.confirm(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 2)
		if f.encounter().Status != "active" {
			p.t.Fatalf("the fight ended before %s", a.Label)
		}
		preview := f.previewIntent(game.ActionIntent{Kind: a.Kind, EntryID: a.EntryID, SlotLevel: a.SlotLevel})
		if !preview.Available {
			continue
		}
		p.t.Logf("%s %s", a.Kind, a.EntryID)
		request := f.request(preview, uuid.Nil)
		if len(preview.Targets) > 0 {
			target := preview.Targets[0].ID
			if slices.ContainsFunc(preview.Targets, func(t game.ActionTarget) bool { return t.ID == foe }) {
				target = foe
			}
			if preview.MaxTargets > 1 {
				request.TargetIDs = []uuid.UUID{target}
			} else {
				request.TargetID = target
			}
		}
		kept, had := record(), p.sheet().Resources
		f.confirm(request, 12)
		used++
		now := record()
		for key := range kept {
			if _, ok := now[key]; !ok && !strings.Contains(key, "spent") {
				p.t.Errorf("%s loses %s", a.Label, key)
			}
		}
		sheet := p.sheet()
		for _, h := range had {
			if slices.ContainsFunc(before.Resources, func(r srd521.Resource) bool { return r.ID == h.ID }) || slices.ContainsFunc(preview.Costs, func(c game.ActionCost) bool { return c.ResourceID == h.ID }) {
				continue
			}
			if got := left(sheet, h.ID); got != [2]int{h.Current, h.Maximum} {
				p.t.Errorf("%s: %s %v after %d of %d, costs %+v", a.Label, h.ID, got, h.Current, h.Maximum, preview.Costs)
			}
		}
	}
	p.t.Logf("used %d of %d class actions", used, len(p.sheet().ClassActions))
}
