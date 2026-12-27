//go:build integration

package handlers_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// classLevels are the columns of a class's features table in the SRD that a level
// changes. Every list starts at level 1.
type classLevels struct {
	class string
	die   int
	// counts are the uses that the sheet lists by their resource, and "cantrips" and
	// "prepared" for the spells a caster chose.
	counts map[string][]int
	// slots are the spell slots of a level by spell level.
	slots func(level int) []int
	// features are the capabilities that a level brings, beside its feat.
	features map[int][]string
	// feats are the levels with an Ability Score Improvement or an Epic Boon.
	feats []int
}

var fullCasterRows = [][]int{
	{2}, {3}, {4, 2}, {4, 3}, {4, 3, 2}, {4, 3, 3}, {4, 3, 3, 1}, {4, 3, 3, 2}, {4, 3, 3, 3, 1}, {4, 3, 3, 3, 2},
	{4, 3, 3, 3, 2, 1}, {4, 3, 3, 3, 2, 1}, {4, 3, 3, 3, 2, 1, 1}, {4, 3, 3, 3, 2, 1, 1}, {4, 3, 3, 3, 2, 1, 1, 1},
	{4, 3, 3, 3, 2, 1, 1, 1}, {4, 3, 3, 3, 2, 1, 1, 1, 1}, {4, 3, 3, 3, 3, 1, 1, 1, 1}, {4, 3, 3, 3, 3, 2, 1, 1, 1},
	{4, 3, 3, 3, 3, 2, 2, 1, 1},
}

func fullCaster(level int) []int { return fullCasterRows[level-1] }

// A Paladin's table is that of a full caster with half its level, rounded up.
func halfCaster(level int) []int { return fullCasterRows[(level+1)/2-1] }

func pactCaster(level int) []int {
	slots := make([]int, min(5, (level+1)/2))
	slots[len(slots)-1] = []int{1, 2, 3, 4}[slices.IndexFunc([]int{1, 10, 16, 20}, func(last int) bool { return level <= last })]
	return slots
}

var (
	preparedByLevel = []int{4, 5, 6, 7, 9, 10, 11, 12, 14, 15, 16, 16, 17, 17, 18, 18, 19, 20, 21, 22}
	usualFeats      = []int{4, 8, 12, 16, 19}
)

// climbs takes a created character of a class from level 1 to 20 through the shared
// confirmation. Every level needs its XP and all its choices, brings the table's row
// once and rolls back whole.
func (c classLevels) climbs(t *testing.T) {
	t.Helper()
	table, _, _ := newSpeciesTable(t, c.class, "human", "")
	p := &playthrough{classTable: table}
	p.confirm(p.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}, uuid.Nil))
	p.openChoices()
	f := p.fighting()
	for level := 1; level <= 20; level++ {
		if !t.Run(fmt.Sprint(level), func(t *testing.T) {
			p.t, f.t = t, t
			before := p.sheet()
			if level > 1 {
				c.takes(p, f, level)
			}
			c.holds(f, before, p.sheet(), level)
		}) {
			return
		}
	}
	p.t = t
	p.exec(`UPDATE player_characters SET experience=400000 WHERE id=$1`, p.actor)
	if p.prepare(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "fixed"}).Available {
		t.Fatal("advanced past level 20")
	}
}

