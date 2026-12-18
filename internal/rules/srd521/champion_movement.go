package srd521

import (
	"strconv"
	"strings"
)

// ChampionCriticalMoveSource identifies the Champion's Remarkable Athlete
// movement that follows a Critical Hit (SRD 5.2.1 p. 49).
const ChampionCriticalMoveSource = RemarkableAthleteSource

const championCriticalMoveEntry = "critical-move-"

// ChampionCriticalMoveEntry binds an immediate movement choice to the
// triggering Critical Hit. The encounter persists the triggering action ID;
// callers still validate the resulting entry against that live window.
func ChampionCriticalMoveEntry(direction string, feet int) string {
	return championCriticalMoveEntry + direction + "-" + strconv.Itoa(feet)
}

// ParseChampionCriticalMoveEntry accepts an explicit decline or a whole
// five-foot movement. The encounter, rather than this syntax helper, verifies
// the Champion, the Critical Hit, and the character's half-Speed limit.
func ParseChampionCriticalMoveEntry(entry string) (direction string, feet int, ok bool) {
	if entry == "" {
		return "", 0, true
	}
	part, prefixed := strings.CutPrefix(entry, championCriticalMoveEntry)
	if !prefixed {
		return "", 0, false
	}
	direction, raw, found := strings.Cut(part, "-")
	if !found || (direction != TacticalShiftToward && direction != TacticalShiftAway) {
		return "", 0, false
	}
	feet, err := strconv.Atoi(raw)
	return direction, feet, err == nil && feet >= 5 && feet%5 == 0 && ChampionCriticalMoveEntry(direction, feet) == entry
}
