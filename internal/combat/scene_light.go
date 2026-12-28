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
	// Truesight is each creature's Truesight range in feet (True Seeing, a stat
	// block): it sees Invisible creatures and sees in Darkness, magical Darkness
	// included, out to that range.
	Truesight map[uuid.UUID]int `json:"truesight_feet,omitempty"`
	// Blindsight is each creature's Blindsight range in feet (Feral Senses): it
	// perceives a creature in range without sight, an Invisible one included.
	// Total Cover still blocks it, because the declared line of sight does.
	Blindsight map[uuid.UUID]int `json:"blindsight_feet,omitempty"`
	// SeesInvisible lists the creatures that see Invisible creatures at any
	// range they can otherwise see (See Invisibility).
	SeesInvisible []uuid.UUID `json:"sees_invisible,omitempty"`
	// Spiked is the creature the player tracks through Mind Spike: the Invisible
	// condition gives it no benefit against the player.
	Spiked uuid.UUID `json:"spiked,omitzero"`
	// RevealFeet is how far from the player a Lantern of Revealing makes Invisible
	// creatures visible to everybody.
	RevealFeet int `json:"reveal_feet,omitempty"`
}

// revealed reports a creature in the Bright Light of the player's Lantern of
// Revealing.
func (e *Encounter) revealed(id uuid.UUID) bool {
	p := e.player()
	if e.Light == nil || e.Light.RevealFeet == 0 || p == nil {
		return false
	}
	feet := e.distanceBetween(p.ID, id)
	return feet >= 0 && feet <= e.Light.RevealFeet
}

// seesInvisible reports whether a sees Invisible creatures as if they were
// visible, as far as the other creature is concerned: through See Invisibility,
// Mind Spike or Truesight that reaches it.
func (e *Encounter) seesInvisible(a, other uuid.UUID) bool {
	if e.Light == nil {
		return false
	}
	if e.revealed(other) {
		return true
	}
	if p := e.player(); e.Light.Spiked != uuid.Nil && e.Light.Spiked == other && p != nil && a == p.ID {
		return true
	}
	sees := func(a uuid.UUID, d int) bool {
		feet := e.Light.Truesight[a]
		return slices.Contains(e.Light.SeesInvisible, a) || feet > 0 && d >= 0 && d <= feet
	}
	linked, d := e.alsoSenses(a, other)
	return sees(a, e.distanceBetween(a, other)) || linked != uuid.Nil && sees(linked, d)
}

// alsoSenses is the companion whose senses a shares through Gaze of Two Minds, and how
// far the other creature is from it. It is uuid.Nil for everyone but the player.
func (e *Encounter) alsoSenses(a, other uuid.UUID) (uuid.UUID, int) {
	p, linked := e.player(), e.secondSight()
	if linked == uuid.Nil || p == nil || a != p.ID || other == a || other == linked {
		return uuid.Nil, -1
	}
	return linked, e.apart(linked, other)
}

// blindsees reports whether a perceives the other creature with Blindsight: it
// has the sense and the other creature is within its range.
func (e *Encounter) blindsees(a, other uuid.UUID) bool {
	if e.Light == nil {
		return false
	}
	senses := func(a uuid.UUID, d int) bool {
		feet := e.Light.Blindsight[a]
		return feet > 0 && d >= 0 && d <= feet
	}
	linked, d := e.alsoSenses(a, other)
	return senses(a, e.distanceBetween(a, other)) || linked != uuid.Nil && senses(linked, d)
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
	own := e.obscuredFrom(target, observer, e.distanceBetween(target, observer))
	if linked, d := e.alsoSenses(observer, target); linked != uuid.Nil {
		if theirs := e.obscuredFrom(target, linked, d); obscurementLevel[theirs] < obscurementLevel[own] {
			return theirs
		}
	}
	return own
}

// obscuredFrom is how obscured a creature is for an observer this far from it.
func (e *Encounter) obscuredFrom(target, observer uuid.UUID, distance int) string {
	if e.inkHides(target, observer) {
		return srd521.ObscurementHeavy
	}
	zone := e.Obscurement(target)
	if distance < 0 {
		return zone
	}
	devils := e.Light != nil && slices.Contains(e.Light.DevilsSight, observer) && distance <= srd521.DevilsSightFeet
	// Truesight sees in Darkness and magical Darkness out to its range, as
	// Devil's Sight does.
	if feet := e.Light.truesightOf(observer); feet > 0 && distance <= feet {
		devils = true
	}
	// A Hallow's Daylight stays bright in magical Darkness of a lower level.
	lit := e.HallowOn(target, srd521.HallowDaylight)
	if e.Zone != nil && e.Zone.Rule().MagicalDarkness && (devils || lit != nil && e.Zone.Slot < lit.Slot) {
		zone = ""
		if srd521.HeavyPrecipitation(e.SceneWeather) {
			zone = srd521.ObscurementLight
		}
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

// truesightOf is a creature's Truesight range, or 0.
func (l *SceneLight) truesightOf(id uuid.UUID) int {
	if l == nil {
		return 0
	}
	return l.Truesight[id]
}

// seenBy is a's view for srd521 d20 rules as observer sees it: its
// conditions, the obscurement of its space to that observer, and whether a
// sees Invisible creatures at the observer's distance.
func (e *Encounter) seenBy(a, observer EncounterActor) srd521.Combatant {
	c := e.combatant(a)
	c.SeesInvisible = e.seesInvisible(a.ID, observer.ID)
	c.Blindsight = e.blindsees(a.ID, observer.ID)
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
	return known && seen && srd521.CanSee(e.seenBy(*player, *a), e.seenBy(*a, *player))
}

// Nearest is the living creature nearest to the player that sees accepts, or nil.
func (e *Encounter) Nearest(sees func(uuid.UUID) bool) *EncounterActor {
	player := e.player()
	if player == nil {
		return nil
	}
	var nearest *EncounterActor
	best := 0
	for i := range e.Actors {
		a := &e.Actors[i]
		if a.ID == player.ID || a.HP <= 0 || e.Away(a.ID) || !sees(a.ID) {
			continue
		}
		if d := e.DistanceTo(a.ID); nearest == nil || d < best {
			nearest, best = a, d
		}
	}
	return nearest
}
