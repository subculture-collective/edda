package srd521

import "fmt"

// Passive Perception is 10 plus the Wisdom (Perception) check modifier, with
// +5 for Advantage and -5 for Disadvantage on those checks (SRD 5.2.1 PDF
// pp. 22 and 186; adapted, see Attribution). It is derived with the sheet and
// never stored.
const passivePerceptionSource = "rules-glossary/passive-perception"

// The effects a general source can have on Wisdom (Perception) checks.
const (
	PerceptionAdvantage    = "advantage"
	PerceptionDisadvantage = "disadvantage"
)

// PerceptionSource is an Advantage or Disadvantage that applies to the
// character's Wisdom (Perception) checks generally, supplied by its own
// qualified rules owner. A situational circumstance is not one: the
// adjudication that consumes the score applies it. No supported feature
// supplies one yet.
type PerceptionSource struct {
	Label    string
	SourceID string
	Effect   string
}

// PassivePerception is the derived score. Unavailable lists declared
// contributors the rules cannot apply; they stay out of the total.
type PassivePerception struct {
	Value
	Unavailable []string `json:"unavailable,omitempty"`
}

// ProjectPassivePerception derives the score from a projected Wisdom
// (Perception) check modifier. Advantage counts once and Disadvantage counts
// once however many sources there are, so one of each cancels. It rolls nothing.
func ProjectPassivePerception(perception Value, sources ...PerceptionSource) PassivePerception {
	terms := append([]Term{term("Passive Perception base", 10, passivePerceptionSource)}, perception.Derivation...)
	var result PassivePerception
	applied := map[string]bool{}
	for _, source := range sources {
		bonus, name := 5, "Advantage"
		switch source.Effect {
		case PerceptionAdvantage:
		case PerceptionDisadvantage:
			bonus, name = -5, "Disadvantage"
		default:
			result.Unavailable = append(result.Unavailable, fmt.Sprintf("%s: unsupported effect on Wisdom (Perception) checks", source.Label))
			continue
		}
		if applied[source.Effect] {
			continue
		}
		applied[source.Effect] = true
		terms = append(terms, Term{Label: fmt.Sprintf("%s on Wisdom (Perception) checks: %s", name, source.Label), Value: bonus, SourceID: source.SourceID})
	}
	result.Value = derived(terms...)
	return result
}
