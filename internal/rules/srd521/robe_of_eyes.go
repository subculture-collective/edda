package srd521

import "fmt"

const (
	// RobeOfEyesSource is the source of the Blinded condition the robe gives.
	RobeOfEyesSource = prefix + "magic-items/" + RobeOfEyesID
	// RobeOfEyesSeconds is how long it lasts at the most.
	RobeOfEyesSeconds = 60
	// RobeOfEyesFeet is how near a Daylight spell must be cast to blind the wearer.
	RobeOfEyesFeet = 5
)

// RobeOfEyesDC is the save that ends the robe's blindness: 11 for Light and 15 for Daylight.
func RobeOfEyesDC(spell string) int {
	if spell == DaylightSpell {
		return 15
	}
	return 11
}

// WornRobeOfEyes is the ID of the Robe of Eyes the character wears and is attuned to at
// campaign second now, or "".
func WornRobeOfEyes(stats []byte, now int) string {
	id, _ := WornRing(stats, RobeOfEyesID, now)
	return id
}

// RobeOfEyesWarning is what a preview says of a spell whose light will blind the wearer.
func RobeOfEyesWarning(spell string) string {
	return fmt.Sprintf("It blinds you for 1 minute through your Robe of Eyes; you make a Constitution saving throw (DC %d) at the end of each of your turns, and a success ends it.", RobeOfEyesDC(spell))
}