// takes gains one level: rolled Hit Points on even levels, the fixed number on odd ones.
func (c classLevels) takes(p *playthrough, f ruledTable, level int) {
	p.t.Helper()
	method, faces, gain := "fixed", []int(nil), c.die/2+1
	if level%2 == 0 {
		method, faces, gain = "roll", []int{2}, 2
	}
	experience := func(xp int) {
		p.exec(`UPDATE player_characters SET experience=$2 WHERE id=$1`, p.actor, xp)
	}
	experience(classLevelXP[level])
	before := p.sheet()
	intent := game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: p.levelEntry(method, before, level)}
	unavailable := func(what, entry string) {
		p.t.Helper()
		state := campaignSnapshot(p.t, p.campaign)
		if preview := f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: entry}); preview.Available || campaignSnapshot(p.t, p.campaign) != state {
			p.t.Fatalf("%s: %s %v", what, preview.Intent.EntryID, preview.Options)
		}
	}
	experience(classLevelXP[level] - 1)
	unavailable("advanced without the XP", intent.EntryID)
	experience(classLevelXP[level])
	if choices := strings.Split(intent.EntryID, "+"); len(choices) > 1 {
		// A level that only lets the character replace something can be taken as it is.
		if slices.ContainsFunc(before.LevelChoices(), func(g srd521.CasterLevelChoice) bool { return len(g.Replace) == 0 }) {
			unavailable("advanced without choices", method)
		}
		unavailable("took a choice twice", intent.EntryID+"+"+choices[len(choices)-1])
	}
	state := campaignSnapshot(p.t, p.campaign)
	preview := f.previewIntent(intent)
	class, named := strings.ToUpper(c.class[:1])+c.class[1:], false
	shown := strings.Join(preview.Options, " ")
	named = strings.Contains(shown, fmt.Sprintf("%s level %d requires %d ", class, level, classLevelXP[level])) || strings.Contains(shown, fmt.Sprintf("%s %d to %d.", class, level-1, level))
	if !preview.Available || !named || campaignSnapshot(p.t, p.campaign) != state {
		p.t.Fatalf("preview: %t %s %v", preview.Available, preview.Reason, preview.Options)
	}
	request := f.request(preview, uuid.Nil)
	f.rollsBack(request, faces, actionStages...)
	request, result := f.races(request, faces...)
	f.replays(request, result)

	after := p.sheet()
	receipt := receiptAs[srd521.AdvancementReceipt](p.t, result)
	// A Barbarian's Primal Champion raises Constitution for every level it has.
	con := after.Abilities["constitution"].Modifier.Value
	gain += con + (con-before.Abilities["constitution"].Modifier.Value)*(level-1)
	if receipt.Class != c.class || receipt.LevelAfter != level || receipt.HPGain != gain || after.MaxHP.Value != before.MaxHP.Value+gain {
		p.t.Fatalf("receipt %+v; maximum HP %d after %d", receipt, after.MaxHP.Value, before.MaxHP.Value)
	}
	unavailable("advanced twice", intent.EntryID)
	p.openChoices()
}

// holds compares the sheet with the class's row. before is the sheet one level lower.
func (c classLevels) holds(f ruledTable, before, sheet *srd521.CharacterSheet, level int) {
	f.t.Helper()
	build := f.savedBuild()
	resources := f.resources(sheet)
	uses := func(n int) string {
		if n == 0 {
			return ""
		}
		return fmt.Sprintf("%d/%d", n, n)
	}
	if want := 2 + (level-1)/4; sheet.Proficiency.Value != want || resources["hit-dice"] != uses(level) {
		f.t.Fatalf("Proficiency Bonus %d, want %d; Hit Dice %s", sheet.Proficiency.Value, want, resources["hit-dice"])
	}
	has := func(sheet *srd521.CharacterSheet, id string) bool {
		return slices.ContainsFunc(sheet.Capabilities, func(c srd521.Capability) bool { return c.ID == id })
	}
	chosen := map[string]int{}
	if build.Casting != nil && build.Casting.SpellCohort != nil {
		for _, id := range build.Casting.SpellCohort.Spells {
			if spell, found := srd521.CohortSpellByID(id); found && spell.Level == 0 {
				chosen["cantrips"]++
			} else {
				chosen["prepared"]++
			}
		}
	}
	for name, column := range c.counts {
		want := column[level-1]
		if name == "cantrips" && (has(sheet, "magician") || has(sheet, "thaumaturge")) {
			want++
		}
		if name == "cantrips" || name == "prepared" {
			if chosen[name] != want {
				f.t.Errorf("%s: %d, want %d", name, chosen[name], want)
			}
		} else if resources[name] != uses(want) {
			f.t.Errorf("%s: %q, want %q", name, resources[name], uses(want))
		}
	}
	slots := []int{}
	if c.slots != nil {
		slots = c.slots(level)
	}
	for i := range 9 {
		want := ""
		if i < len(slots) {
			want = uses(slots[i])
		}
		if got := resources[fmt.Sprintf("spell-slot-%d", i+1)]; got != want {
			f.t.Errorf("level %d spell slots: %q, want %q", i+1, got, want)
		}
	}
	for _, id := range c.features[level] {
		if !has(sheet, id) || level > 1 && has(before, id) {
			f.t.Errorf("%s did not come with this level", id)
		}
	}
	grant := fmt.Sprintf("level-%d", level)
	if got := slices.ContainsFunc(sheet.FeatGrants, func(g srd521.FeatGrantStatus) bool { return g.Grant == grant && g.Feat != "" }); got != slices.Contains(c.feats, level) {
		f.t.Errorf("a feat at this level: %t", got)
	}
}

