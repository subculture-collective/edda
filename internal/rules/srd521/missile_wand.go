package srd521

import "errors"

const (
	MissileWandID     = "wand-of-magic-missiles"
	MissileWandSource = "srd-5.2.1:content/magic-items/" + MissileWandID
	MissileWandMax    = 7
)

// MissileWandReady checks the item channel, not spellbook entitlement.
// Remaining charges are checked only at confirmation so a preview cannot
// be used to probe an unidentified wand.
func MissileWandReady(item ItemFacts, level int) bool {
	return item.ID == MissileWandID && item.Instance != "" && item.Owned && item.Held && !item.Attuned && level >= 1 && level <= 3
}

// MissileExpenditure is server-only. The charge count, conservation roll and
// last-charge die never go into the player-facing inventory or history.
type MissileExpenditure struct {
	Charge    ChargeSpend `json:"charge"`
	Remaining int         `json:"remaining"`
	LastRoll  int         `json:"last_roll,omitempty"`
}

func (m MissileExpenditure) Destroyed() bool { return m.LastRoll == 1 }

func SpendMissileWand(sheet *CharacterSheet, item ItemFacts, level int, dice Dice) (MissileExpenditure, error) {
	if !MissileWandReady(item, level) || item.Charges == nil || *item.Charges < level || *item.Charges > MissileWandMax || dice == nil {
		return MissileExpenditure{}, errors.New("wand use unavailable")
	}
	spend, err := SpendCharges(sheet, level, dice)
	if err != nil {
		return MissileExpenditure{}, err
	}
	result := MissileExpenditure{Charge: spend, Remaining: *item.Charges - spend.Spent}
	if spend.Spent > 0 && result.Remaining == 0 {
		roll := dice.Intn(20)
		if roll < 0 || roll >= 20 {
			return MissileExpenditure{}, errors.New("invalid last-charge roll")
		}
		result.LastRoll = roll + 1
	}
	return result, nil
}
