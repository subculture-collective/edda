package srd521

import "fmt"

const SendingSpell = "sending"
const SendingWords = 25
const SendingBlockSeconds = 8 * 60 * 60

// SendingArrival rolls exactly one d20 for an explicit different-plane
// contact. An unmodified 1 is the 5 percent delivery failure.
func SendingArrival(samePlane bool, dice Dice) (int, bool, error) {
	if samePlane {
		return 0, true, nil
	}
	if dice == nil {
		return 0, false, fmt.Errorf("Sending needs an injected d20")
	}
	face := 1 + dice.Intn(20)
	if face < 1 || face > 20 {
		return 0, false, fmt.Errorf("invalid Sending d20")
	}
	return face, face != 1, nil
}
