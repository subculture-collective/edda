package srd521

const (
	// befuddledSpan is how long a creature waits before it repeats its save
	// against Befuddlement (SRD 5.2.1 p. 112): 30 days.
	befuddledSpan = 30 * 86400
	// befuddledRepeats is how many of those saves are rolled: about ten years of
	// them. A creature that fails them all stays befuddled until a spell frees it.
	befuddledRepeats = 120
)

// BefuddledSeconds rolls the saves that a befuddled creature repeats at the end of
// every 30 days. It returns the seconds until one succeeds, or 0 when none does.
func BefuddledSeconds(save AreaSave, dice Dice) (int, error) {
	if save.Modifier+20 < save.DC {
		return 0, nil // No d20 can meet the DC.
	}
	after, err := RepeatedSaves(save, befuddledRepeats, dice)
	return after / SaveSeconds * befuddledSpan, err
}
