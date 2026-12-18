package srd521

import (
	"fmt"
	"slices"

	"github.com/google/uuid"
)

const PrivateSanctumSpell = "private-sanctum"
const PrivateSanctumStatus = "ward-status"
const PrivateSanctumPlacementKey = "srd521_sanctum_placement"
const PrivateSanctumWardsKey = "srd521_sanctum_wards"
const PrivateSanctumSeconds = 24 * 60 * 60
const PrivateSanctumReach = 120
const PrivateSanctumMinCube = 5
const PrivateSanctumMaxCube = 100

// SanctumCube is a world-fixed, axis-aligned cube in a trusted scene coordinate
// frame. Its minimum corner is an actual point on its boundary, not its center.
// Creature membership and the ward's possible blocking properties are separate.
type SanctumCube struct {
	Location uuid.UUID `json:"location_id"`
	Point    uuid.UUID `json:"point_id"`
	Corner   []int     `json:"minimum_corner_feet"`
	Side     int       `json:"cube_side_feet"`
}

func (c SanctumCube) Valid() bool {
	if c.Location == uuid.Nil || c.Point == uuid.Nil || len(c.Corner) != 3 || c.Side < PrivateSanctumMinCube || c.Side > PrivateSanctumMaxCube {
		return false
	}
	for _, axis := range c.Corner {
		if axis < -1000000 || axis > 1000000-c.Side {
			return false
		}
	}
	return true
}

func (c SanctumCube) Opposite() []int {
	if !c.Valid() {
		return nil
	}
	return []int{c.Corner[0] + c.Side, c.Corner[1] + c.Side, c.Corner[2] + c.Side}
}

func (c SanctumCube) SamePoint(other SanctumCube) bool {
	return c.Location == other.Location && c.Point == other.Point && slices.Equal(c.Corner, other.Corner)
}

type SanctumWard struct {
	Cast      uuid.UUID   `json:"cast_id"`
	Caster    uuid.UUID   `json:"caster_id"`
	Cube      SanctumCube `json:"cube"`
	StartedAt int         `json:"started_at"`
	ExpiresAt int         `json:"expires_at"`
}

func (w SanctumWard) Valid() bool {
	return w.Cast != uuid.Nil && w.Caster != uuid.Nil && w.Cube.Valid() && w.StartedAt >= 0 && w.ExpiresAt-w.StartedAt == PrivateSanctumSeconds
}

func (w SanctumWard) Live(now int) bool {
	return w.Valid() && w.StartedAt <= now && now < w.ExpiresAt
}

func (c SanctumCube) Description() string {
	return fmt.Sprintf("%d-foot cube, from %v to %v in the scene frame", c.Side, c.Corner, c.Opposite())
}
