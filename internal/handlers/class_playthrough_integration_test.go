//go:build integration

package handlers_test

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// playthrough advances one character using only what its sheet offers, as a
// player does. turn varies which option each choice takes.
type playthrough struct {
	*classTable
	turn int
}

func (p *playthrough) level() (level int) {
	p.t.Helper()
	p.must(testPool.QueryRow(p.t.Context(), `SELECT level FROM player_characters WHERE id=$1`, p.actor).Scan(&level))
	return level
}

// openChoices takes every choice the sheet still offers, one at a time.
func (p *playthrough) openChoices() {
	p.t.Helper()
	for range 40 {
		open := slices.DeleteFunc(slices.Clone(p.sheet().CreationChoices), func(c srd521.CreationChoice) bool { return c.Kind == srd521.LongRest })
		if len(open) == 0 {
			p.deftExplorer()
			return
		}
		p.turn++
		choice := open[p.turn*7%len(open)]
		entry := choice.EntryID
		if strings.HasSuffix(entry, "/skilled") {
			entry += "/" + strings.Join(p.unskilled(), "+")
		}
		if grant, ok := strings.CutSuffix(entry, "/magic-initiate"); ok {
			grants := p.sheet().FeatGrants
			offers := grants[slices.IndexFunc(grants, func(g srd521.FeatGrantStatus) bool { return g.Grant == grant })].InitiateSpells
			offer := offers[p.turn%len(offers)]
			entry += "/list=" + offer.List + "+ability=wisdom+cantrips=" + offer.Cantrips[0].ID + "," + offer.Cantrips[1].ID + "+spell=" + offer.Spells[p.turn%len(offer.Spells)].ID
		}
		p.confirm(p.request(game.ActionIntent{Kind: choice.Kind, EntryID: entry}, uuid.Nil))
	}
	p.t.Fatalf("choices stay open: %+v", p.sheet().CreationChoices)
}

// deftExplorer makes the Ranger's level 2 choice, which has its own panel.
func (p *playthrough) deftExplorer() {
	p.t.Helper()
	skills, languages := []string{}, []string{}
	for _, option := range p.prepare(game.ActionIntent{Kind: srd521.ChooseRangerDeft}).Options {
		if skill, ok := strings.CutPrefix(option, "skill/"); ok {
			skills = append(skills, skill)
		} else if strings.HasPrefix(option, "language-") {
			languages = append(languages, option)
		}
	}
	if len(skills) > 0 && len(languages) > 1 {
		p.confirm(p.request(game.ActionIntent{Kind: srd521.ChooseRangerDeft, EntryID: strings.Join([]string{"deft-explorer", skills[0], languages[0], languages[1]}, "/")}, uuid.Nil))
	}
}

// unskilled names three skills the sheet has no proficiency in.
func (p *playthrough) unskilled() []string {
	p.t.Helper()
	out := []string{}
	for skill, value := range p.sheet().Skills {
		if !slices.ContainsFunc(value.Derivation, func(term srd521.Term) bool {
			label := strings.ToLower(term.Label)
			return !strings.HasPrefix(label, "jack of all trades") && (strings.Contains(label, "proficienc") || strings.Contains(label, "expertise"))
		}) {
			out = append(out, skill)
		}
	}
	slices.Sort(out)
	return out[:3]
}

func spellLevel(id string) int {
	spell, _ := srd521.CohortSpellByID(id)
	return spell.Level
}

