package srd521

import (
	"slices"
	"strings"
	"sync"
)

// Planar Ally (SRD 5.2.1 PDF p. 152; adapted, see Attribution): another power sends a
// creature that is under no compulsion. It serves for as long as the two agree on, and goes
// home after that, or at once if they don't agree.
const (
	PlanarAllySpell = "planar-ally"

	// AllyRangeFeet is how far from the caster it can appear.
	AllyRangeFeet = 60
	// AllyMaxDays is the longest service. A day of one is worth AllyDayGP, an hour
	// AllyHourGP and a minute AllyMinuteGP. The storyteller sets the price.
	AllyMaxDays  = 10
	AllyDayGP    = 10000
	AllyHourGP   = 1000
	AllyMinuteGP = 100
	// AllyMostGP is the highest price Edda takes: ten times the longest service.
	AllyMostGP = 10 * AllyMaxDays * AllyDayGP

	allyAgrees = "Do you and the creature understand each other, and does it agree to that for a price? It isn't obliged to, and rarely accepts what seems suicidal."
)

// AllyUnit is a unit that a service is counted in, with how many of them one service has at
// most.
type AllyUnit struct {
	ID, Label     string
	Seconds, Most int
}

var AllyUnits = []AllyUnit{{"minutes", "Minutes", 60, 60}, {"hours", "Hours", storyHour, 24}, {"days", "Days", storyDay, AllyMaxDays}}

// AllyNames are the stat blocks of the creatures that Planar Ally can bring.
var AllyNames = sync.OnceValue(func() []string {
	blocks, err := StatBlocks()
	if err != nil {
		return nil
	}
	out := []string{}
	for _, b := range blocks {
		if allyComes(b.Monster) {
			out = append(out, b.Monster.Name)
		}
	}
	return out
})

func allyComes(m Monster) bool {
	return m.SwarmOf == "" && slices.Contains([]string{"celestial", "elemental", "fiend"}, m.Type)
}

// AllyKind is what the caster sees of an ally: “a Celestial”, “an Elemental” or “a Fiend”.
func AllyKind(m Monster) string {
	return Indefinite(strings.ToUpper(m.Type[:1]) + m.Type[1:])
}

// AllyNamed is the slug and the stat block of the creature with this name, if Planar Ally
// can bring it.
func AllyNamed(name string) (string, Monster, bool) {
	b, err := StatBlockNamed(name)
	if err != nil || !allyComes(b.Monster) {
		return "", Monster{}, false
	}
	return b.Slug, b.Monster, true
}

// NewHiredAlly is the bond of an ally with this stat block that serves caster until
// campaign second until.
func NewHiredAlly(slug, caster, cast string, until int) (Summon, error) {
	return newBond(PlanarAllySpell, slug, caster, cast, until)
}
