package game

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
