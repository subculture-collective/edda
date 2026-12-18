package srd521

import (
	"fmt"
	"slices"
	"strings"
)

var wizardRowFeatures = [21][]string{
	1: {"spellcasting", "ritual-adept", "arcane-recovery"},
	2: {"scholar"},
	3: {"wizard-subclass"},
	4: {"ability-score-improvement"},
	5: {"memorize-spell"},
}

func supportedWizardLevel(level int) bool { return level >= 2 && level <= 5 }

// completeWizardRow accepts only a finished, single-class Wizard row. It is
// deliberately stricter than the saved spellbook validator: a progression
// preview must not use a partial row or a book with unearned spells.
func completeWizardRow(b *Build, level int) bool {
	if !isArcaneCaster(b) || b.Class != "wizard" || level < 1 || level > 20 || b.Multiclass != nil || b.Monk != nil ||
		b.CreationChoices != nil || b.FeatSelection != nil || b.Bard != nil || b.Barbarian != nil || b.Wizard != nil {
		return false
	}
	f := b.Features
	if !f.Entitled || f.Profile != FeatureFixtureProfile || validateArcaneCasting(b, level) != nil ||
		validateWizardSpellbook(level, f.Subclass, f.Spellbook) != nil || validateScholar(level, b) != nil ||
		(level < scholarLevelMin && len(b.Expertise) != 0) || (level >= scholarLevelMin && len(b.Expertise) != 1) ||
		(level < subclassLevel && f.Subclass != "") || (level >= subclassLevel && f.Subclass != Evoker) {
		return false
	}
	s := f.Spellbook
	// The regular two spells per Wizard level and earned Savant spells are the
	// minimum book contents. More are valid only when an earlier rule copied a
	// spell into the book; the saved book has no separate copy receipt.
	if len(s.Book) < InitialBookSize+2*(level-1)+len(s.Savant) || len(s.Prepared) != WizardPreparedCount(level) {
		return false
	}
	if level >= savantLevelMin && len(s.Savant) != evocationSavantCount(level) {
		return false
	}
	for _, id := range s.Book {
		spell, _ := WizardListSpell(id)
		if spell.Level > highestSlotLevel(level) {
			return false
		}
	}
	return true
}

func projectWizardProgression(sheet *CharacterSheet, b *Build, level, xp int) {
	for _, l := range asiLevels("wizard") {
		if level >= l {
			sheet.Capabilities = append(sheet.Capabilities, Capability{fmt.Sprintf("ability-score-improvement-%d", l), fmt.Sprintf("Ability Score Improvement or qualified feat (Wizard %d)", l), subclassCatalogue + "feature/wizard/ability-score-improvement", false})
		}
	}
	if b.Advancement == nil && supportedWizardLevel(level+1) && xp >= clericLevelXP[level+1] && completeWizardRow(b, level) {
		sheet.WizardLevelChoices = wizardLevelChoices(b, level+1)
	}
}

func wizardLevelChoices(b *Build, level int) []CasterLevelChoice {
	s := b.Features.Spellbook
	highest := highestSlotLevel(level)
	var learn, prepare, cantrips, savant []string
	for _, spell := range WizardSpellList() {
		if spell.Level == 0 {
			if level == 4 && !slices.Contains(s.Cantrips, spell.ID) {
				cantrips = append(cantrips, spell.ID)
			}
			continue
		}
		if spell.Level > highest {
			continue
		}
		if !slices.Contains(s.Book, spell.ID) {
			learn = append(learn, spell.ID)
		}
		if !slices.Contains(s.Prepared, spell.ID) {
			prepare = append(prepare, spell.ID)
		}
		if spell.School == "evocation" && !slices.Contains(s.Book, spell.ID) {
			savant = append(savant, spell.ID)
		}
	}
	groups := []CasterLevelChoice{{"learn-wizard-spell", "New Wizard spell", 2, learn, nil}}
	if n := WizardPreparedCount(level) - len(s.Prepared); n > 0 {
		groups = append(groups, CasterLevelChoice{"prepare-wizard-spell", "New prepared spell", n, prepare, nil})
	}
	if level == scholarLevelMin {
		var skills []string
		for _, skill := range ScholarSkills {
			if slices.Contains(b.Skills, skill) && !slices.Contains(b.Expertise, skill) {
				skills = append(skills, skill)
			}
		}
		groups = append(groups, CasterLevelChoice{"scholar", "Scholar expertise", 1, skills, nil})
	}
	if level == subclassLevel {
		groups = append(groups, CasterLevelChoice{"subclass", "Subclass", 1, []string{Evoker}, nil})
	}
	if n := evocationSavantCount(level) - len(s.Savant); n > 0 {
		groups = append(groups, CasterLevelChoice{"learn-savant", "Evocation Savant spell", n, savant, nil})
	}
	if n := WizardCantripCount(level) - len(s.Cantrips); n > 0 {
		groups = append(groups, CasterLevelChoice{"learn-wizard-cantrip", "New cantrip", n, cantrips, nil})
	}
	return groups
}

