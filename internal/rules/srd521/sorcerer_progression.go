package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Adapted from the Sorcerer table in SRD 5.2.1 pp. 64–70. Draconic
// features have their own source identities on the subclass.
var sorcererRowFeatures = [21][]string{
	2:  {"font-of-magic", "metamagic"},
	3:  {"sorcerer-subclass"},
	4:  {"ability-score-improvement"},
	5:  {"sorcerous-restoration"},
	7:  {"sorcery-incarnate"},
	8:  {"ability-score-improvement"},
	10: {"metamagic"},
	12: {"ability-score-improvement"},
	16: {"ability-score-improvement"},
	17: {"metamagic"},
	19: {"epic-boon"},
	20: {"arcane-apotheosis"},
}

// Dragon Companion still has its own casting requirements. Later rows start with their own isolated prior state.
func supportedSorcererLevel(level int) bool {
	return level >= 2 && level <= 20 && level != 18
}

func completeSorcererRow(b *Build, level int) bool {
	if !isSorcererCaster(b) || level < 1 || level > 20 || b.Multiclass != nil ||
		b.Monk != nil || b.CreationChoices != nil || b.FeatSelection != nil || b.Bard != nil || b.Barbarian != nil {
		return false
	}
	f := b.Features
	if !f.Entitled || f.Profile != FeatureFixtureProfile || validateSorcererFeatures(level, f) != nil || validateArcaneCasting(b, level) != nil ||
		len(f.Metamagic) != MetamagicKnown(level) || (f.ElementalAffinity != "") != (level >= elementalAffinityLevelMin) ||
		f.DraconicHP != (level >= subclassLevel) || (level < subclassLevel && f.Subclass != "") || (level >= subclassLevel && f.Subclass != DraconicSorcery) {
		return false
	}
	cantrips, prepared := sorcererHeld(b.Casting.SpellCohort.Spells, sorcererAlwaysPrepared(b, level))
	return cantrips == sorcererCantrips(level) && prepared == SorcererPreparedCount(level)
}

const sorcererTraining = "sorcerer-first-class-training"

func projectSorcererProgression(sheet *CharacterSheet, b *Build, level, xp int) {
	if b.Features.SorcererTraining {
		sheet.Capabilities = append(sheet.Capabilities, Capability{sorcererTraining, "Simple weapons", prefix + "sorcerer/core-traits", false})
	}
	for _, l := range asiLevels("sorcerer") {
		if level >= l {
			sheet.Capabilities = append(sheet.Capabilities, Capability{fmt.Sprintf("ability-score-improvement-%d", l), fmt.Sprintf("Ability Score Improvement or qualified feat (Sorcerer %d)", l), subclassCatalogue + "feature/sorcerer/ability-score-improvement", false})
		}
	}
	if level >= 19 {
		sheet.Capabilities = append(sheet.Capabilities, Capability{"epic-boon", "Epic Boon or qualified feat", subclassCatalogue + "feature/sorcerer/epic-boon", false})
	}
	if b.Advancement == nil && supportedSorcererLevel(level+1) && xp >= clericLevelXP[level+1] && completeSorcererRow(b, level) {
		sheet.SorcererLevelChoices = sorcererLevelChoices(b, level+1)
	}
}

func sorcererLevelChoices(b *Build, level int) []CasterLevelChoice {
	var groups []CasterLevelChoice
	add := func(verb, label string, count int, options, replace []string) {
		if count > 0 && (replace == nil || (len(replace) > 0 && len(options) > 0)) {
			groups = append(groups, CasterLevelChoice{verb, label, count, options, replace})
		}
	}
	if level == subclassLevel {
		add("subclass", "Sorcerer subclass", 1, []string{DraconicSorcery}, nil)
		b = cloneWarlockBuild(b)
		b.Features.Subclass = DraconicSorcery
	}
	held := b.Casting.SpellCohort.Spells
	always := sorcererAlwaysPrepared(b, level)
	var cantrips, spells, oldCantrips, oldSpells []string
	for _, id := range held {
		if slices.Contains(always, id) {
			continue
		}
		if listed, _ := SorcererListSpell(id); listed.Level == 0 {
			oldCantrips = append(oldCantrips, id)
		} else {
			oldSpells = append(oldSpells, id)
		}
	}
	for _, spell := range append(cohortSpellContracts(), FlamingSphereContract()) {
		id := spell.ID
		listed, ok := SorcererListSpell(id)
		if !ok || slices.Contains(held, id) || sorcererChoosable(id, level, always, listed.Level == 0) != nil {
			continue
		}
		if listed.Level == 0 {
			cantrips = append(cantrips, id)
		} else {
			spells = append(spells, id)
		}
	}
	slices.Sort(cantrips)
	slices.Sort(spells)
	add("learn-sorcerer-cantrip", "New cantrip", sorcererCantrips(level)-len(oldCantrips), cantrips, nil)
	add("learn-sorcerer-spell", "New prepared spell", SorcererPreparedCount(level)-len(oldSpells), spells, nil)
	known := b.Features.Metamagic
	available := slices.DeleteFunc(slices.Clone(MetamagicOptions), func(id string) bool { return slices.Contains(known, id) })
	add(learnMetamagic, "New Metamagic option", MetamagicKnown(level)-len(known), available, nil)
	if level == elementalAffinityLevelMin {
		add("affinity", "Elemental Affinity", 1, ElementalAffinityTypes, nil)
	}
	if len(known) > 0 {
		add("swap-metamagic", "Replace a Metamagic option", 1, available, known)
	}
	add("swap-sorcerer-cantrip", "Replace a cantrip", 1, cantrips, oldCantrips)
	add("swap-sorcerer-spell", "Replace a prepared spell", 1, spells, oldSpells)
	return groups
}