// levelEntry fills the next level's choices the way the web app composes them.
func (p *playthrough) levelEntry(method string, sheet *srd521.CharacterSheet, level int) string {
	p.t.Helper()
	parts := []string{method}
	if strings.HasPrefix(sheet.Scope, "fighter-1-") && strings.Contains(sheet.Scope, "-defense-") {
		// The first release's Fighter has no level 2 choices.
		return method
	}
	if strings.HasPrefix(sheet.Scope, "fighter-") {
		parts = append(parts, "keep")
		switch {
		case level == 3:
			parts = append(parts, "champion")
		case level == 7:
			for _, id := range []string{"archery", "defense", "great-weapon-fighting", "two-weapon-fighting"} {
				if !slices.ContainsFunc(sheet.Capabilities, func(c srd521.Capability) bool { return c.ID == "feat-"+id }) {
					return strings.Join(append(parts, id), "+")
				}
			}
		case len(sheet.FighterMasteryOptions) > 0:
			parts = append(parts, strings.ReplaceAll(sheet.FighterMasteryOptions[0], " ", "_"))
		}
		return strings.Join(parts, "+")
	}
	groups := sheet.LevelChoices()
	taken, book, dropped := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, g := range groups {
		// A replacement is optional; take it on even levels.
		if len(g.Replace) > 0 && level%2 == 1 {
			continue
		}
		fromBook := g.Verb == "prepare-wizard-spell" || g.Verb == "signature-spell" || strings.HasPrefix(g.Verb, "mastery-level-")
		old := ""
		if len(g.Replace) > 0 {
			old = g.Replace[level%len(g.Replace)]
			if strings.HasPrefix(old, "pact-of-") {
				// Other invocations need the pact.
				continue
			}
		}
		picks := []string{}
		for i := range g.Options {
			id := g.Options[(i+level*3)%len(g.Options)]
			base, needs, _ := strings.Cut(id, ":")
			// Without the spellbook at hand, only the spells learned since can be prepared.
			held := sheet.Spellbook != nil && (!sheet.Spellbook.Away && slices.Contains(sheet.Spellbook.Book, id) || slices.Contains(sheet.Spellbook.Unwritten, id)) || book[id]
			// Lifedrinker is one invocation with three damage types.
			if len(picks) == g.Count || base == "lifedrinker" && taken[base] || taken[id] && !fromBook || fromBook && (!held || taken["book "+id]) || strings.HasPrefix(id, "lessons-of-the-first-ones:skilled") || dropped[needs] || g.Verb == "replace-arcanum" && spellLevel(id) != spellLevel(old) {
				continue
			}
			picks = append(picks, id)
			if fromBook {
				taken["book "+id] = true
			} else {
				taken[id], taken[base] = true, true
			}
			if strings.HasPrefix(g.Verb, "learn-") {
				book[id] = true
			}
		}
		if len(picks) < g.Count {
			if len(g.Replace) > 0 {
				continue
			}
			p.t.Fatalf("level %d %s: %d of %d options left", level, g.Verb, len(picks), g.Count)
		}
		if old != "" {
			// An invocation may name the cantrip it improves or need a pact.
			named := strings.HasPrefix(old, "pact-of-")
			for id := range taken {
				named = named || strings.HasSuffix(id, ":"+old)
			}
			if named || slices.ContainsFunc(sheet.Capabilities, func(c srd521.Capability) bool { return strings.HasSuffix(c.ID, ":"+old) }) {
				continue
			}
			dropped[old] = true
			picks = append([]string{old}, picks...)
		}
		separate := g.Verb == "prepare-wizard-spell" || g.Verb == "signature-spell" || strings.HasPrefix(g.Verb, "learn-") && g.Verb != "learn-metamagic" || slices.Contains([]string{"cantrip", "spell", "invocation", "arcanum"}, g.Verb)
		if separate {
			for _, id := range picks {
				parts = append(parts, g.Verb+"/"+id)
			}
			continue
		}
		parts = append(parts, strings.Join(append([]string{g.Verb}, picks...), "/"))
	}
	return strings.Join(parts, "+")
}

// toLevel advances the character to a level with the choices its sheet offers.
func (p *playthrough) toLevel(last int, class string, die int) {
	p.t.Helper()
	p.openChoices()
	for level := p.level() + 1; level <= last; level++ {
		p.exec(`UPDATE player_characters SET experience=$2 WHERE id=$1`, p.actor, classLevelXP[level])
		before := p.sheet()
		method, dice := "fixed", []int{}
		if level%2 == 0 {
			method, dice = "roll", []int{level % die}
		}
		entry := p.levelEntry(method, before, level)
		preview := p.prepare(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: entry})
		if !preview.Available {
			p.t.Fatalf("%s level %d %s: %s", class, level, entry, preview.Reason)
		}
		p.confirm(p.request(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: entry}, uuid.Nil), dice...)
		if got := p.level(); got != level {
			p.t.Fatalf("%s advanced to %d, want %d", class, got, level)
		}
		p.openChoices()
		after := p.sheet()
		if want := class + "-" + strconv.Itoa(level) + "-"; !strings.HasPrefix(after.Scope, want) {
			p.t.Fatalf("scope %s, want %s", after.Scope, want)
		}
		if after.MaxHP.Value <= before.MaxHP.Value {
			p.t.Fatalf("%s %d: maximum HP %d after %d", class, level, after.MaxHP.Value, before.MaxHP.Value)
		}
	}
}

