package srd521

import (
	"fmt"
	"slices"
	"strings"
)

var wizardRowFeatures = [21][]string{
	1:  {"spellcasting", "ritual-adept", "arcane-recovery"},
	2:  {"scholar"},
	3:  {"wizard-subclass"},
	4:  {"ability-score-improvement"},
	5:  {"memorize-spell"},
	8:  {"ability-score-improvement"},
	12: {"ability-score-improvement"},
	16: {"ability-score-improvement"},
	18: {"spell-mastery"},
	19: {"epic-boon"},
	20: {"signature-spells"},
}

func supportedWizardLevel(level int) bool { return level >= 2 && level <= 20 }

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
		(level < scholarLevelMin && len(b.Expertise) != 0) || (level >= scholarLevelMin && !b.expertiseFits(len(b.Expertise), 1)) ||
		(level < subclassLevel && f.Subclass != "") || (level >= subclassLevel && f.Subclass != Evoker) {
		return false
	}
	s := f.Spellbook
	// The book may hold copied spells or, once rebuilt after a loss, fewer than
	// the class gave, and a Long Rest may prepare fewer than the maximum.
	if (level >= MasteryLevelMin) != (len(s.Mastery) == 2) || (level >= SignatureLevelMin) != (len(s.Signature) == 2) {
		return false
	}
	if level >= savantLevelMin && len(s.Savant) != evocationSavantCount(level) {
		return false
	}
	for _, id := range slices.Concat(s.Book, s.Unwritten, s.Remembered) {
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
			sheet.Capabilities = append(sheet.Capabilities, Capability{fmt.Sprintf("ability-score-improvement-%d", l), fmt.Sprintf("Ability Score Improvement or another feat (Wizard %d)", l), subclassCatalogue + "feature/wizard/ability-score-improvement", false})
		}
	}
	if level >= 19 {
		sheet.Capabilities = append(sheet.Capabilities, Capability{"epic-boon", "Epic Boon or another feat", subclassCatalogue + "feature/wizard/epic-boon", false})
	}
	if supportedWizardLevel(level+1) && xp >= clericLevelXP[level+1] && completeWizardRow(b, level) {
		sheet.WizardLevelChoices = wizardLevelChoices(b, level+1)
	}
}

