package tui

import (
	"slices"
	"strconv"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/game"
)

// betweenRuling fills in the ruling that "/gm between" names by the scene's
// numbers, and says what confirming it means.
func betweenRuling(d *game.CreatureBetween, choices []game.BetweenChoice, args []string) (string, bool) {
	if len(args) == 1 {
		return "Confirm that no creature stands between the character and its foes", args[0] == "none"
	}
	pick := func(arg string) *game.BetweenChoice {
		n, err := strconv.Atoi(arg)
		if err != nil || n < 1 || n > len(choices) {
			return nil
		}
		return &choices[n-1]
	}
	creature := pick(args[0])
	if creature == nil {
		return "", false
	}
	var names []string
	for _, arg := range strings.Split(args[1], ",") {
		foe := pick(arg)
		if foe == nil || !foe.Foe {
			return "", false
		}
		d.Foes = append(d.Foes, foe.ID)
		names = append(names, foe.Name)
	}
	size := creature.Sizes[0]
	if len(args) == 3 {
		size = strings.ToLower(args[2])
		d.Size = size
	}
	if len(args) == 2 && len(creature.Sizes) != 1 || !slices.Contains(creature.Sizes, size) {
		return "", false
	}
	d.Creature = &creature.ID
	return "Confirm that " + creature.Name + " (" + size + "), and nothing else, stands between the character and " + strings.Join(names, ", "), true
}
