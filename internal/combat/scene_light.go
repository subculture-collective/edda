package combat

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// SceneLight is the encounter's trusted light ruling (SRD 5.2.1 "Vision and
// Light"): the light at each creature's space, already raised by a light the
// player carries, and the senses that see in Dim Light and Darkness. The
// engine rebuilds it from the trusted rulings before each action; an
// encounter without a light ruling keeps none and reads no light.
type SceneLight struct {
	// Levels is the light at each ruled creature's space: LightBright,
	// LightDim or LightDark. A creature the ruling doesn't name is not
	// obscured by light.
	Levels map[uuid.UUID]string `json:"levels"`
	// Darkvision is each creature's Darkvision range in feet.
	Darkvision map[uuid.UUID]int `json:"darkvision_feet,omitempty"`
	// DevilsSight lists the creatures with the Warlock's Devil's Sight.
	DevilsSight []uuid.UUID `json:"devils_sight,omitempty"`
}

// distanceBetween is the declared distance between two creatures, one of them
// the player, or -1 when Edda keeps no ruling for the pair.
func (e *Encounter) distanceBetween(a, b uuid.UUID) int {
	player := e.player()
	switch {
	case a == b:
		return 0
	case player == nil:
		return -1
	case a == player.ID:
		return e.DistanceTo(b)
	case b == player.ID:
		return e.DistanceTo(a)
	}
	return -1
}

// obscurementSeenBy is how obscured target is to observer: the zone it is
// ruled inside and, between the player and another creature, the light at its
// space. Darkvision within its range sees Dim Light as Bright and Darkness as
// Dim, but not through magical Darkness; Devil's Sight within 120 feet sees
// normally in both, magical Darkness included. Between two NPCs Edda keeps no
// sight ruling, so only the zone counts.
func (e *Encounter) obscurementSeenBy(target, observer uuid.UUID) string {
	zone := e.Obscurement(target)
	distance := e.distanceBetween(target, observer)
	if distance < 0 {
		return zone
	}
	devils := e.Light != nil && slices.Contains(e.Light.DevilsSight, observer) && distance <= srd521.DevilsSightFeet
	if devils && e.Zone != nil && e.Zone.Rule().MagicalDarkness {
		zone = ""
	}
	if e.Light == nil {
		return zone
	}
	level := lightObscurement[e.Light.Levels[target]]
	switch {
	case level == 0:
	case devils:
		level = 0
	case e.Light.Darkvision[observer] > 0 && distance <= e.Light.Darkvision[observer]:
		level--
	}
	return obscurementName[max(level, obscurementLevel[zone])]
}

// seenBy is a's view for srd521 d20 rules as observer sees it: its
// conditions, and the obscurement of its space to that observer.
func (e *Encounter) seenBy(a, observer EncounterActor) srd521.Combatant {
	c := e.combatant(a)
	if o := e.obscurementSeenBy(a.ID, observer.ID); o != ObscurementNone {
		c.Obscurement = o
	} else {
		c.Obscurement = ""
	}
	return c
}

// PlayerSees reports whether the player can see creature id: the declared
// line of sight, the creature's conditions and its obscurement, the light
// included.
func (e *Encounter) PlayerSees(id uuid.UUID) bool {
	player, a := e.player(), e.actor(id)
	if player == nil || a == nil {
		return false
	}
	seen, known := e.Sees(player.ID.String(), id.String())
	return known && seen && srd521.CanSee(e.combatant(*player), e.seenBy(*a, *player))
}
