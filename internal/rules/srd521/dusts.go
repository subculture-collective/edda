package srd521

import "encoding/json"

// Dust of Disappearance and Dust of Sneezing and Choking (SRD 5.2.1 PDF p. 220). The
// second looks like the first, and Identify takes it for the first too.

// ChokingDC is the DC of the saves against Dust of Sneezing and Choking.
const ChokingDC = 15

// dust is a powder that is thrown into the air once.
func dust(power string, spell itemSpell) spellItem {
	item := carried(power, spell)
	item.dose = CastingAction
	return item
}

// FalseDust are the name and the record keys of a Dust of Sneezing and Choking that nobody
// has recognized: a Dust of Disappearance's.
func FalseDust() (string, map[string]any) {
	return "Dust of Disappearance", map[string]any{"srd521_id": dustVanishes, "srd521_item": itemIdentityPrefix + dustVanishes + "/variant/standard", FalsePotionKey: true}
}

// ChokingInTruth reports a Dust of Sneezing and Choking that passes for a Dust of
// Disappearance.
func ChokingInTruth(properties []byte) bool {
	var fields struct {
		False bool `json:"srd521_false_potion"`
	}
	item, ok := ReadMagicItem(properties)
	return ok && item.Family == dustVanishes && json.Unmarshal(properties, &fields) == nil && fields.False
}

// DustInvisibility is what a Dust of Disappearance leaves on a character for so many minutes.
func DustInvisibility(actionID string, now, minutes int) PotionEffect {
	return PotionEffect{ID: actionID, Potion: dustVanishes, Spell: InvisibilitySpell, StartedAt: now, ExpiresAt: now + minutes*60}
}

// DustInstance is what it leaves on a creature in a fight.
func DustInstance(actionID string, until int) ConditionInstance {
	return ConditionInstance{ID: dustVanishes + ":" + actionID, Condition: ConditionInvisible, Source: SourceID(dustVanishes), Until: until}
}

// Dusted reports the effect of a Dust of Disappearance, which nobody drinks.
func (e PotionEffect) Dusted() bool { return e.Potion == dustVanishes }
