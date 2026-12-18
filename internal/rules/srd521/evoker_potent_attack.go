package srd521

const EvokerPotentAttack = "potent-cantrip-attack"
const EvokerPotentAttackSource = "srd-5.2.1:character/feature/wizard/evoker/potent-cantrip"

// EvokerPotentAttackEligible is the isolated, owning Wizard's failed attack
// clause only. It does not enable the separate successful-save clause.
func EvokerPotentAttackEligible(sheet *CharacterSheet, spell CohortSpell) bool {
	attack, ok := AttackSpellByID(spell.ID)
	return ok && spell.Level == 0 && attack.Sides > 0 && attack.Type != "" && fixtureClassLevel(sheet, "wizard") >= 3 && HasFeature(sheet, EvokerPotentAttack)
}
