//go:build integration

package handlers_test

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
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

// unskilled names three skills the sheet has no proficiency in.
func (p *playthrough) unskilled() []string {
	p.t.Helper()
	out := []string{}
	for skill, value := range p.sheet().Skills {
		if !slices.ContainsFunc(value.Derivation, func(term srd521.Term) bool { return strings.Contains(term.Label, "Recorded skill") }) {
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
		}
		picks := []string{}
		for i := range g.Options {
			id := g.Options[(i+level*3)%len(g.Options)]
			base, needs, _ := strings.Cut(id, ":")
			held := sheet.Spellbook != nil && slices.Contains(sheet.Spellbook.Book, id) || book[id]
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

// toTwenty takes the character from its level to 20, alternating fixed and
// rolled Hit Points.
func (p *playthrough) toTwenty(class string, die int) {
	p.t.Helper()
	p.openChoices()
	for level := p.level() + 1; level <= 20; level++ {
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

// A character made in guided creation reaches level 20 with only the choices
// its sheet offers.
func TestIntegrationClassPlaythroughs(t *testing.T) {
	t.Run("warlock", func(t *testing.T) {
		(&playthrough{classTable: newNativeWarlock(t)}).toTwenty("warlock", 8)
	})
	// Every new Human with a background keeps its Origin feat to level 20.
	for _, tc := range []struct {
		class, background string
		die               int
	}{{"fighter", "acolyte", 10}, {"monk", "sage", 8}, {"wizard", "sage", 6}, {"cleric", "acolyte", 8}, {"rogue", "criminal", 8}, {"warlock", "sage", 8}} {
		t.Run("created-"+tc.class, func(t *testing.T) {
			e := createdPlayer(t, tc.class, tc.background, "a")
			c := &classTable{t: t, campaign: e.campaign, actor: e.mira, location: e.location, dice: &lifecycleIntegrationDice{}, queries: statedb.New(testPool)}
			(&playthrough{classTable: c}).toTwenty(tc.class, tc.die)
			if grant := c.sheet().FeatGrants[0]; grant.Grant != "background" || grant.Feat == "" {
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
