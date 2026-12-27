package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// CasterLevelChoice describes one group of choices for the next caster level.
// Replacements are optional and may only remove a spell held before the step.
type CasterLevelChoice struct {
	Verb    string   `json:"verb"`
	Label   string   `json:"label"`
	Count   int      `json:"count"`
	Options []string `json:"options"`
	Replace []string `json:"replace,omitempty"`
}

// A step is staged on the private build used for preview or confirmation.
// It cannot be supplied by saved stats or grant eligibility to a later level.
type casterStep struct {
	from    int
	after   *Build
	summary string
	sources []string
}

// Adapted from the Bard table (SRD 5.2.1 pp. 31–35). College of Lore
// features are added from the subclass table at their own levels.
var bardRowFeatures = [21][]string{
	1:  {"bardic-inspiration", "spellcasting"},
	2:  {"expertise", "jack-of-all-trades"},
	3:  {"bard-subclass"},
	4:  {"ability-score-improvement"},
	5:  {"font-of-inspiration"},
	7:  {"countercharm"},
	8:  {"ability-score-improvement"},
	9:  {"expertise"},
	10: {"magical-secrets"},
	12: {"ability-score-improvement"},
	16: {"ability-score-improvement"},
	18: {"superior-inspiration"},
	19: {"epic-boon"},
	20: {"words-of-creation"},
}

func completeBardRow(b *Build, level int) bool {
	if !isBardCaster(b) || level < 1 || level > 20 || !b.Features.Entitled || b.Features.Profile != FeatureFixtureProfile ||
		b.Multiclass != nil || b.CreationChoices != nil || b.FeatSelection != nil || b.Monk != nil || b.Bard != nil || b.Barbarian != nil ||
		len(b.Skills) < 3 || validateBardSkills(level, b) != nil || validateBardCasting(b, level) != nil {
		return false
	}
	f := b.Features
	expertise := 0
	if level >= bardExpertiseLevel {
		expertise += bardExpertisePerFeature
	}
	if level >= bardMoreExpertiseLevel {
		expertise += bardExpertisePerFeature
	}
	if !b.expertiseFits(len(b.Expertise), expertise) || (level < 3 && f.Subclass != "") ||
		(level >= 3 && (f.Subclass != CollegeOfLore || len(f.LoreSkills) != LoreBonusSkills)) ||
		(level >= MagicalDiscoveriesLevel && len(f.Discoveries) != MagicalDiscoveriesCount) {
		return false
	}
	for _, id := range f.Discoveries {
		if _, ok := CohortSpellByID(id); !ok || slices.Contains(b.Casting.SpellCohort.Spells, id) {
			return false
		}
	}
	cantrips, prepared := bardHeld(b.Casting.SpellCohort.Spells, bardAlwaysPrepared(b, level), level)
	return cantrips == BardCantrips(level) && prepared == BardPreparedCount(level)
}

const bardTraining = "bard-first-class-training"

func projectBardProgression(sheet *CharacterSheet, b *Build, level, xp int) {
	if instruments := b.Features.BardInstruments; len(instruments) > 0 {
		label := "Light armor and Musical Instruments (" + strings.Join(instruments, ", ") + ")"
		if b.part == nil || !b.part.later {
			label = "Simple weapons, " + label
		}
		sheet.Capabilities = append(sheet.Capabilities, Capability{bardTraining, label, prefix + "bard/core-traits", false})
	}
	if level >= jackOfAllTradesLevel {
		applyJackOfAllTrades(sheet, withLoreSkills(b))
		sheet.Capabilities = append(sheet.Capabilities, Capability{jackOfAllTradesFeature, "Jack of All Trades (skill checks without proficiency)", jackOfAllTradesSource, true})
	}
	if b.Features.Subclass == CollegeOfLore {
		lore, _ := classSubclass("bard")
		sheet.Capabilities = append(sheet.Capabilities, Capability{lore.ID, lore.Name, lore.SourceID(), false})
	}
	for _, l := range asiLevels("bard") {
		if level >= l {
			sheet.Capabilities = append(sheet.Capabilities, Capability{fmt.Sprintf("ability-score-improvement-%d", l), fmt.Sprintf("Ability Score Improvement or another feat (Bard %d)", l), subclassCatalogue + "feature/bard/ability-score-improvement", false})
		}
	}
	if level >= 19 {
		sheet.Capabilities = append(sheet.Capabilities, Capability{"epic-boon", "Epic Boon or another feat", subclassCatalogue + "feature/bard/epic-boon", false})
	}
	if level < 20 && xp >= clericLevelXP[level+1] && completeBardRow(b, level) {
		sheet.BardLevelChoices = bardLevelChoices(b, level+1)
	}
}

