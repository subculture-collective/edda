package srd521

// Boon of Combat Prowess (SRD 5.2.1 PDF p. 88; adapted, see Attribution).
// The ability score increase is the feat's (feats.go). Peerless Aim: when the
// character misses with an attack roll, it may turn the miss into a hit. It
// then can't again until the start of its next turn.
//
// Edda asks once the attack has missed (a natural 1 is a miss too), as for any
// feature that acts on a failed roll: a weapon attack on the character's own
// turn in its failed roll window (roll_window.go), every other attack roll by
// holding the action (held_rolls.go). A hit it makes is an ordinary hit: the
// dice roll once, and only a Critical Hit the target's state forces doubles
// them. The use is saved on the encounter and returns when the player's own
// turn starts, so a round that ends without it does not give it back.
const (
	// FeatBoonOfCombatProwess is the boon's ID.
	FeatBoonOfCombatProwess = "boon-of-combat-prowess"

	prowessSource = prefix + "feats/boon-of-combat-prowess"
)

// PeerlessAimReason names why Peerless Aim can't be used, or "".
func PeerlessAimReason(sheet *CharacterSheet, spent bool) string {
	switch {
	case !HasFeat(sheet, FeatBoonOfCombatProwess):
		return "Peerless Aim needs the Boon of Combat Prowess."
	case spent:
		return "Peerless Aim is spent until the start of your next turn."
	}
	return ""
}