// #468-#486
func TestIntegrationBarbarianReachesEachLevel(t *testing.T) {
	classLevels{
		class: "barbarian", die: 12, feats: usualFeats,
		counts: map[string][]int{"rage": {2, 2, 3, 3, 3, 4, 4, 4, 4, 4, 4, 5, 5, 5, 5, 5, 6, 6, 6, 6}},
		features: map[int][]string{
			1: {"rage", "unarmored-defense", "weapon-mastery"}, 2: {"danger-sense", "reckless-attack"}, 3: {"primal-knowledge", "frenzy"},
			5: {"extra-attack", "fast-movement"}, 6: {"mindless-rage"}, 7: {"feral-instinct", "instinctive-pounce"}, 9: {"brutal-strike"},
			10: {"retaliation"}, 11: {"relentless-rage"}, 13: {"improved-brutal-strike"}, 14: {"intimidating-presence"}, 15: {"persistent-rage"},
			17: {"improved-brutal-strike-17"}, 18: {"indomitable-might"}, 19: {"epic-boon"}, 20: {"primal-champion"},
		},
	}.climbs(t)
}

// #530-#548
func TestIntegrationBardReachesEachLevel(t *testing.T) {
	classLevels{
		class: "bard", die: 8, feats: usualFeats, slots: fullCaster,
		counts: map[string][]int{"prepared": preparedByLevel, "cantrips": {2, 2, 2, 3, 3, 3, 3, 3, 3, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4}},
		features: map[int][]string{
			1: {"bardic-inspiration", "bard-spellcasting"}, 2: {"bard-expertise", "jack-of-all-trades"}, 3: {"cutting-words", "lore-bonus-proficiencies"},
			5: {"font-of-inspiration"}, 6: {"magical-discoveries"}, 7: {"countercharm"}, 10: {"magical-secrets"}, 14: {"peerless-skill"},
			18: {"superior-inspiration"}, 19: {"epic-boon"}, 20: {"words-of-creation"},
		},
	}.climbs(t)
}

// #594-#613
func TestIntegrationClericReachesEachLevel(t *testing.T) {
	classLevels{
		class: "cleric", die: 8, feats: usualFeats, slots: fullCaster,
		counts: map[string][]int{
			"prepared": preparedByLevel, "cantrips": {3, 3, 3, 4, 4, 4, 4, 4, 4, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5},
			"channel-divinity": {0, 2, 2, 2, 2, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 4, 4, 4},
		},
		features: map[int][]string{
			1: {"cleric-spellcasting"}, 2: {"channel-divinity", "divine-spark", "turn-undead"}, 3: {"disciple-of-life", "life-domain-spells", "preserve-life"},
			5: {"sear-undead"}, 6: {"blessed-healer"}, 10: {"divine-intervention"}, 17: {"supreme-healing"}, 19: {"epic-boon"}, 20: {"greater-divine-intervention"},
		},
	}.climbs(t)
}

// #701-#720
func TestIntegrationDruidReachesEachLevel(t *testing.T) {
	classLevels{
		class: "druid", die: 8, feats: usualFeats, slots: fullCaster,
		counts: map[string][]int{
			"prepared": preparedByLevel, "cantrips": {2, 2, 2, 3, 3, 3, 3, 3, 3, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4},
			"wild-shape": {0, 2, 2, 2, 2, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 4, 4, 4, 4},
		},
		features: map[int][]string{
			1: {"druid-spellcasting"}, 2: {"wild-shape", "wild-companion"}, 3: {"circle-of-the-land-spells", "lands-aid"}, 5: {"wild-resurgence"},
			6: {"natural-recovery"}, 10: {"natures-ward"}, 14: {"natures-sanctuary"}, 18: {"beast-spells"}, 19: {"epic-boon"}, 20: {"archdruid", "nature-magician"},
		},
	}.climbs(t)
}

// #754-#773
func TestIntegrationFighterReachesEachLevel(t *testing.T) {
	classLevels{
		class: "fighter", die: 10, feats: []int{4, 6, 8, 12, 14, 16, 19},
		counts: map[string][]int{
			"second-wind":  {2, 2, 2, 3, 3, 3, 3, 3, 3, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4},
			"action-surge": {0, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 2, 2, 2, 2},
			"indomitable":  {0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3},
		},
		features: map[int][]string{
			1: {"second-wind", "weapon-mastery"}, 2: {"action-surge", "tactical-mind"}, 3: {"improved-critical", "remarkable-athlete"},
			5: {"extra-attack", "tactical-shift"}, 7: {"additional-fighting-style"}, 9: {"indomitable", "tactical-master"}, 10: {"heroic-warrior"},
			13: {"studied-attacks"}, 15: {"superior-critical"}, 18: {"heroic-rally", "defy-death"}, 19: {"epic-boon"},
		},
	}.climbs(t)
}

