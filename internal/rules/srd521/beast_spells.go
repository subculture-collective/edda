package srd521

import "fmt"

// Beast Spells (SRD 5.2.1 PDF p. 43; adapted, see Attribution): from level 18
// the isolated Druid casts spells while it is in a Wild Shape form, except
// any spell with a Material component that has a cost or that the spell
// consumes. Nothing else changes: the cast still spends its slot, a Verbal,
// Somatic or priceless Material component still needs the caster's own voice,
// hand or Druidic Focus (the fixture's casting flags), and a spell's own
// targets and effects stand. Below level 18 a form casts nothing.
const (
	FeatureBeastSpells = "beast-spells"
	BeastSpellsLevel   = 18

	beastSpellsSource = prefix + "druid/beast-spells"
)

// BeastSpellsReason names why a Druid of this level can't cast entry while in
// a Wild Shape form, or "". The form's other limits are the caller's.
func BeastSpellsReason(level int, entry string) string {
	if level < BeastSpellsLevel {
		return "You can't cast spells while in a Wild Shape form."
	}
	spell, _, ok := ParseCohortEntry(entry)
	if !ok {
		return "Choose a spell you can cast."
	}
	if need := spell.ComponentNeed(); need.Costly || need.Consumed {
		return fmt.Sprintf("Beast Spells can't cast %s in a Wild Shape form: its Material component has a cost or is consumed.", spell.Label)
	}
	return ""
}

// WildShapeCastingNote tells a Druid of this level what a form allows.
func WildShapeCastingNote(level int) string {
	if level >= BeastSpellsLevel {
		return "Beast Spells: you can cast spells in the form, except any with a Material component that has a cost or that the spell consumes."
	}
	return "You can't cast spells."
}
