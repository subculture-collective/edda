package srd521

import "fmt"

// The stress of casting Wish (SRD 5.2.1 PDF p. 175; adapted). Duplicating
// another spell causes none. Any other use of Wish weakens its caster: until
// the caster finishes a Long Rest, each spell it casts deals it 1d10 Necrotic
// damage per level of that spell, which nothing can reduce or prevent; its
// Strength drops to 3, if it is not 3 or lower already, for 2d4 days, and each
// of those days spent resting with only light activity takes 2 days off the time
// left; and there is a 33 percent chance it can never cast Wish again.
//
// This is rules only. Edda resolves no Wish use other than a duplicated spell,
// whose own resolver is still required, so no player action causes this stress
// yet and nothing here changes a character. The functions take injectable dice
// and no state of their own, so a caller that saves the result in its receipt
// never rolls again on a retry.
const (
	WishStressDamageSides = 10
	WishStressStrength    = 3
	WishStressDaysDice    = 2
	WishStressDaysSides   = 4
	// WishStressRestDays is how many days of the time left one day of light
	// activity takes away.
	WishStressRestDays = 2
	// WishLossPercent is the chance, in percent, that the caster can never cast
	// Wish again.
	WishLossPercent = 33
	// WishDuplicateMaxLevel is the highest level of a spell Wish duplicates.
	WishDuplicateMaxLevel = 8

	wishStressSource = prefix + "spells/wish"
)

// WishStressApplies reports whether a Wish use causes the stress: every use but
// duplicating another spell.
func WishStressApplies(duplicate bool) bool { return !duplicate }

// WishStress is one caster's stress after one Wish use.
type WishStress struct {
	CastID string `json:"cast_id"`
	// StartedAt is the campaign second the stress began.
	StartedAt int `json:"started_at"`
	// StrengthRolls are the 2d4 that set StrengthDays, the days the Strength
	// drop was to last.
	StrengthRolls []int `json:"strength_rolls"`
	StrengthDays  int   `json:"strength_days"`
	// DaysLeft is the time left to recover, in days, after any light rest.
	DaysLeft int `json:"days_left"`
	// LossRoll is the d100 for the chance of never casting Wish again, and Lost
	// says it was WishLossPercent or less.
	LossRoll  int      `json:"loss_roll"`
	Lost      bool     `json:"lost"`
	SourceIDs []string `json:"source_ids"`
}

// RollWishStress rolls the stress of one Wish use that did not duplicate a
// spell: 2d4 days of lowered Strength and the d100 that decides whether Wish is
// lost for good. It rolls nothing for a caster with no cast identity or no dice.
func RollWishStress(castID string, now int, dice Dice) (*WishStress, error) {
	if castID == "" || now < 0 || dice == nil {
		return nil, fmt.Errorf("a Wish stress needs its cast, the clock and dice")
	}
	rolls, days, err := RollCohortDice(WishStressDaysDice, WishStressDaysSides, dice)
	if err != nil {
		return nil, err
	}
	_, loss, err := RollCohortDice(1, 100, dice)
	if err != nil {
		return nil, err
	}
	return &WishStress{CastID: castID, StartedAt: now, StrengthRolls: rolls, StrengthDays: days, DaysLeft: days, LossRoll: loss, Lost: loss <= WishLossPercent, SourceIDs: []string{wishStressSource}}, nil
}

// WishStressDamage rolls the Necrotic damage one spell of level deals its
// caster while the stress lasts: 1d10 per spell level, none for a cantrip. The
// damage can't be reduced or prevented, so the caller applies the total as
// irreducible.
func WishStressDamage(level int, dice Dice) ([]int, int, error) {
	if level < 0 || level > 9 {
		return nil, 0, fmt.Errorf("spell level %d is not a spell level", level)
	}
	if level == 0 {
		return []int{}, 0, nil
	}
	return RollCohortDice(level, WishStressDamageSides, dice)
}

// AfterLightRest returns the stress after n days of rest and light activity:
// each takes WishStressRestDays days off the time left, to none.
func (s WishStress) AfterLightRest(n int) WishStress {
	if n > 0 {
		s.DaysLeft = max(0, s.DaysLeft-n*WishStressRestDays)
	}
	return s
}

// Weakened reports whether the stress still holds the Strength at 3.
func (s WishStress) Weakened() bool { return s.DaysLeft > 0 }

// WishStrength is a Strength score under the stress: 3, when it is higher.
func WishStrength(score int, s *WishStress) int {
	if s != nil && s.Weakened() {
		return min(score, WishStressStrength)
	}
	return score
}
