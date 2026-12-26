package srd521

import "strings"

// Petrified (SRD 5.2.1 Rules Glossary PDF p. 186; adapted, see Attribution).
// The creature and its nonmagical gear turn to an inanimate substance. It is
// Incapacitated, its Speed is 0, attacks against it have Advantage, it fails
// Strength and Dexterity saves, it has Resistance to all damage and it is
// immune to the Poisoned condition. Conditions.Effects, ConditionAttack and
// ResolveInstanceApply apply those; the weight, gear and aging rules have no
// Edda state.

// PetrifiedResistances are the Resistances a Petrified creature has: one source
// for each damage type, tied to its Petrified instance. Damage is still halved
// once, however many sources apply. A creature that is not Petrified has none.
func PetrifiedResistances(c Conditions) []ResistanceSource {
	for _, i := range c.Instances {
		if i.Condition != ConditionPetrified || i.Quelled {
			continue
		}
		var out []ResistanceSource
		for _, t := range strings.Fields(damageTypeNames) {
			out = append(out, ResistanceSource{ID: "petrified:" + i.ID + ":" + t, DamageType: t, Name: "Petrified", Origin: prefix + "rules-glossary/petrified", Ends: "when the Petrified condition ends"})
		}
		return out
	}
	return nil
}
