package srd521

import (
	"github.com/google/uuid"
	"strings"
	"time"
)

const TeleportCircleSpell = "teleportation-circle"
const TeleportCircleStudy = "study-sigils"
const TeleportCircleKey = "srd521_teleport_circle"
const TeleportCircleInk = "rare-inks"
const TeleportCircleInkGP = 50
const TeleportCircleSeconds = 60

type CircleSigil struct {
	WorldID   uuid.UUID `json:"world_circle_id,omitempty"`
	Location  uuid.UUID `json:"location_id"`
	Sequence  string    `json:"sequence"`
	Permanent bool      `json:"permanent"`
	Plane     string    `json:"plane"`
}

func (s CircleSigil) Valid() bool {
	return s.Location != uuid.Nil && s.Permanent && len(s.Sequence) > 0 && len(s.Sequence) <= 120 && strings.TrimSpace(s.Sequence) == s.Sequence && len(s.Plane) > 0 && len(s.Plane) <= 80
}

// Address is the registered world's circle identity when present; legacy
// temporary casts retain location-addressed knowledge without promotion.
func (s CircleSigil) Address() uuid.UUID {
	if s.WorldID != uuid.Nil {
		return s.WorldID
	}
	return s.Location
}

type CirclePlacement struct {
	FloorID       uuid.UUID  `json:"origin_floor_id,omitempty"`
	ActorRevision *time.Time `json:"actor_revision,omitempty"`
	SceneRevision string     `json:"scene_revision,omitempty"`
	Scene         uuid.UUID  `json:"scene_id"`
	Plane         string     `json:"plane"`
	Distance      int        `json:"distance_feet"`
	Radius        int        `json:"radius_feet"`
	Ground        bool       `json:"ground"`
	Destination   uuid.UUID  `json:"destination_id"`
}
type CircleRuling struct {
	Initial   []CircleSigil    `json:"initial,omitempty"`
	Observed  *CircleSigil     `json:"observed,omitempty"`
	Placement *CirclePlacement `json:"placement,omitempty"`
}
type CirclePortal struct {
	Cast        uuid.UUID `json:"cast_id"`
	Scene       uuid.UUID `json:"scene_id"`
	Destination uuid.UUID `json:"destination_id"`
	At          int       `json:"at"`
	Ends        int       `json:"ends"`
}
type CircleState struct {
	Profile       string        `json:"profile"`
	Known         []CircleSigil `json:"known"`
	Ruling        CircleRuling  `json:"ruling"`
	RulingActorAt *time.Time    `json:"ruling_actor_at,omitempty"`
	RulingAt      int           `json:"ruling_at"`
	Portal        *CirclePortal `json:"portal,omitempty"`
}

func (s CircleState) Find(id uuid.UUID) *CircleSigil {
	for _, c := range s.Known {
		if c.Address() == id {
			return &c
		}
	}
	return nil
}
func (s CircleState) Valid() bool {
	if s.Profile != "teleport-circle-v1" || len(s.Known) < 2 || s.RulingAt < 0 {
		return false
	}
	ids := map[uuid.UUID]bool{}
	sequences := map[string]bool{}
	for _, c := range s.Known {
		if !c.Valid() || ids[c.Address()] || sequences[c.Sequence] {
			return false
		}
		ids[c.Address()] = true
		sequences[c.Sequence] = true
	}
	if p := s.Portal; p != nil && (p.Cast == uuid.Nil || p.Scene == uuid.Nil || s.Find(p.Destination) == nil || p.At < 0 || p.Ends-p.At != 6) {
		return false
	}
	return true
}