func bardLevelChoices(b *Build, level int) []CasterLevelChoice {
	var groups []CasterLevelChoice
	if level == bardExpertiseLevel || level == bardMoreExpertiseLevel || level == subclassLevel {
		var skills []string
		for skill := range skillAbilities {
			if bardProficient(b, skill) == (level != subclassLevel) && !b.expert(skill) {
				skills = append(skills, skill)
			}
		}
		slices.Sort(skills)
		if level == subclassLevel {
			groups = append(groups, CasterLevelChoice{CollegeOfLore, "College of Lore bonus skill", LoreBonusSkills, skills, nil})
		} else if count := b.expertise(bardExpertisePerFeature, len(skills)); count > 0 {
			groups = append(groups, CasterLevelChoice{"expertise", "Expertise", count, skills, nil})
		}
	}
	always := bardAlwaysPrepared(b, level)
	held := b.Casting.SpellCohort.Spells
	var cantrips, spells, discoveries, oldCantrips, oldSpells []string
	for _, id := range held {
		if slices.Contains(always, id) {
			continue
		}
		if l, _ := bardSpellLevel(id, level); l == 0 {
			oldCantrips = append(oldCantrips, id)
		} else {
			oldSpells = append(oldSpells, id)
		}
	}
	slots := FullCasterSlots(level)
	for _, spell := range cohortSpellContracts() {
		id := spell.ID
		if slices.Contains(held, id) || slices.Contains(always, id) {
			continue
		}
		if l, ok := bardSpellLevel(id, level); ok {
			if l == 0 {
				cantrips = append(cantrips, id)
			} else if slots[l-1] > 0 {
				spells = append(spells, id)
			}
		}
		if l, ok := otherListLevel(id); ok && level >= MagicalDiscoveriesLevel && (l == 0 || slots[l-1] > 0) {
			discoveries = append(discoveries, id)
		}
	}
	add := func(verb, label string, count int, options, replace []string) {
		if count == 0 || (len(replace) > 0 && len(options) == 0) {
			return
		}
		slices.Sort(options)
		groups = append(groups, CasterLevelChoice{verb, label, count, slices.Compact(options), replace})
	}
	add("learn-bard-cantrip", "New cantrip", BardCantrips(level)-len(oldCantrips), cantrips, nil)
	add("learn-bard-spell", "New prepared spell", BardPreparedCount(level)-len(oldSpells), spells, nil)
	if level == MagicalDiscoveriesLevel {
		add("learn-discovery", "Magical Discoveries", MagicalDiscoveriesCount, discoveries, nil)
	}
	add("swap-bard-cantrip", "Replace a cantrip", 1, cantrips, oldCantrips)
	add("swap-bard-spell", "Replace a prepared spell", 1, spells, oldSpells)
	if level > MagicalDiscoveriesLevel {
		add("swap-discovery", "Replace a discovery", 1, discoveries, b.Features.Discoveries)
	}
	return groups
}

