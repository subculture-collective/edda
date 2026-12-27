package srd521

import (
	"fmt"
	"slices"
)

// validWizardEntryChoices checks the record a later-class Wizard carries at
// the Wizard level it is about to reach. Each Wizard level after the first
// adds exactly two book spells; an Evoker's level-three Savant pair is an
// additional, separately recorded grant.
func validWizardEntryChoices(b *Build, level int) bool {
	if b == nil || b.Multiclass == nil {
		return false
	}
	entry := b.Multiclass.Enter
	if level < 1 || level > subclassLevel || entry.WizardSpellbook == nil {
		return false
	}
	if level < subclassLevel && entry.WizardSubclass != "" {
		return false
	}
	if level == subclassLevel && (entry.WizardSubclass != Evoker || len(entry.WizardSpellbook.Savant) != savantSpells) {
		return false
	}
	if level < scholarLevelMin && entry.WizardScholar != "" {
		return false
	}
	if level >= scholarLevelMin && (!slices.Contains(ScholarSkills, entry.WizardScholar) || !slices.Contains(b.Skills, entry.WizardScholar)) {
		return false
	}
	if err := validateWizardSpellbook(level, entry.WizardSubclass, entry.WizardSpellbook); err != nil {
		return false
	}
	wantBook := InitialBookSize + 2*(level-1) + len(entry.WizardSpellbook.Savant)
	if len(entry.WizardSpellbook.Book) != wantBook || len(entry.WizardSpellbook.Prepared) != WizardPreparedCount(level) {
		return false
	}
	// A trusted fixture lists the prior row first, then its two ordinary
	// additions and any Savant grant. A combined slot never qualifies a spell.
	book := entry.WizardSpellbook
	if _, err := InitialSpellbook(book.Cantrips, book.Book[:InitialBookSize]); err != nil {
		return false
	}
	for row := 2; row <= level; row++ {
		start := InitialBookSize + 2*(row-2)
		previous := book.Book[:start]
		if !validWizardGain(previous, book.Book[start:start+2], row) {
			return false
		}
		for _, id := range book.Prepared[:WizardPreparedCount(row-1)] {
			if !slices.Contains(previous, id) {
				return false
			}
		}
	}
	return slices.Equal(book.Book[wantBook-len(book.Savant):], book.Savant)
}

func wizardEntryChoiceError(level int) error {
	return fmt.Errorf("choose the %d cantrips, %d book spells and %d prepared spells required for Wizard level %d", WizardCantripCount(level), InitialBookSize+2*(level-1), WizardPreparedCount(level), level)
}

func projectWizardMulticlassScholar(sheet *CharacterSheet, entry MulticlassEntry, level int) {
	if level < scholarLevelMin || entry.WizardScholar == "" {
		return
	}
	ability := skillAbilities[entry.WizardScholar]
	modifier := sheet.Abilities[ability].Modifier.Value
	sheet.Skills[entry.WizardScholar] = derived(term(ability, modifier, "character/ability-modifiers"), term("Proficiency Bonus", sheet.Proficiency.Value, "character/proficiency"), term("Scholar Expertise", sheet.Proficiency.Value, scholarSource))
}

func projectWizardMulticlassSubclass(sheet *CharacterSheet, entry MulticlassEntry, level int) {
	if entry.WizardSubclass != Evoker || level < subclassLevel {
		return
	}
	subclass, ok := classSubclass("wizard")
	if !ok {
		return
	}
	sheet.Capabilities = append(sheet.Capabilities, Capability{subclass.ID, subclass.Name, subclass.SourceID(), false})
	for _, feature := range subclass.FeaturesAt(level) {
		if feature.ID == "potent-cantrip" {
			sheet.Capabilities = append(sheet.Capabilities,
				Capability{EvokerPotentAttack, "Potent Cantrip (failed attack only)", EvokerPotentAttackSource, true},
				Capability{EvokerPotentSave, "Potent Cantrip (successful save against a cantrip)", EvokerPotentAttackSource, true})
		}
		sheet.Capabilities = append(sheet.Capabilities, Capability{feature.ID, feature.Name, subclass.FeatureSourceID(feature.ID), false})
	}
}