// #823-#842
func TestIntegrationMonkReachesEachLevel(t *testing.T) {
	classLevels{
		class: "monk", die: 8, feats: usualFeats,
		counts: map[string][]int{"monks-focus": {0, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20}},
		features: map[int][]string{
			1: {"martial-arts", "unarmored-defense"}, 2: {"unarmored-movement", "monks-focus", "uncanny-metabolism"}, 3: {"deflect-attacks", "open-hand-technique"},
			4: {"slow-fall"}, 5: {"extra-attack", "stunning-strike"}, 6: {"empowered-strikes", "wholeness-of-body"}, 7: {"evasion"}, 9: {"acrobatic-movement"},
			10: {"heightened-focus", "self-restoration"}, 11: {"fleet-step"}, 13: {"deflect-energy"}, 14: {"disciplined-survivor"}, 15: {"perfect-focus"},
			17: {"quivering-palm"}, 18: {"superior-defense"}, 19: {"epic-boon"}, 20: {"body-and-mind"},
		},
	}.climbs(t)
}

// #884-#903
func TestIntegrationPaladinReachesEachLevel(t *testing.T) {
	pool := make([]int, 20)
	for i := range pool {
		pool[i] = 5 * (i + 1)
	}
	classLevels{
		class: "paladin", die: 10, feats: usualFeats, slots: halfCaster,
		counts: map[string][]int{
			"prepared": {2, 3, 4, 5, 6, 6, 7, 7, 9, 9, 10, 10, 11, 11, 12, 12, 14, 14, 15, 15}, "lay-on-hands": pool,
			"channel-divinity": {0, 0, 2, 2, 2, 2, 2, 2, 2, 2, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3},
		},
		features: map[int][]string{
			1: {"lay-on-hands", "paladin-spellcasting", "weapon-mastery"}, 2: {"paladins-smite"}, 3: {"channel-divinity", "oath-of-devotion-spells", "sacred-weapon"},
			5: {"extra-attack", "faithful-steed"}, 6: {"aura-of-protection"}, 7: {"aura-of-devotion"}, 9: {"abjure-foes"}, 10: {"aura-of-courage"},
			11: {"radiant-strikes"}, 14: {"restoring-touch"}, 15: {"smite-of-protection"}, 18: {"aura-expansion"}, 19: {"epic-boon"}, 20: {"holy-nimbus"},
		},
	}.climbs(t)
}

// #990, #998 and #1015-#1034
func TestIntegrationRangerReachesEachLevel(t *testing.T) {
	classLevels{
		class: "ranger", die: 10, feats: usualFeats, slots: halfCaster,
		counts: map[string][]int{
			"prepared":      {2, 3, 4, 5, 6, 6, 7, 7, 9, 9, 10, 10, 11, 11, 12, 12, 14, 14, 15, 15},
			"favored-enemy": {2, 2, 2, 2, 3, 3, 3, 3, 4, 4, 4, 4, 5, 5, 5, 5, 6, 6, 6, 6},
		},
		features: map[int][]string{
			1: {"favored-enemy", "ranger-spellcasting", "weapon-mastery"}, 2: {"deft-explorer"}, 3: {"hunters-lore", "hunters-prey"}, 5: {"extra-attack"},
			6: {"roving"}, 7: {"defensive-tactics"}, 9: {"ranger-expertise"}, 10: {"tireless"}, 11: {"superior-hunters-prey"}, 13: {"relentless-hunter"},
			14: {"natures-veil"}, 15: {"superior-hunters-defense"}, 17: {"precise-hunter"}, 18: {"feral-senses"}, 19: {"epic-boon"}, 20: {"foe-slayer"},
		},
	}.climbs(t)
}

// #1558-#1577
func TestIntegrationWarlockReachesEachLevel(t *testing.T) {
	arcanum := func(from int) []int {
		column := make([]int, 20)
		for i := from - 1; i < 20; i++ {
			column[i] = 1
		}
		return column
	}
	classLevels{
		class: "warlock", die: 8, feats: usualFeats, slots: pactCaster,
		counts: map[string][]int{
			"prepared": {2, 3, 4, 5, 6, 7, 8, 9, 10, 10, 11, 11, 12, 12, 13, 13, 14, 14, 15, 15}, "cantrips": {2, 2, 2, 3, 3, 3, 3, 3, 3, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4},
			"mystic-arcanum-6": arcanum(11), "mystic-arcanum-7": arcanum(13), "mystic-arcanum-8": arcanum(15), "mystic-arcanum-9": arcanum(17),
		},
		features: map[int][]string{
			1: {"eldritch-invocations", "pact-magic"}, 2: {"magical-cunning"}, 3: {"dark-ones-blessing", "fiend-spells"}, 6: {"dark-ones-own-luck"},
			9: {"contact-patron"}, 10: {"fiendish-resilience"}, 11: {"mystic-arcanum"}, 14: {"hurl-through-hell"}, 19: {"epic-boon"}, 20: {"eldritch-master"},
		},
	}.climbs(t)
}
