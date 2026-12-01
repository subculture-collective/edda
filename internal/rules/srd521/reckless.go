package srd521

// Reckless Attack (SRD 5.2.1 PDF p. 29; adapted, see Attribution). When the
// isolated Barbarian makes its first attack roll on its turn, it can decide
// to attack recklessly: until the start of its next turn its attack rolls
// using Strength have Advantage, and attack rolls against it have Advantage.
// Edda offers the choice as the Unarmed Strike's UnarmedRecklessDamage.
const (
	// UnarmedRecklessDamage is the damage option declared as a Reckless Attack.
	UnarmedRecklessDamage = "damage-reckless"
	// RecklessAdvantage labels the Advantage of the Barbarian's own attacks,
	// and RecklessTarget that of attacks against it.
	RecklessAdvantage = "Reckless Attack"
	RecklessTarget    = "target is attacking recklessly"
	// RecklessSource is the feature's source.
	RecklessSource = prefix + "barbarian/reckless-attack"
)

// RecklessReason names why the sheet can't attack recklessly now, or "".
// attackRolled says the player already made an attack roll this turn.
func RecklessReason(sheet *CharacterSheet, attackRolled bool) string {
	switch {
	case !HasFeature(sheet, FeatureRecklessAttack):
		return "Reckless Attack requires the isolated class feature Barbarian."
	case attackRolled:
		return "Decide on Reckless Attack with your first attack roll this turn."
	}
	return ""
}