// toTwenty takes the character from its level to 20, alternating fixed and
// rolled Hit Points.
func (p *playthrough) toTwenty(class string, die int) {
	p.t.Helper()
	p.toLevel(20, class, die)
	final := p.sheet()
	feats := 0
	for _, grant := range final.FeatGrants {
		if grant.Name != "" {
			feats++
		}
	}
	if final.Proficiency.Value != 6 || feats < 5 {
		p.t.Fatalf("%s 20: proficiency %d, %d feats of %+v", class, final.Proficiency.Value, feats, final.FeatGrants)
	}
	if text := fmt.Sprint(p.prepare(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "fixed"}).Available); text != "false" {
		p.t.Fatal("advanced past level 20")
	}
}

// fighting is the created character's side of a fight with creatures the owner
// rules.
func (p *playthrough) fighting() ruledTable {
	return ruledTable{&featureTable{spatialFixture: &spatialFixture{t: p.t, campaign: p.campaign, actor: p.actor}, faces: &fallFaces{}}}
}

// ready wears the character's armor, takes its first weapon in hand and fills
// the other hand with a Shield or a focus when it has one. It returns the
// weapon.
func (p *playthrough) ready() (weapon uuid.UUID) {
	p.t.Helper()
	rows, err := testPool.Query(p.t.Context(), `SELECT id,item_type,properties FROM items WHERE player_character_id=$1 AND NOT equipped ORDER BY item_type='misc',item_type,name,id`, p.actor)
	p.must(err)
	type carried struct {
		id   uuid.UUID
		kind string
		raw  []byte
	}
	items := []carried{}
	for rows.Next() {
		var item carried
		p.must(rows.Scan(&item.id, &item.kind, &item.raw))
		items = append(items, item)
	}
	p.must(rows.Err())
	twoHanded := false
	for _, item := range items {
		if item.kind == "misc" && twoHanded {
			continue
		}
		intent := game.ActionIntent{Kind: srd521.EquipmentEquip, EntryID: item.id.String()}
		if item.kind == "weapon" && weapon != uuid.Nil || !p.prepare(intent).Available {
			continue
		}
		p.confirm(p.request(intent, uuid.Nil))
		if item.kind == "weapon" {
			weapon = item.id
			kind, _ := srd521.HandWeapon(item.raw)
			twoHanded = kind.TwoHanded()
		}
	}
	return weapon
}

// armor lists the character's armor and Shields that match a condition.
func (p *playthrough) armor(where string) (ids []uuid.UUID) {
	p.t.Helper()
	rows, err := testPool.Query(p.t.Context(), `SELECT id FROM items WHERE player_character_id=$1 AND item_type='armor' AND `+where, p.actor)
	p.must(err)
	ids, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	p.must(err)
	return ids
}

