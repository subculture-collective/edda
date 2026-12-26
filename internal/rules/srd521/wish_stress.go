package srd521

import (
	"errors"
	"fmt"
	"strings"
)

// The stress of casting Wish (SRD 5.2.1 PDF p. 175; adapted). Duplicating
// another spell causes none. Any other use of Wish weakens its caster: until
// the caster finishes a Long Rest, each spell it casts deals it 1d10 Necrotic
// damage per level of that spell, which nothing can reduce or prevent; its
// Strength drops to 3, if it is not 3 or lower already, for 2d4 days, and each
// of those days spent resting with only light activity takes 2 days off the time
// left; and there is a 33 percent chance it can never cast Wish again.
const (
	// WishStressKey holds a character's stress in its stats.
	WishStressKey = "srd521_wish_stress"
	// WishStressPrefix begins the damage source of a spell's cost under the stress.
	WishStressPrefix = "wish-stress-"
	wishRestDay      = 86400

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

// WishStress is what the uses of Wish left on one caster. The rolls are the latest
// use's.
type WishStress struct {
	CastID string `json:"cast_id"`
	// StartedAt is the campaign second the stress began.
	StartedAt int `json:"started_at"`
	// StrengthRolls are the 2d4 that set StrengthDays, the days the Strength
	// drop was to last.
	StrengthRolls []int `json:"strength_rolls"`
	StrengthDays  int   `json:"strength_days"`
	// RecoversAt is the campaign second at which the Strength comes back, or 0 once it
	// has.
	RecoversAt int `json:"recovers_at"`
	// Strained says that spells hurt the caster until its next Long Rest.
	Strained bool `json:"strained"`
	// LossRoll is the d100 for the chance of never casting Wish again, and Lost
	// says that this or an earlier one was WishLossPercent or less.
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
	return &WishStress{CastID: castID, StartedAt: now, StrengthRolls: rolls, StrengthDays: days, RecoversAt: now + days*wishRestDay, Strained: true, LossRoll: loss, Lost: loss <= WishLossPercent, SourceIDs: []string{wishStressSource}}, nil
}

// WishStressDamage rolls the Necrotic damage that casting spells of these levels deals
// their caster while the stress lasts: 1d10 per spell level, none for a cantrip. The
// damage can't be reduced or prevented, so the caller applies the total as
// irreducible. It is nil when there is none.
func WishStressDamage(levels []int, dice Dice) (*StressDamage, error) {
	sum := 0
	for _, level := range levels {
		if level < 0 || level > 9 {
			return nil, fmt.Errorf("spell level %d is not a spell level", level)
		}
		sum += level
	}
	if sum == 0 {
		return nil, nil
	}
	rolls, total, err := RollCohortDice(sum, WishStressDamageSides, dice)
	if err != nil {
		return nil, err
	}
	return &StressDamage{Level: sum, Dice: rolls, Total: total}, nil
}

// On is the stress with what an earlier use of Wish still does to its caster: whichever
// weakness lasts longer, and a Wish lost for good.
func (s WishStress) On(earlier *WishStress) WishStress {
	if earlier != nil {
		s.RecoversAt, s.Lost = max(s.RecoversAt, earlier.RecoversAt), s.Lost || earlier.Lost
	}
	return s
}

// AfterLightRest is the stress at the end of a day that began at now and passed with
// rest and light activity. It took WishStressRestDays days off the time left, one of
// which is the day itself.
func (s WishStress) AfterLightRest(now int) WishStress {
	if s.RecoversAt > 0 {
		s.RecoversAt -= (WishStressRestDays - 1) * wishRestDay
	}
	return s.at(now + wishRestDay)
}

// at is the stress at the time now, by which the Strength may have come back.
func (s WishStress) at(now int) WishStress {
	if s.RecoversAt <= now {
		s.RecoversAt = 0
	}
	return s
}

// StressDamage is what casting a spell cost a caster under the stress, or two when one
// casting casts both. Level is the sum of their levels.
type StressDamage struct {
	Level int   `json:"level"`
	Dice  []int `json:"dice"`
	Total int   `json:"total"`
}

// AfterLongRest is the stress after a Long Rest, or nil when nothing of it is left.
func (s WishStress) AfterLongRest() *WishStress {
	s.Strained = false
	return s.Kept()
}

// Kept is the stress as a character keeps it, or nil when nothing of it is left.
func (s WishStress) Kept() *WishStress {
	if !s.Strained && !s.Weakened() && !s.Lost {
		return nil
	}
	return &s
}

// Weakened reports whether the stress still holds the Strength at 3.
func (s WishStress) Weakened() bool { return s.RecoversAt > 0 }

// WishStrength is a Strength score under the stress: 3, when it is higher.
func WishStrength(score int, s *WishStress) int {
	if s != nil && s.Weakened() {
		return min(score, WishStressStrength)
	}
	return score
}

// DecodeWishStress reads the stress in a character's stats, or nil.
func DecodeWishStress(stats []byte) (*WishStress, error) {
	var s WishStress
	found, err := strictKey(stats, WishStressKey, &s)
	if err == nil && found && (s.CastID == "" || s.StartedAt < 0 || s.RecoversAt < 0) {
		err = errors.New("invalid Wish stress")
	}
	if !found || err != nil {
		return nil, err
	}
	return &s, nil
}

// applyWishStress sets the Strength of a character whom a Wish weakened.
func applyWishStress(sheet *CharacterSheet, stats []byte) error {
	stress, err := DecodeWishStress(stats)
	if err != nil {
		return err
	}
	if old := sheet.Abilities["strength"].Score; WishStrength(old, stress) != old {
		shiftAbility(sheet, "strength", WishStressStrength, "Strength lowered to 3 by the stress of Wish", wishStressSource)
	}
	return nil
}

// Text says what the stress still does at the time now.
func (s *WishStress) Text(now int) string {
	if s == nil {
		return ""
	}
	var out []string
	if s.Strained {
		out = append(out, "Until you finish a Long Rest, each spell you cast deals you 1d10 Necrotic damage for each of its levels, and nothing reduces it.")
	}
	if s.Weakened() {
		days, unit := (max(0, s.RecoversAt-now)+wishRestDay-1)/wishRestDay, "days"
		if days == 1 {
			unit = "day"
		}
		out = append(out, fmt.Sprintf("Your Strength is at most 3 for %d more %s. A day of rest and light activity takes 2 days off.", days, unit))
	}
	if s.Lost {
		out = append(out, "You can never cast Wish again.")
	}
	return strings.Join(out, " ")
}

// AddWishRest lists the day of rest that helps a weakened caster to recover, whatever they
// cast Wish from.
func AddWishRest(sheet *CharacterSheet, stress *WishStress) {
	if stress == nil || !stress.Weakened() {
		return
	}
	if sheet.Spellcasting == nil {
		sheet.Spellcasting = itemSpellcasting()
	}
	spell, _ := CohortSpellByID(WishSpell)
	listFollowUps(sheet.Spellcasting, spell, []SpellChoice{{ID: WishRestDay, Label: "Rest for a day, with nothing but light activity (24 hours; no slot)", Slotless: true}})
}
