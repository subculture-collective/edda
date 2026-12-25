package combat

import (
	"fmt"

	"github.com/google/uuid"
)

// Space records the declared, symmetric spatial facts for the two-actor fixture.
// Nil/empty facts mean unresolved, never a guessed distance or clear sight line.
type Space struct {
	DistanceFeet *int `json:"distance_feet"`
	// Ground is how far the creature is along the ground, and Rise how much higher or
	// lower than the player, while one of the two is up in the air (aloft.go).
	Ground      *int   `json:"ground_feet,omitempty"`
	Rise        int    `json:"rise_feet,omitempty"`
	LineOfSight *bool  `json:"line_of_sight"`
	Cover       string `json:"cover"`
	// Behind is the wall of a spell between the player and this creature (walls.go).
	Behind *Behind `json:"behind,omitempty"`
	// GroundPath is an explicit ruling that the caster and moving foe share
	// an unobstructed ground-level route. Distance alone is not one.
	GroundPath *bool `json:"ground_path,omitempty"`
	// EyebiteFlight is private encounter geometry declared for one foe's route
	// away from the player. A normal movement invalidates these positions.
	EyebiteFlight *EyebiteFlightRoute `json:"eyebite_flight_route,omitempty"`
	// Light and Obscurement are optional declared rulings at the target's
	// space (#145). Legacy facts omit them; Sight then fails closed.
	Light       string `json:"light,omitempty"`
	Obscurement string `json:"obscurement,omitempty"`
	// Door optionally names one known door between the actor and the target
	// (#146). The other facts describe the path with that door open.
	Door string `json:"door,omitempty"`
	// Sunlight is a ruling that this creature stands in sunlight. It is read
	// only by Sunlight Sensitivity; absent means no sunlight.
	Sunlight bool   `json:"sunlight,omitempty"`
	Revision string `json:"revision"`
	// PackAlly is the declared state of the NPC's nearest ally relative to the
	// player. It is read only by Pack Tactics; nil means unresolved.
	PackAlly *PackAlly `json:"pack_ally,omitempty"`
	// Near is the declared ruling of the other creatures (foes and allies)
	// within 5 feet of this creature, read by Cleave, Sneak Attack and the
	// allies' engagement. Nil means unresolved. An ally that went to a foe needs no
	// ruling (EncounterActor.Beside).
	Near []uuid.UUID `json:"within_5_feet,omitempty"`
	// Within30 is the declared ruling of the other creatures within 30 feet of
	// this one, read by Superior Hunter's Prey. Nil means unresolved.
	Within30 []uuid.UUID `json:"within_30_feet,omitempty"`
	// Stench must not read a static group ruling after a motion the
	// one-dimensional path didn't resolve for this pair.
	StenchDistanceStale bool `json:"stench_distance_stale,omitempty"`
	StenchNearStale     bool `json:"stench_near_stale,omitempty"`
}

// PackAlly declares whether an ally of the NPC is present, its exact distance
// from the player and whether it has the Incapacitated condition. The ally is
// a declared fact, not an encounter actor.
type PackAlly struct {
	Present       *bool `json:"present"`
	DistanceFeet  *int  `json:"distance_feet,omitempty"`
	Incapacitated *bool `json:"incapacitated,omitempty"`
}

// Eligible reports whether the ally grants Pack Tactics. Unknown facts fail.
func (a *PackAlly) Eligible() (bool, error) {
	if a == nil || a.Present == nil {
		return false, fmt.Errorf("Clarify whether an ally of the attacker is near the target.")
	}
	if !*a.Present {
		return false, nil
	}
	if a.DistanceFeet == nil || *a.DistanceFeet < 0 || a.Incapacitated == nil {
		return false, fmt.Errorf("Clarify the ally's exact distance from the target and whether it is Incapacitated.")
	}
	return *a.DistanceFeet <= 5 && !*a.Incapacitated, nil
}