func bindSorcererStep(b *Build, from int, entries []string) error {
	b.casterStep = nil
	level := from + 1
	if !supportedSorcererLevel(level) {
		return fmt.Errorf("this fixture cannot advance to Sorcerer level %d", level)
	}
	if b.Advancement != nil || !completeSorcererRow(b, from) {
		return fmt.Errorf("complete the current Sorcerer level's spells, Metamagic and subclass choices before advancing")
	}
	next := cloneWarlockBuild(b)
	// A spell that becomes always prepared vacates its ordinary place.
	if level == subclassLevel {
		// Bind the only supported subclass on the detached draft so the
		// preparation budget is independent of the order of submitted choices.
		next.Features.Subclass, next.Features.DraconicHP = DraconicSorcery, true
	}
	always := sorcererAlwaysPrepared(next, level)
	cohort := next.Casting.SpellCohort
	cohort.Spells = slices.DeleteFunc(cohort.Spells, func(id string) bool { return slices.Contains(always, id) })
	groups := sorcererLevelChoices(b, level)
	used := map[string]int{}
	var details []string
	for _, entry := range entries {
		verb, rest, ok := strings.Cut(entry, "/")
		i := slices.IndexFunc(groups, func(g CasterLevelChoice) bool { return g.Verb == verb })
		if !ok || i < 0 {
			return fmt.Errorf("choose only options offered for Sorcerer level %d", level)
		}
		group := groups[i]
		parts := strings.Split(rest, "/")
		selected := parts
		if len(group.Replace) > 0 {
			if len(parts) != 2 || !slices.Contains(group.Replace, parts[0]) {
				return fmt.Errorf("replace a choice from the prior Sorcerer level")
			}
			selected = parts[1:]
		}
		for _, id := range selected {
			if !slices.Contains(group.Options, id) {
				return fmt.Errorf("choose an eligible option for %s", group.Label)
			}
		}
		used[verb] += len(selected)
		if used[verb] > group.Count {
			return fmt.Errorf("too many choices for %s", group.Label)
		}
		switch verb {
		case "subclass": // Bound above and required exactly once below.
		case "affinity":
			next.Features.ElementalAffinity = rest
		case "swap-metamagic":
			if err := ReplaceMetamagic(next, level, parts[0], parts[1]); err != nil {
				return err
			}
		default:
			updated, _, err := ApplySorcererChoice(next, level, entry)
			if err != nil {
				return err
			}
			next = updated
		}
		details = append(details, group.Label+" — "+strings.ReplaceAll(rest, "/", ", "))
	}
	for _, g := range groups {
		if len(g.Replace) == 0 && used[g.Verb] != g.Count {
			return fmt.Errorf("choose %d for %s at Sorcerer level %d (%s)", g.Count, g.Label, level, g.Verb)
		}
	}
	if !completeSorcererRow(next, level) {
		return fmt.Errorf("complete all Sorcerer level %d choices", level)
	}
	step := &casterStep{from: from, after: next, sources: []string{fmt.Sprintf("%slevel/sorcerer/%d", subclassCatalogue, level)}}
	for _, id := range sorcererRowFeatures[level] {
		step.sources = append(step.sources, subclassCatalogue+"feature/sorcerer/"+id)
		details = append(details, strings.ReplaceAll(id, "-", " "))
	}
	if next.Features.DraconicHP {
		sub, _ := classSubclass("sorcerer")
		if level == subclassLevel {
			details = append(details, "Draconic Resilience adds 3 maximum HP")
		} else {
			step.sources = append(step.sources, sub.FeatureSourceID("draconic-resilience"))
			details = append(details, "Draconic Resilience adds 1 extra maximum HP")
		}
		for _, feature := range sub.Features {
			if feature.Level == level {
				step.sources = append(step.sources, sub.FeatureSourceID(feature.ID))
				details = append(details, feature.Name)
			}
		}
		for _, id := range always {
			if !slices.Contains(sorcererAlwaysPrepared(b, from), id) {
				details = append(details, id+" becomes always prepared")
			}
		}
	}
	if slices.Contains(asiLevels("sorcerer"), level) || level == 19 {
		details = append(details, "Select a feat on the separate feat fixture")
	}
	before := FullCasterSlots(from)
	for i, count := range FullCasterSlots(level) {
		if count > before[i] {
			details = append(details, fmt.Sprintf("Level %d spell slots %d → %d", i+1, before[i], count))
		}
	}
	step.summary = fmt.Sprintf("Sorcerer level %d requires %d XP. %d Sorcery Points, %d cantrips, %d prepared spells. %s.", level, clericLevelXP[level], SorceryPoints(level), sorcererCantrips(level), SorcererPreparedCount(level), strings.Join(details, ". "))
	b.casterStep = step
	return nil
}
