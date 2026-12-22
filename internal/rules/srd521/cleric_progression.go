package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// clericRowFeatures are the class-table features that first become available
// on a row. Subclass features are recorded from the Life Domain table below.
var clericRowFeatures = [21][]string{
	2:  {"channel-divinity"},
	3:  {"cleric-subclass"},
	4:  {"ability-score-improvement"},
	5:  {"sear-undead"},
	7:  {"blessed-strikes"},
	8:  {"ability-score-improvement"},
	10: {"divine-intervention"},
	12: {"ability-score-improvement"},
	14: {"improved-blessed-strikes"},
	16: {"ability-score-improvement"},
	19: {"epic-boon"},
	20: {"greater-divine-intervention"},
}

func supportedClericLevel(level int) bool { return level >= 2 && level <= 20 }

func completeClericRow(b *Build, level int) bool {
	if !isClericCaster(b) || level < 1 || level > 20 || b.Multiclass != nil || b.Monk != nil ||
		b.CreationChoices != nil || b.FeatSelection != nil || b.Bard != nil || b.Barbarian != nil {
		return false
	}
	f := b.Features
	if !f.Entitled || f.Profile != FeatureFixtureProfile || validateClericFields(b, level) != nil ||
		validateClericCasting(b, level) != nil || f.DivineOrder == "" || (level < subclassLevel && f.Subclass != "") ||
		(level >= subclassLevel && f.Subclass != LifeDomain) ||
		(level < DivineStrikeLevel && f.BlessedStrikes != "") ||
		(level >= DivineStrikeLevel && f.BlessedStrikes != BlessedStrikesDivine && f.BlessedStrikes != "potent-spellcasting") {
		return false
	}
	cantrips, prepared := clericHeld(b.Casting.SpellCohort.Spells, clericAlwaysPrepared(b, level))
	return cantrips == ClericCantrips(level)+clericExtraCantrips(b) && prepared == ClericPreparedCount(level)
}

func projectClericProgression(sheet *CharacterSheet, b *Build, level, xp int) {
	for _, l := range asiLevels("cleric") {
		if level >= l {
			sheet.Capabilities = append(sheet.Capabilities, Capability{fmt.Sprintf("ability-score-improvement-%d", l), fmt.Sprintf("Ability Score Improvement or qualified feat (Cleric %d)", l), subclassCatalogue + "feature/cleric/ability-score-improvement", false})
		}
	}
	if level >= 19 {
		sheet.Capabilities = append(sheet.Capabilities, Capability{"epic-boon", "Epic Boon or qualified feat", subclassCatalogue + "feature/cleric/epic-boon", false})
	}
	if level >= 20 {
		sheet.Capabilities = append(sheet.Capabilities, Capability{"greater-divine-intervention", "Greater Divine Intervention (casting Wish isn't playable yet)", subclassCatalogue + "feature/cleric/greater-divine-intervention", false})
	}
	if supportedClericLevel(level+1) && xp >= clericLevelXP[level+1] && completeClericRow(b, level) {
		sheet.ClericLevelChoices = clericLevelChoices(b, level+1)
	}
}

func clericLevelChoices(b *Build, level int) []CasterLevelChoice {
	var groups []CasterLevelChoice
	add := func(verb, label string, count int, options, replace []string) {
		if count == 0 || (len(replace) > 0 && len(options) == 0) {
			return
		}
		slices.Sort(options)
		groups = append(groups, CasterLevelChoice{verb, label, count, slices.Compact(options), replace})
	}
	if level == subclassLevel {
		add("subclass", "Subclass", 1, []string{LifeDomain}, nil)
	}
	if level == DivineStrikeLevel {
		add("blessed-strikes", "Blessed Strikes", 1, []string{BlessedStrikesDivine, "potent-spellcasting"}, nil)
	}
	// The Life Domain choice is made in this same transition. Its spells are
	// already outside the normal prepared count while the rest of the row is
	// selected.
	always := LifeDomainSpells(level)
	held := b.Casting.SpellCohort.Spells
	var cantrips, spells, oldCantrips []string
	for _, id := range held {
		if slices.Contains(always, id) {
			continue
		}
		listed, ok := ClericListSpell(id)
		if !ok {
			continue
		}
		if listed.Level == 0 {
			oldCantrips = append(oldCantrips, id)
		}
	}
	for _, spell := range cohortSpellContracts() {
		id := spell.ID
		if slices.Contains(held, id) || slices.Contains(always, id) {
			continue
		}
		listed, ok := ClericListSpell(id)
		if !ok || (id == DispelMagicLow && level != 5) || clericChoosable(id, level, always, listed.Level == 0) != nil {
			continue
		}
		if listed.Level == 0 {
			cantrips = append(cantrips, id)
		} else {
			spells = append(spells, id)
		}
	}
	heldCantrips, heldSpells := clericHeld(held, always)
	add("learn-cantrip", "New cantrip", ClericCantrips(level)+clericExtraCantrips(b)-heldCantrips, cantrips, nil)
	add("learn-spell", "New prepared spell", ClericPreparedCount(level)-heldSpells, spells, nil)
	add("swap-cantrip", "Replace a cantrip", 1, cantrips, oldCantrips)
	return groups
}