// fight has the owner rule a Skeleton, then defeats it with the weapon in hand
// and one spell, and earns its experience. It reports whether a spell was cast.
func (p *playthrough) fight(weapon uuid.UUID) (cast bool) {
	p.t.Helper()
	f := p.fighting()
	foe := f.ruled("skeleton", 5, "Bones")[0]
	f.fight(foe)
	full, xp := f.hp(foe), f.number(`SELECT experience FROM player_characters WHERE id=$1`, p.actor)
	attack := func() {
		p.t.Helper()
		f.confirm(f.request(f.previewIntent(attackIntent(weapon)), foe), 18)
		// A Soldier's Savage Attacker holds the hit until the player picks a roll.
		if f.encounter().Active().Savage != nil {
			f.confirm(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterDamageChoice, EntryID: srd521.SavageSecond}), uuid.Nil), 1)
		}
	}
	attack()
	if f.hp(foe) >= full {
		p.t.Fatal("the weapon dealt no damage")
	}
	for range 12 {
		if f.encounter().Status != "active" {
			break
		}
		f.confirm(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 2)
		if !cast {
			// With the weapon away, a hand is free for Somatic components.
			if away := f.previewIntent(stowIntent(weapon)); away.Available {
				f.confirm(f.request(away, uuid.Nil), 1)
			}
			if spell := p.spellAt(f, foe); spell != nil {
				request := f.request(spell, foe)
				if spell.MaxTargets > 0 {
					request.TargetID, request.TargetIDs = uuid.Nil, []uuid.UUID{foe}
				}
				f.confirm(request, 18)
				cast = true
				continue
			}
		}
		attack()
	}
	if enc := f.encounter(); enc.Status != "completed" {
		p.t.Fatalf("still fighting: %+v", enc.Actors)
	}
	if got := f.number(`SELECT experience FROM player_characters WHERE id=$1`, p.actor); got != xp+50 {
		p.t.Fatalf("%d XP, want %d", got, xp+50)
	}
	return cast
}

// spellAt previews the sheet's first spell that can be cast on foe now, or nil.
func (p *playthrough) spellAt(f ruledTable, foe uuid.UUID) *game.ActionPreview {
	p.t.Helper()
	sheet := p.sheet()
	if sheet.Spellcasting == nil {
		return nil
	}
	for _, spell := range sheet.Spellcasting.Spells {
		slot := 0
		if len(spell.SlotLevels) > 0 {
			slot = spell.SlotLevels[0]
		}
		preview := f.previewIntent(castIntent(spell.ID, slot))
		if preview.Available && slices.ContainsFunc(preview.Targets, func(t game.ActionTarget) bool { return t.ID == foe && t.UnavailableReason == "" }) {
			return preview
		}
	}
	return nil
}

// A character of every class made in guided creation takes its equipment, wins
// a fight and reaches level 20 with only the choices its sheet offers.
func TestIntegrationClassPlaythroughs(t *testing.T) {
	for _, class := range []struct {
		id, species, lineage string
		die                  int
		// casts says the first spells it prepares include one for a lone foe.
		casts bool
	}{{"barbarian", "orc", "", 12, false}, {"bard", "tiefling", "infernal", 8, true}, {"cleric", "dwarf", "", 8, true}, {"druid", "gnome", "forest-gnome", 8, true}, {"fighter", "goliath", "stone", 10, false}, {"monk", "human", "", 8, false}, {"paladin", "dragonborn", "red", 10, false}, {"ranger", "elf", "wood-elf", 10, true}, {"rogue", "halfling", "", 8, false}, {"sorcerer", "tiefling", "abyssal", 6, true}, {"warlock", "elf", "drow", 8, true}, {"wizard", "elf", "high-elf", 6, true}} {
		t.Run(class.id, func(t *testing.T) {
			table, _, _ := newSpeciesTable(t, class.id, class.species, class.lineage)
			p := &playthrough{classTable: table}
			p.confirm(p.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}, uuid.Nil))
			p.openChoices()
			weapon := p.ready()
			if left := p.armor(`NOT equipped`); len(left) != 0 {
				t.Fatalf("%d pieces of starting armor can't be put on", len(left))
			}
			if cast := p.fight(weapon); cast != class.casts {
				t.Fatalf("cast a spell at the foe: %t", cast)
			}
			p.toTwenty(class.id, class.die)
			if grant := p.sheet().FeatGrants[0]; grant.Grant != "background" || grant.Feat == "" {
				t.Fatalf("background feat %+v", grant)
			}
		})
	}
	// Characters saved by the first release move onto the class record.
	t.Run("first-release-fighter", func(t *testing.T) {
		(&playthrough{classTable: newClassTable(t, "first_release_fighter.json", 1, 12, 0, nil)}).toTwenty("fighter", 10)
	})
	t.Run("first-release-cleric", func(t *testing.T) {
		(&playthrough{classTable: newClassTable(t, "first_release_cleric.json", 1, 10, 0, nil)}).toTwenty("cleric", 8)
	})
}
