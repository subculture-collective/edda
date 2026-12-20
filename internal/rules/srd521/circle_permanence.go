package srd521

import (
	"strings"

	"github.com/google/uuid"
)

const CirclePermanentDays = 365

// CircleFloorDeclaration is an authenticated GM's explicit survey of a real floor.
// The server assigns its world identity; the floor geometry is immutable.
type CircleFloorDeclaration struct {
	Scene  uuid.UUID `json:"scene_id"`
	Plane  string    `json:"plane"`
	Center []*int    `json:"center_feet"`
	Solid  bool      `json:"solid_ground"`
	Radius int       `json:"radius_feet"`
	// ExistingSigil attests a different already-established world circle, not an
	// option to declare an existing tracked floor permanent during construction.
	ExistingSigil string `json:"preexisting_sigil,omitempty"`
}

func (d CircleFloorDeclaration) Valid() bool {
	if d.Scene == uuid.Nil || !d.Solid || d.Radius != 5 || len(d.Center) != 3 ||
		d.Plane == "" || len(d.Plane) > 80 || strings.TrimSpace(d.Plane) != d.Plane {
		return false
	}
	for _, p := range d.Center {
		if p == nil || *p < -1000000 || *p > 1000000 {
			return false
		}
	}
	return len(d.ExistingSigil) <= 120 && strings.TrimSpace(d.ExistingSigil) == d.ExistingSigil
}

// CircleFloor is the stable campaign-world floor identity issued by the GM owner.
type CircleFloor struct {
	ID         uuid.UUID `json:"id"`
	Scene      uuid.UUID `json:"scene_id"`
	Plane      string    `json:"plane"`
	Center     [3]int    `json:"center_feet"`
	RecordedAt int       `json:"recorded_at"`
	Sigil      string    `json:"sigil,omitempty"`
	Provenance string    `json:"provenance,omitempty"`
}
