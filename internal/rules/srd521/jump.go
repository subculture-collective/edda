package srd521

import (
	"fmt"
	"slices"
)

// Jumping (SRD 5.2.1 PDF pp. 183 and 185; adapted, see Attribution): a Long Jump covers up to
// the Strength score in feet and a High Jump 3 + the Strength modifier, after a move of at
// least 10 feet right before; without it, half of that. Each foot costs a foot of movement.
const (
	JumpRunUpFeet = 10
	// JumpLandingDC is the Dexterity (Acrobatics) check of a Long Jump that ends in Difficult
	// Terrain: on a failure the jumper falls Prone.
	JumpLandingDC = 10

	LongJumpSource = prefix + "content/rules-glossary/long-jump"
	// runningLeapFeet is the Long Jump of a Beast with Running Leap, after its run-up.
	runningLeapFeet = 25
)

// Jumps are how far and how high a character jumps, in feet.
type Jumps struct {
	// Ability gives the distances: Strength, or Dexterity for a Thief with the better score.
	Ability      string `json:"ability"`
	Long         int    `json:"long"`
	High         int    `json:"high"`
	StandingLong int    `json:"standing_long"`
	StandingHigh int    `json:"standing_high"`
}

// jumpsOf reads a sheet's jumps. A Thief's Second-Story Work uses Dexterity in place of
// Strength, never both; a Beast's leap is the one its shape has.
func jumpsOf(sheet *CharacterSheet) *Jumps {
	by, ok := sheet.Abilities["strength"]
	if !ok {
		return nil
	}
	j := Jumps{Ability: "strength"}
	if other := sheet.Abilities["dexterity"]; thiefHas(sheet, FeatureSecondStoryWork) && other.Score > by.Score {
		by, j.Ability = other, "dexterity"
	}
	j.Long, j.High = by.Score, max(0, 3+by.Modifier.Value)
	j.StandingLong, j.StandingHigh = j.Long/2, j.High/2
	leaps := func(trait string) bool {
		return slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == "beast-form:"+trait })
	}
	switch {
	case leaps("standing-leap"):
		j.Long, j.High = 20, 10
		if sheet.Size == "tiny" {
			j.Long, j.High = 10, 5
		}
		j.StandingLong, j.StandingHigh = j.Long, j.High
	case leaps("running-leap"):
		j.Long = max(j.Long, runningLeapFeet)
	}
	return &j
}

// LongFeet is the farthest Long Jump, with or without the run-up. Step of the Wind doubles it.
func (j Jumps) LongFeet(running, doubled bool) int {
	feet := j.StandingLong
	if running {
		feet = j.Long
	}
	if doubled {
		feet *= 2
	}
	return feet
}

// Text says how far the character jumps.
func (j Jumps) Text() string {
	return fmt.Sprintf("Long Jump %d feet and High Jump %d feet after a 10-foot run; %d and %d feet standing", j.Long, j.High, j.StandingLong, j.StandingHigh)
}

// SpecialSpeeds lists the Climb, Swim and Fly Speeds that the character has.
func (s *CharacterSheet) SpecialSpeeds() []string {
	var out []string
	for _, speed := range []struct {
		label string
		feet  int
	}{{"Climb", s.ClimbSpeed}, {"Swim", s.SwimSpeed}, {"Fly", s.FlySpeed}} {
		if speed.feet > 0 {
			out = append(out, fmt.Sprintf("%s Speed %d feet", speed.label, speed.feet))
		}
	}
	return out
}