// bindBardStep uses the existing skill and spell validators on a detached
// build. The whole set must be legal before the HP die can be rolled.
func bindBardStep(b *Build, from int, entries []string) error {
	b.casterStep = nil
	if from < 1 || from >= 20 || !completeBardRow(b, from) {
		return fmt.Errorf("complete the current Bard level's skills, subclass and spells before advancing")
	}
	level := from + 1
	next := cloneWarlockBuild(b)
	held := &next.Casting.SpellCohort.Spells
	// At 20 both Power Words move outside the prepared count.
	always := bardAlwaysPrepared(b, level)
	*held = slices.DeleteFunc(*held, func(id string) bool { return slices.Contains(always, id) })
	groups := bardLevelChoices(b, level)
	uses := map[string]int{}
	var choices []string
	for _, entry := range entries {
		verb, rest, ok := strings.Cut(entry, "/")
		i := slices.IndexFunc(groups, func(g CasterLevelChoice) bool { return g.Verb == verb })
		if !ok || i < 0 {
			return fmt.Errorf("choose only options offered for Bard level %d", level)
		}
		group := groups[i]
		parts := strings.Split(rest, "/")
		switch verb {
		case "expertise":
			if err := ChooseBardExpertise(next, level, parts); err != nil {
				return err
			}
			uses[verb] += len(parts)
		case CollegeOfLore:
			next.Features.Subclass = CollegeOfLore
			if _, err := ChooseLoreBonusSkills(next, level, parts); err != nil {
				return err
			}
			uses[verb] += len(parts)
		default:
			if len(group.Replace) > 0 && (len(parts) != 2 || !slices.Contains(group.Replace, parts[0])) {
				return fmt.Errorf("replace a spell from the prior Bard level")
			}
			if !slices.Contains(group.Options, parts[len(parts)-1]) {
				return fmt.Errorf("choose an eligible spell for %s", group.Label)
			}
			updated, _, err := ApplyBardChoice(next, level, entry)
			if err != nil {
				return err
			}
			next = updated
			uses[verb]++
		}
		if uses[verb] > group.Count {
			return fmt.Errorf("too many choices for %s", group.Label)
		}
		separator := ", "
		if len(group.Replace) > 0 {
			separator = " → "
		}
		choices = append(choices, group.Label+" — "+strings.Join(parts, separator))
	}
	for _, g := range groups {
		if len(g.Replace) == 0 && uses[g.Verb] != g.Count {
			return fmt.Errorf("choose %d for %s at Bard level %d (%s)", g.Count, g.Label, level, g.Verb)
		}
	}
	if !completeBardRow(next, level) {
		return fmt.Errorf("complete all Bard level %d choices", level)
	}
	step := &casterStep{from: from, after: next, sources: bardRowSources(level)}
	for _, id := range bardRowFeatures[level] {
		choices = append(choices, strings.ReplaceAll(id, "-", " "))
	}
	lore, _ := classSubclass("bard")
	if level == subclassLevel {
		step.sources = append(step.sources, lore.SourceID())
	}
	for _, feature := range lore.Features {
		if feature.Level == level {
			step.sources = append(step.sources, lore.FeatureSourceID(feature.ID))
			choices = append(choices, feature.Name)
		}
	}
	if level == WordsOfCreationLevel {
		choices = append(choices, "Power Word Heal and Power Word Kill always prepared")
	}
	if slices.Contains(asiLevels("bard"), level) || level == 19 {
		choices = append(choices, chooseFeatAfter)
	}
	before, after := FullCasterSlots(from), FullCasterSlots(level)
	for i, count := range after {
		if count > before[i] {
			choices = append(choices, fmt.Sprintf("Level %d spell slots %d → %d", i+1, before[i], count))
		}
	}
	step.summary = fmt.Sprintf("Bard level %d requires %d XP. Bardic Inspiration d%d, %d cantrips, %d prepared spells.", level, clericLevelXP[level], BardicInspirationDie(level), BardCantrips(level), BardPreparedCount(level))
	if len(choices) > 0 {
		step.summary += " " + strings.Join(choices, ". ") + "."
	}
	b.casterStep = step
	return nil
}

func bardRowSources(level int) []string {
	ids := []string{fmt.Sprintf("%slevel/bard/%d", subclassCatalogue, level)}
	for _, id := range bardRowFeatures[level] {
		ids = append(ids, subclassCatalogue+"feature/bard/"+id)
	}
	return ids
}

// CasterSummary describes the choices already validated for this preview.
func (b *Build) CasterSummary() string {
	if b.casterStep == nil {
		return ""
	}
	return b.casterStep.summary
}
