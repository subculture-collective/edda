package srd521

import "slices"

// The mixed sheet carries capabilities from several classes. Only a
// confirmed Wizard book and its own Potent Cantrip grant qualify.
func potentWizard(sheet *CharacterSheet, id string) bool {
	if IsMulticlassFixture(sheet) {
		return sheet.Spellbook != nil && sheet.Spellcasting != nil && sheet.WizardLevel >= subclassLevel &&
			slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == id && c.SourceID == EvokerPotentAttackSource && c.Playable })
	}
	return fixtureClassLevel(sheet, "wizard") >= 3 && HasFeature(sheet, id)
}

const EvokerPotentAttack = "potent-cantrip-attack"
const EvokerPotentAttackSource = "srd-5.2.1:character/feature/wizard/evoker/potent-cantrip"

// EvokerPotentAttackEligible is the isolated, owning Wizard's failed attack
// clause only. It does not enable the separate successful-save clause.
func EvokerPotentAttackEligible(sheet *CharacterSheet, spell CohortSpell) bool {
	attack, ok := AttackSpellByID(spell.ID)
	return ok && spell.Level == 0 && attack.Sides > 0 && attack.Type != "" && potentWizard(sheet, EvokerPotentAttack)
}

// EvokerPotentSave is the separately qualified ability to deal half damage
// after a successful save against Acid Splash's already executable area.
const EvokerPotentSave = "potent-cantrip-save"

func EvokerPotentSaveEligible(sheet *CharacterSheet, spell CohortSpell) bool {
	return spell.ID == AcidSplashSpell && spell.Level == 0 && potentWizard(sheet, EvokerPotentSave)
}
