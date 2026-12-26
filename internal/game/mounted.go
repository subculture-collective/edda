package game

import (
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
)

// mountText is MountChoice for the mount it is about: a Riding Horse that the GM declared,
// or a steed that a spell made.
func mountText(encounter *combat.Encounter, entry string) string {
	text := MountChoice(entry)
	mount := encounter.MountFor(SpendKind(ActionIntent{Kind: combat.EncounterMount, EntryID: entry}))
	if text != "" && mount != nil && mount.Foe != nil && mount.Foe.Horse == nil {
		text = strings.ReplaceAll(text, "Riding Horse", "steed")
	}
	return text
}

// rideText says that a step of a player on a mount is the mount's, or is "".
func rideText(encounter *combat.Encounter) string {
	if mount := encounter.Ridden(); mount != nil {
		return fmt.Sprintf("You ride %s: the step takes its movement, of which it has %d feet left this turn.", mount.Name, encounter.Mount.Budget.Movement)
	}
	return ""
}

// MountChoice limits mounted commands to the choices available to the rider.
func MountChoice(entry string) string {
	return map[string]string{
		"ride":        "Mount and control the Riding Horse.",
		"independent": "Mount the Riding Horse without directing its turn.",
		"dismount":    "Dismount the Riding Horse.",
		"move":        "Move the Riding Horse 5 feet without changing distance.",
		"dash":        "Have the Riding Horse Dash.",
		"dodge":       "Have the Riding Horse Dodge.",
		"disengage":   "Have the Riding Horse Disengage.",
	}[entry]
}