func wizardLevelChoices(b *Build, level int) []CasterLevelChoice {
	s := b.Features.Spellbook
	highest := highestSlotLevel(level)
	var learn, prepare, cantrips, savant []string
	for _, spell := range WizardSpellList() {
		if spell.Level == 0 {
			if WizardCantripCount(level) > len(s.Cantrips) && !slices.Contains(s.Cantrips, spell.ID) {
				cantrips = append(cantrips, spell.ID)
			}
			continue
		}
		if spell.Level > highest {
			continue
		}
		if !s.known(spell.ID) {
			learn = append(learn, spell.ID)
		}
		// Spell Mastery and Signature Spells are prepared already.
		if !slices.Contains(s.Prepared, spell.ID) && !slices.Contains(s.Mastery, spell.ID) && !slices.Contains(s.Signature, spell.ID) {
			prepare = append(prepare, spell.ID)
		}
		if spell.School == "evocation" && !s.known(spell.ID) {
			savant = append(savant, spell.ID)
		}
	}
	groups := []CasterLevelChoice{{"learn-wizard-spell", "New Wizard spell", 2, learn, nil}}
	if n := min(WizardPreparedCount(level)-len(s.Prepared), preparable(b, level)); n > 0 {
		groups = append(groups, CasterLevelChoice{"prepare-wizard-spell", "New prepared spell", n, prepare, nil})
	}
	if level == scholarLevelMin {
		var skills []string
		for _, skill := range ScholarSkills {
			if slices.Contains(b.Skills, skill) && !b.expert(skill) {
				skills = append(skills, skill)
			}
		}
		if count := b.expertise(1, len(skills)); count > 0 {
			groups = append(groups, CasterLevelChoice{"scholar", "Scholar expertise", count, skills, nil})
		}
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
	if level == MasteryLevelMin {
		groups = append(groups,
			CasterLevelChoice{"mastery-level-1", "Spell Mastery level 1 spell", 1, unpreparedBookSpells(s, learn, 1, true), nil},
			CasterLevelChoice{"mastery-level-2", "Spell Mastery level 2 spell", 1, unpreparedBookSpells(s, learn, 2, true), nil})
	}
	if level == SignatureLevelMin {
		groups = append(groups, CasterLevelChoice{"signature-spell", "Signature Spell", 2, unpreparedBookSpells(s, learn, SignatureSpellLevel, false), nil})
	}
	return groups
}

// unpreparedBookSpells lists the book's spells of one level outside the
// prepared list: the Spell Mastery and Signature Spells choices, which stay
// prepared without counting. A book with too few also offers the spells this
// level can add to it.
func unpreparedBookSpells(s *WizardSpellbook, learn []string, spellLevel int, action bool) []string {
	fits := func(id string) bool {
		spell, _ := WizardListSpell(id)
		return spell.Level == spellLevel && (!action || spell.CastingTime == "action") && !slices.Contains(s.Prepared, id)
	}
	var out []string
	for _, id := range s.readable() {
		if fits(id) {
			out = append(out, id)
		}
	}
	if len(out) < 2 {
		for _, id := range learn {
			if fits(id) {
				out = append(out, id)
			}
		}
	}
	return out
}

// preparable is how many more spells a Wizard that reaches level can prepare:
// a rebuilt book, or one that is away, may hold fewer than the table allows.
func preparable(b *Build, level int) int {
	s := b.Features.Spellbook
	n := 2 + max(0, evocationSavantCount(level)-len(s.Savant))
	for _, id := range s.readable() {
		if !slices.Contains(s.alwaysPrepared(), id) {
			n++
		}
	}
	// Two of them become always prepared at these levels.
	if level == MasteryLevelMin || level == SignatureLevelMin {
		n -= 2
	}
	return n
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
		return fmt.Errorf("this character cannot advance to Wizard level %d", level)
	}
	if !completeWizardRow(b, from) {
		return fmt.Errorf("complete the current Wizard level's spellbook, Scholar and subclass choices before advancing")
	}
	groups := wizardLevelChoices(b, level)
	next := cloneWarlockBuild(b)
	used := map[string]int{}
	var learned, savant, prepares, signature []string
	var mastery [2]string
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
		case "mastery-level-1":
			mastery[0] = id
		case "mastery-level-2":
			mastery[1] = id
		case "signature-spell":
			signature = append(signature, id)
		}
		details = append(details, group.Label+" — "+strings.ReplaceAll(id, "-", " "))
	}
	for _, group := range groups {
		if used[group.Verb] != group.Count {
			return fmt.Errorf("choose %d for %s at Wizard level %d (%s)", group.Count, group.Label, level, group.Verb)
		}
	}
	book := next.Features.Spellbook
	if !validWizardGain(slices.Concat(book.Book, book.Unwritten, book.Remembered), learned, level) {
		return fmt.Errorf("choose two distinct new Wizard spells at an available spell level")
	}
	book.learn(learned...)
	if len(savant) > 0 {
		if err := ChooseEvocationSavant(next, level, savant); err != nil {
			return err
		}
	}
	for _, id := range prepares {
		if !slices.Contains(book.readable(), id) || slices.Contains(book.Prepared, id) {
			return fmt.Errorf("prepare a distinct spell from the Wizard's book")
		}
		book.Prepared = append(book.Prepared, id)
	}
	if level == MasteryLevelMin {
		if err := ChooseSpellMastery(next, level, mastery[0], mastery[1]); err != nil {
			return err
		}
	}
	if level == SignatureLevelMin {
		if err := ChooseSignatureSpells(next, level, signature); err != nil {
			return err
		}
	}
	if !completeWizardRow(next, level) {
		return fmt.Errorf("complete all Wizard level %d choices", level)
	}
	step := &casterStep{from: from, after: next, sources: wizardRowSources(level)}
	for _, id := range wizardRowFeatures[level] {
		details = append(details, strings.ReplaceAll(id, "-", " "))
	}
	sub, _ := classSubclass("wizard")
	if level == subclassLevel {
		step.sources = append(step.sources, sub.SourceID())
	}
	for _, feature := range sub.Features {
		if feature.Level == level {
			step.sources = append(step.sources, sub.FeatureSourceID(feature.ID))
			details = append(details, feature.Name)
		}
	}
	if slices.Contains(asiLevels("wizard"), level) || level == 19 {
		details = append(details, chooseFeatAfter)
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
	if level == MasteryLevelMin {
		ids = append(ids, subclassCatalogue+"choice/wizard/mastery-level-1", subclassCatalogue+"choice/wizard/mastery-level-2")
	}
	if level == SignatureLevelMin {
		ids = append(ids, subclassCatalogue+"choice/wizard/signature-spells")
	}
	return ids
}
