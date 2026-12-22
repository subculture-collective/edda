package srd521

import "encoding/json"

// Meld into Stone (SRD 5.2.1 PDF p. 148). A ruling states the stone the caster
// touches, whether the caster fits it and what has happened to it; nothing
// about the stone is inferred.
const (
	MeldStoneSpell = "meld-into-stone"
	// MeldLeave steps out where the caster entered, which ends the spell, and
	// MeldExpelled resolves a ruled ruin of the stone.
	MeldLeave    = "leave"
	MeldExpelled = "expelled"

	MeldSeconds  = 8 * 3600
	MeldExitFeet = 5
	// MeldDice d6 of Force damage when the caster no longer fits the stone,
	// and MeldRuinDamage when it is destroyed or transmuted.
	MeldDice       = 6
	MeldRuinDamage = 50

	// MeldedKey holds the live merge in the caster's own stats.
	MeldedKey = "srd521_melded"

	StoneIntact     = "intact"
	StoneDamaged    = "damaged"
	StoneDestroyed  = "destroyed"
	StoneTransmuted = "transmuted"
)

// MeldChoice reports a choice that acts on a live merge: no slot or component.
func MeldChoice(choice string) bool { return choice == MeldLeave || choice == MeldExpelled }

// MeldedStone is the caster's live merge with one stone.
type MeldedStone struct {
	CastID     string `json:"cast_id"`
	LocationID string `json:"location_id"`
	StoneID    string `json:"stone_id"`
	Name       string `json:"name"`
	StartedAt  int    `json:"started_at"`
	ExpiresAt  int    `json:"expires_at"`
}

// DecodeMelded reads the merge saved in stats, live at now, or nil.
func DecodeMelded(stats []byte, now int) *MeldedStone {
	var stored struct {
		Melded *MeldedStone `json:"srd521_melded"`
	}
	if json.Unmarshal(stats, &stored) != nil || stored.Melded == nil || stored.Melded.StartedAt > now || stored.Melded.ExpiresAt <= now {
		return nil
	}
	return stored.Melded
}

// StoneAdmits reports whether a stone can be entered: minor damage is harmless.
func StoneAdmits(state string, fits bool) bool {
	return fits && (state == StoneIntact || state == StoneDamaged)
}

// StoneExpulsion is what a stone's state does to a creature merged in it: d6s
// of Force damage for a stone it no longer fits, a flat amount for one
// destroyed or transmuted, and nothing while it still holds the creature.
func StoneExpulsion(state string, fits bool) (dice, flat int) {
	switch {
	case state == StoneDestroyed || state == StoneTransmuted:
		return 0, MeldRuinDamage
	case !fits:
		return MeldDice, 0
	}
	return 0, 0
}
