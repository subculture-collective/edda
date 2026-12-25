package srd521

import "fmt"

// Shield (SRD 5.2.1 PDF p. 161; adapted, see Attribution) is a level 1
// Abjuration Reaction, Verbal and Somatic, taken when a creature's attack roll
// hits the caster or Magic Missile targets it: until the start of the caster's
// next turn it has +5 Armor Class, including against the triggering attack,
// and takes no damage from Magic Missile. Edda offers it in the encounter's
// pending-hit window, where a foe's hit waits before any damage, and while a foe is
// casting Magic Missile at the caster (foe_missiles.go).
const (
	ShieldSpell = "shield"
	// ShieldArmorBonus is the Armor Class Shield adds.
	ShieldArmorBonus = 5
	// ShieldSource is the source of the bonus.
	ShieldSource = prefix + "spells/shield"
)

// reactionSpells are cast only as a Reaction, from the encounter's reaction
// window, by the Sorcerer and the Wizard.
var reactionSpells = []CohortSpell{
	{ID: ShieldSpell, Label: "Shield", Level: 1, Casting: CastingReaction, Somatic: true},
	{ID: CounterspellSpell, Label: "Counterspell", Level: 3, Casting: CastingReaction, RangeFeet: CounterspellRangeFeet, Somatic: true, NoVerbal: true},
}

// CounterspellSpell (PDF p. 120) is a level 3 Abjuration Reaction, Somatic
// only, taken when the caster sees a creature within 60 feet casting a spell
// with Verbal, Somatic or Material components. Edda offers it in the
// encounter's reaction window a roster foe's spell opens
// (docs/foe-roster.md).
const CounterspellSpell = "counterspell"

// ShieldReceipt is the public account of Shield's effect on the hit that
// triggered it.
type ShieldReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	// ArmorClassBefore and ArmorClassAfter are the Armor Class the attack total
	// met without and with the spell.
	ArmorClassBefore int `json:"armor_class_before"`
	ArmorClassAfter  int `json:"armor_class_after"`
	// OutcomeBefore and OutcomeAfter are the attack's outcome around the spell.
	OutcomeBefore string   `json:"outcome_before"`
	OutcomeAfter  string   `json:"outcome_after"`
	SourceIDs     []string `json:"source_ids"`
}

// ApplyShield adds Shield's +5 to the Armor Class a waiting hit met. A hit
// whose total is now below it becomes a miss with no damage, unless the d20 was
// a natural 20, which always hits. A miss is left alone.
func ApplyShield(attack *AttackReceipt, armorClass int) *ShieldReceipt {
	r := &ShieldReceipt{RulesVersion: "srd-5.2.1", Kind: ShieldSpell, ArmorClassBefore: armorClass, ArmorClassAfter: armorClass + ShieldArmorBonus, OutcomeBefore: attack.Outcome, SourceIDs: []string{ShieldSource}}
	if attack.Outcome != "miss" && attack.Die != 20 && attack.Total < r.ArmorClassAfter {
		attack.Outcome, attack.Damage = "miss", 0
	}
	r.OutcomeAfter = attack.Outcome
	attack.Shield = r
	attack.SourceIDs = append(attack.SourceIDs, ShieldSource)
	return r
}

// Note words the effect for the turn's narrative; a nil one says nothing.
func (s *ShieldReceipt) Note() string {
	if s == nil {
		return ""
	}
	note := fmt.Sprintf(" Shield: Armor Class %d to %d.", s.ArmorClassBefore, s.ArmorClassAfter)
	if s.OutcomeBefore != s.OutcomeAfter {
		note += " The attack misses."
	}
	return note
}