// validWizardGain checks the two free spells earned by one adjacent Wizard
// level. Other classes' slots and Savant additions never change this grant.
func validWizardGain(book, additions []string, level int) bool {
	if level < 2 || level > 20 || len(additions) != 2 || additions[0] == additions[1] {
		return false
	}
	for _, id := range additions {
		spell, ok := WizardListSpell(id)
		if !ok || spell.Level < 1 || spell.Level > highestSlotLevel(level) || slices.Contains(book, id) {
			return false
		}
	}
	return true
}

func bindWizardStep(b *Build, from int, entries []string) error {
	b.casterStep = nil
	level := from + 1
	if !supportedWizardLevel(level) {
		return fmt.Errorf("this fixture cannot advance to Wizard level %d", level)
	}
	if b.Advancement != nil || !completeWizardRow(b, from) {
		return fmt.Errorf("complete the current Wizard level's spellbook, Scholar and subclass choices before advancing")
	}
	groups := wizardLevelChoices(b, level)
	next := cloneWarlockBuild(b)
	used := map[string]int{}
	var learned, savant, prepares []string
	var details []string
	for _, entry := range entries {
		verb, id, ok := strings.Cut(entry, "/")
		i := slices.IndexFunc(groups, func(g CasterLevelChoice) bool { return g.Verb == verb })
		if !ok || i < 0 || id == "" || strings.Contains(id, "/") {
			return fmt.Errorf("choose only options offered for Wizard level %d", level)
		}
		group := groups[i]
		if !slices.Contains(group.Options, id) || used[verb] == group.Count {
			return fmt.Errorf("choose an eligible option for %s", group.Label)
		}
		used[verb]++
		s := next.Features.Spellbook
		switch verb {
		case "learn-wizard-spell":
			learned = append(learned, id)
		case "prepare-wizard-spell":
			prepares = append(prepares, id)
		case "learn-wizard-cantrip":
			s.Cantrips = append(s.Cantrips, id)
		case "scholar":
			next.Expertise = append(next.Expertise, id)
		case "subclass":
			next.Features.Subclass = Evoker
		case "learn-savant":
			savant = append(savant, id)
		}
		details = append(details, group.Label+" — "+strings.ReplaceAll(id, "-", " "))
	}
	for _, group := range groups {
		if used[group.Verb] != group.Count {
			return fmt.Errorf("choose %d for %s at Wizard level %d (%s)", group.Count, group.Label, level, group.Verb)
		}
	}
	book := next.Features.Spellbook
	if !validWizardGain(book.Book, learned, level) {
		return fmt.Errorf("choose two distinct new Wizard spells at an available spell level")
	}
	book.Book = append(book.Book, learned...)
	if len(savant) > 0 {
		if err := ChooseEvocationSavant(next, level, savant); err != nil {
			return err
		}
	}
	for _, id := range prepares {
		if !slices.Contains(book.Book, id) || slices.Contains(book.Prepared, id) {
			return fmt.Errorf("prepare a distinct spell from the Wizard's book")
		}
		book.Prepared = append(book.Prepared, id)
	}
	if !completeWizardRow(next, level) {
		return fmt.Errorf("complete all Wizard level %d choices", level)
	}
	step := &casterStep{from: from, after: next, sources: wizardRowSources(level)}
	for _, id := range wizardRowFeatures[level] {
		details = append(details, strings.ReplaceAll(id, "-", " "))
	}
	if level == subclassLevel {
		sub, _ := classSubclass("wizard")
		step.sources = append(step.sources, sub.SourceID())
		for _, feature := range sub.Features {
			if feature.Level == level {
				step.sources = append(step.sources, sub.FeatureSourceID(feature.ID))
				details = append(details, feature.Name)
			}
		}
	}
	if slices.Contains(asiLevels("wizard"), level) {
		details = append(details, "Select a feat on the separate feat fixture")
	}
	for i, count := range FullCasterSlots(level) {
		if count > FullCasterSlots(from)[i] {
			details = append(details, fmt.Sprintf("Level %d spell slots %d → %d", i+1, FullCasterSlots(from)[i], count))
		}
	}
	step.summary = fmt.Sprintf("Wizard level %d requires %d XP. %d cantrips, %d prepared spells.", level, clericLevelXP[level], WizardCantripCount(level), WizardPreparedCount(level))
	if len(details) > 0 {
		step.summary += " " + strings.Join(details, ". ") + "."
	}
	b.casterStep = step
	return nil
}

func wizardRowSources(level int) []string {
	ids := []string{fmt.Sprintf("%slevel/wizard/%d", subclassCatalogue, level)}
	for _, id := range wizardRowFeatures[level] {
		ids = append(ids, subclassCatalogue+"feature/wizard/"+id)
	}
	if level > 1 {
		ids = append(ids, subclassCatalogue+"choice/wizard/spellbook-level-gain", subclassCatalogue+"choice/wizard/prepared-spells")
	}
	if level == subclassLevel {
		ids = append(ids, subclassCatalogue+"choice/wizard/evoker/savant-initial")
	}
	if level > subclassLevel && highestSlotLevel(level) > highestSlotLevel(level-1) {
		ids = append(ids, subclassCatalogue+"choice/wizard/evoker/savant-new-slots")
	}
	return ids
}