// ThroughDoor applies the declared door's state. A closed door is a solid
// obstacle: total cover and no line of sight. An open door leaves the declared
// facts. An unresolved door clears line of sight so every ruling fails closed.
func (s Space) ThroughDoor(state string) Space {
	switch state {
	case "open":
	case "closed":
		sight := false
		s.LineOfSight, s.Cover = &sight, "total"
	default:
		s.LineOfSight = nil
	}
	return s
}

// Validate requires an exact distance, sight ruling and recognized cover ruling.
func (s Space) Validate() error {
	if s.DistanceFeet == nil || *s.DistanceFeet < 0 || s.LineOfSight == nil {
		return fmt.Errorf("Clarify the exact distance and line of sight before rolling.")
	}
	switch s.Cover {
	case "none", "half", "three-quarters", "total":
		return nil
	default:
		return fmt.Errorf("Clarify cover before rolling.")
	}
}

// Melee validates ordinary five-foot reach. Unseen attacks remain unsupported.
func (s Space) Melee() error { return s.Reaches(5) }

// Reaches is Melee for an attack with a reach of feet.
func (s Space) Reaches(feet int) error {
	if err := s.Validate(); err != nil {
		return err
	}
	if s.Behind != nil {
		return fmt.Errorf("The %s stands in the way.", s.Behind.Label)
	}
	if !*s.LineOfSight {
		return fmt.Errorf("No clear line of sight; unseen attacks need a GM ruling.")
	}
	if s.Cover == "total" {
		return fmt.Errorf("Total cover blocks this attack.")
	}
	if *s.DistanceFeet > feet {
		return fmt.Errorf("Out of reach: this melee attack requires %d feet or less.", feet)
	}
	return nil
}

// CoverBonus is the symmetric fixture's declared bonus to Armor Class.
func (s Space) CoverBonus() int {
	switch s.Cover {
	case "half":
		return 2
	case "three-quarters":
		return 5
	}
	return 0
}

// open is why nobody gets nearer to the creature from where it is, or nil.
func (s *Space) open() error {
	if err := s.Validate(); err != nil {
		return err
	}
	if clear := s.clear(); !*clear.LineOfSight || clear.Cover != "none" {
		return fmt.Errorf("Clarify an unobstructed path before moving.")
	}
	if s.Behind != nil && !s.Behind.Layers && (s.Behind.Near == 0 || s.along() <= s.Behind.Near) {
		return fmt.Errorf("The %s stands in the way.", s.Behind.Label)
	}
	return nil
}

// Move changes an exact distance along the ground by five feet without inventing a grid
// position.
func (s *Space) Move(kind string) error {
	if err := s.Validate(); err != nil {
		return err
	}
	if clear := s.clear(); !*clear.LineOfSight || clear.Cover != "none" {
		return fmt.Errorf("Clarify an unobstructed path before moving.")
	}
	distance := s.along()
	switch kind {
	case EncounterApproach:
		if err := s.open(); err != nil {
			return err
		}
		if distance <= 5 && s.Rise > 5 {
			return fmt.Errorf("Out of reach: the difference in height is %d feet.", s.Rise)
		}
		if distance <= 5 {
			return fmt.Errorf("Already within 5 feet; cannot approach further.")
		}
		distance -= 5
	case EncounterRetreat:
		distance += 5
	default:
		return fmt.Errorf("Unsupported spatial movement.")
	}
	s.put(distance, s.Rise)
	s.EyebiteFlight = nil
	return nil
}

// SeenWithin reports a creature the player can see within feet: declared line
// of sight, a known distance in range and no total cover. Anything unknown
// fails closed.
func (s *Space) SeenWithin(feet int) bool {
	return s != nil && s.DistanceFeet != nil && *s.DistanceFeet <= feet && s.LineOfSight != nil && *s.LineOfSight && s.Cover != "total"
}

// publicSpace omits future movement rulings from the current position.
func publicSpace(s *Space) *Space {
	if s == nil || s.EyebiteFlight == nil {
		return s
	}
	visible := *s
	visible.EyebiteFlight = nil
	return &visible
}
