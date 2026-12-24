package srd521

import "slices"

// The Hide action (SRD 5.2.1 PDF p. 183; adapted, see Attribution): a creature
// that takes the Action and is Heavily Obscured or behind
// Three-Quarters or Total Cover, and out of every enemy's line of sight, makes
// a DC 15 Dexterity (Stealth) check. On a 15 or higher it has the Invisible
// condition, and its check total is the DC to find it. The condition ends
// when it makes a sound louder than a whisper, an enemy finds it, it makes an
// attack roll or it casts a spell with a Verbal component. A 14 or lower fails
// and changes nothing. Half Cover alone never allows it. Supreme Sneak owns its
// own attack exception (thief.go).
const (
	// HideDC is the Stealth check's Difficulty Class.
	HideDC = 15
	// HideSource is the trusted effect key of the Invisible condition Hide gives.
	HideSource = prefix + "rules-glossary/hide"
	// HideInstanceID names the instance on its holder, so Hide gives one.
	HideInstanceID = "hide"
)

// Why a Hidden creature stops being Hidden. A sound louder than a whisper and
// an enemy finding it are adjudicated events a caller reports; the attack roll
// and the Verbal spell are read from the confirmed action.
const (
	HideEndNoise  = "it made a sound louder than a whisper"
	HideEndFound  = "an enemy found it"
	HideEndAttack = "it made an attack roll"
	HideEndVerbal = "it cast a spell with a Verbal component"
)

// HideEndReasons are the four reasons Hide ends, in the source's order.
var HideEndReasons = []string{HideEndNoise, HideEndFound, HideEndAttack, HideEndVerbal}

// HideInstance is the Invisible condition a successful Hide gives.
func HideInstance() ConditionInstance {
	return ConditionInstance{ID: HideInstanceID, Condition: ConditionInvisible, Source: HideSource}
}

// HideSucceeds reports whether a Stealth total hides the creature: 15 or more.
func HideSucceeds(total int) bool { return total >= HideDC }

// HideScene is what the scene says about the hider: its Obscurement, the
// Cover it has from the enemy, whether the enemy has line of sight to it, and
// whether the enemy is Blinded. Unknown facts (a nil LineOfSight, an empty
// Cover) make Hide unavailable.
type HideScene struct {
	Obscurement  string
	Cover        string
	LineOfSight  *bool
	EnemyBlinded bool
}

// HideReason says why a creature can't Hide in scene, or "".
func HideReason(s HideScene) string {
	if s.LineOfSight == nil || !slices.Contains([]string{"none", "half", "three-quarters", "total"}, s.Cover) {
		return "Clarify the line of sight and cover before hiding."
	}
	heavy := s.Obscurement == ObscurementHeavy
	if !heavy && s.Cover != "three-quarters" && s.Cover != "total" {
		return "To Hide you must be Heavily Obscured or behind Three-Quarters or Total Cover; Half Cover is not enough."
	}
	// A Heavily Obscured area blocks sight, and so does Total Cover or a
	// blocked line; an enemy that can't see is Blinded to it.
	if !heavy && !s.EnemyBlinded && *s.LineOfSight && s.Cover != "total" {
		return "To Hide you must be out of every enemy's line of sight; an enemy can see you."
	}
	return ""
}

// SpellNeedsVerbal reports whether casting spell ends Hide: it has a Verbal
// component. A spell the sheet does not describe is treated as Verbal, so the
// condition ends rather than outlast an unknown cast.
func SpellNeedsVerbal(sheet *CharacterSheet, spell string) bool {
	// This exact follow-up dismisses an existing writing effect; it is
	// not a new spell or a spoken command.
	if spell == IllusoryScriptSpell+":"+ScriptDismiss {
		return false
	}
	// Nor does using a live story spell: a servant is commanded in thought.
	if _, choice, ok := ParseCohortEntry(spell); ok && StoryUse(choice) {
		return false
	}
	if sheet == nil || sheet.Spellcasting == nil {
		return true
	}
	for _, s := range sheet.Spellcasting.Spells {
		if s.ID == spell && len(s.Components) > 0 {
			return slices.Contains(s.Components, "verbal")
		}
	}
	return true
}
