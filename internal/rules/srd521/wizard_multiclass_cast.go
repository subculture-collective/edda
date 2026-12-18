package srd521

import (
	"fmt"
	"slices"
)

// This isolated casting path has one spellcasting class. The saved book
// contains the proposed row, so it grants no spell until that row commits.
// Mixed caster slot pools remain outside this entitlement.
func validWizardMulticlassCasting(b *Build, level int) bool {
	m := b.Multiclass
	if b.Casting == nil || b.Casting.SpellCohort == nil || m.Enter.Class != "wizard" || m.Enter.WizardSpellbook == nil ||
		len(m.Classes) < 1 || len(m.Classes) > 2 || m.Classes[0].Class != "fighter" || (len(m.Classes) == 2 && m.Classes[1].Class != "wizard") {
		return false
	}
	own := level - m.Classes[0].Level
	if own < 0 || own > 3 || len(m.WizardSlotsSpent) > 9 {
		return false
	}
	slots := FullCasterSlots(own)
	for i, n := range m.WizardSlotsSpent {
		if n < 0 || n > slots[i] {
			return false
		}
	}
	if b.Advancement == nil && b.Casting.Concentration != nil {
		return false
	}
	cast := wizardCastBuild(b)
	return validateArcaneCasting(&cast, max(1, own)) == nil
}

// wizardCastBuild borrows the validated Wizard's book for the existing
// arcane spell resolver. Its feature ledger is local to the cast. The
// original Fighter class, saves and total proficiency stay on the sheet.
func wizardCastBuild(b *Build) Build {
	cast := *b
	m := b.Multiclass
	cast.Class = "wizard"
	cast.Features = &FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true, Spellbook: m.Enter.WizardSpellbook, Subclass: m.Enter.WizardSubclass, SlotsSpent: slices.Clone(m.WizardSlotsSpent)}
	return cast
}

// BindWizardCasting selects the Wizard as the spell source on a private
// request build after projection has checked the multiclass entitlement.
func BindWizardCasting(b *Build, sheet *CharacterSheet) {
	if b.Multiclass != nil && b.Advancement != nil && IsMulticlassFixture(sheet) && sheet.Spellcasting != nil && sheet.Spellbook != nil && b.Multiclass.Enter.Class == "wizard" {
		*b = wizardCastBuild(b)
	}
}

func projectWizardMulticlassCasting(sheet *CharacterSheet, b *Build, level int) error {
	m := b.Multiclass
	for i, n := range m.WizardSlotsSpent {
		for j := range sheet.Resources {
			if sheet.Resources[j].ID == fmt.Sprintf("spell-slot-%d", i+1) {
				sheet.Resources[j].Current -= n
			}
		}
	}
	if b.Advancement == nil {
		return nil
	}
	own := level - m.Classes[0].Level
	cast := wizardCastBuild(b)
	sheet.WizardLevel = own
	sheet.Spellbook = newSheetSpellbook(own, cast.Features.Spellbook)
	return projectArcaneCasting(sheet, &cast, own)
}