func bindClericStep(b *Build, from int, entries []string) error {
	b.casterStep = nil
	level := from + 1
	if !supportedClericLevel(level) {
		return fmt.Errorf("this fixture cannot advance to Cleric level %d", level)
	}
	if !completeClericRow(b, from) {
		return fmt.Errorf("complete Divine Order, spells and any subclass or Blessed Strikes choices for the current Cleric level before advancing")
	}
	next := cloneWarlockBuild(b)
	// Domain spells entering at 3, 5, 7 and 9 leave the normal prepared count.
	always := LifeDomainSpells(level)
	next.Casting.SpellCohort.Spells = slices.DeleteFunc(next.Casting.SpellCohort.Spells, func(id string) bool { return slices.Contains(always, id) })
	groups := clericLevelChoices(b, level)
	used := map[string]int{}
	var details []string
	for _, entry := range entries {
		verb, rest, ok := strings.Cut(entry, "/")
		i := slices.IndexFunc(groups, func(g CasterLevelChoice) bool { return g.Verb == verb })
		if !ok || i < 0 {
			return fmt.Errorf("choose only options offered for Cleric level %d", level)
		}
		group := groups[i]
		parts := strings.Split(rest, "/")
		if len(group.Replace) == 0 && len(parts) != 1 {
			return fmt.Errorf("choose one option for %s", group.Label)
		}
		if len(group.Replace) > 0 && (len(parts) != 2 || !slices.Contains(group.Replace, parts[0])) {
			return fmt.Errorf("replace a cantrip from the prior Cleric level")
		}
		if !slices.Contains(group.Options, parts[len(parts)-1]) {
			return fmt.Errorf("choose an eligible option for %s", group.Label)
		}
		switch verb {
		case "subclass":
			next.Features.Subclass = LifeDomain
		case "blessed-strikes":
			next.Features.BlessedStrikes = rest
		default:
			updated, _, err := ApplyClericChoice(next, level, entry)
			if err != nil {
				return err
			}
			next = updated
		}
		used[verb]++
		if used[verb] > group.Count {
			return fmt.Errorf("too many choices for %s", group.Label)
		}
		details = append(details, group.Label+" — "+strings.ReplaceAll(strings.Join(parts, " → "), "-", " "))
	}
	for _, group := range groups {
		if len(group.Replace) == 0 && used[group.Verb] != group.Count {
			return fmt.Errorf("choose %d for %s at Cleric level %d (%s)", group.Count, group.Label, level, group.Verb)
		}
	}
	if !completeClericRow(next, level) {
		return fmt.Errorf("complete all Cleric level %d choices", level)
	}
	step := &casterStep{from: from, after: next, sources: clericRowSources(level)}
	for _, id := range clericRowFeatures[level] {
		details = append(details, strings.ReplaceAll(id, "-", " "))
	}
	sub, _ := classSubclass("cleric")
	if level == subclassLevel {
		step.sources = append(step.sources, sub.SourceID())
	}
	if added := always[len(LifeDomainSpells(from)):]; len(added) > 0 {
		details = append(details, "Always prepared — "+strings.ReplaceAll(strings.Join(added, ", "), "-", " "))
	}
	for _, feature := range sub.Features {
		if feature.Level == level {
			step.sources = append(step.sources, sub.FeatureSourceID(feature.ID))
			details = append(details, feature.Name)
		}
	}
	if slices.Contains(asiLevels("cleric"), level) || level == 19 {
		details = append(details, chooseFeatAfter)
	}
	before, after := FullCasterSlots(from), FullCasterSlots(level)
	for i, count := range after {
		if count > before[i] {
			details = append(details, fmt.Sprintf("Level %d spell slots %d → %d", i+1, before[i], count))
		}
	}
	step.summary = fmt.Sprintf("Cleric level %d requires %d XP. %d cantrips, %d prepared spells, %d Channel Divinity uses.", level, clericLevelXP[level], ClericCantrips(level)+clericExtraCantrips(next), ClericPreparedCount(level), ClericChannelDivinityUses(level))
	if len(details) > 0 {
		step.summary += " " + strings.Join(details, ". ") + "."
	}
	b.casterStep = step
	return nil
}

func clericRowSources(level int) []string {
	ids := []string{fmt.Sprintf("%slevel/cleric/%d", subclassCatalogue, level)}
	for _, id := range clericRowFeatures[level] {
		ids = append(ids, subclassCatalogue+"feature/cleric/"+id)
	}
	return ids
}
