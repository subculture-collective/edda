package srd521

import (
	"encoding/json"
	"fmt"
)

// LongevityKey holds what Potions of Longevity did to a character's body (SRD 5.2.1 PDF
// p. 235; adapted, see Attribution). No sheet records an age, so the years are told.
const LongevityKey = "srd521_longevity"

// Longevity is how many of the potions a character drank, and how many years older they made
// its body, or younger when negative.
type Longevity struct {
	Drunk int `json:"drunk"`
	Years int `json:"years"`
}

// ReadLongevity reads a character's record; missing is none.
func ReadLongevity(stats []byte) Longevity {
	var saved struct {
		Longevity Longevity `json:"srd521_longevity"`
	}
	if json.Unmarshal(stats, &saved) != nil {
		return Longevity{}
	}
	return saved.Longevity
}

// Text says how old the body is beside its age.
func (l Longevity) Text() string {
	switch {
	case l.Years < 0:
		return fmt.Sprintf("the body is %d years younger than its age, though never younger than 13", -l.Years)
	case l.Years > 0:
		return fmt.Sprintf("the body is %d years older than its age", l.Years)
	}
	return "the body is as old as its age again"
}

// Drink is one more potion: 1d6 + 6 years off, or on when the chance that grows by 10 percent
// with each potion before it comes up. It returns what the potion did.
func (l Longevity) Drink(dice Dice) (Longevity, string, error) {
	ages, chance := false, min(10*l.Drunk, 100)
	rolled := ""
	if chance > 0 {
		_, percent, err := RollCohortDice(1, 100, dice)
		if err != nil {
			return l, "", err
		}
		ages, rolled = percent <= chance, fmt.Sprintf(" (%d on 1d100 against a %d percent chance to age)", percent, chance)
	}
	_, years, err := RollCohortDice(1, 6, dice)
	if err != nil {
		return l, "", err
	}
	years += 6
	text := fmt.Sprintf("grows %d years younger%s, though never younger than 13", years, rolled)
	if l.Drunk++; ages {
		l.Years += years
		return l, fmt.Sprintf("ages by %d years%s", years, rolled), nil
	}
	l.Years -= years
	return l, text, nil
}
