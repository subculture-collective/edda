package srd521

import (
	"fmt"
	"slices"

	"github.com/google/uuid"
)

const PrivateSanctumSpell = "private-sanctum"
const PrivateSanctumStatus = "ward-status"
const PrivateSanctumExpand = "expand-cube"
const PrivateSanctumPermanentDays = 365
const PrivateSanctumSidePerSlot = 100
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
	if c.Location == uuid.Nil || c.Point == uuid.Nil || len(c.Corner) != 3 || c.Side < PrivateSanctumMinCube || c.Side > PrivateSanctumMaxCube+5*PrivateSanctumSidePerSlot {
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

// SanctumCubeForSlot expands the authorized base cube only for the chosen
// expansion mode, using the actual paid slot, never a synthetic slot.
func SanctumCubeForSlot(base SanctumCube, slot int, expand bool) (SanctumCube, bool) {
	if !base.Valid() || base.Side > PrivateSanctumMaxCube || slot < 4 || slot > 9 || expand && slot == 4 {
		return SanctumCube{}, false
	}
	if expand {
		base.Side += PrivateSanctumSidePerSlot * (slot - 4)
	}
	return base, base.Valid()
}

func (c SanctumCube) Footprint() string { return fmt.Sprintf("%s:%d", c.Point, c.Side) }

type SanctumWard struct {
	PaidSlot  int         `json:"paid_slot,omitempty"`
	BaseSide  int         `json:"base_side_feet,omitempty"`
	Expanded  bool        `json:"expanded,omitempty"`
	Days      int         `json:"consecutive_days,omitempty"`
	Permanent bool        `json:"until_dispelled,omitempty"`
	Cast      uuid.UUID   `json:"cast_id"`
	Caster    uuid.UUID   `json:"caster_id"`
	Cube      SanctumCube `json:"cube"`
	StartedAt int         `json:"started_at"`
	ExpiresAt int         `json:"expires_at"`
}

func (w SanctumWard) Valid() bool {
	if w.Cast == uuid.Nil || w.Caster == uuid.Nil || !w.Cube.Valid() || w.StartedAt < 0 {
		return false
	}
	// A #1943 level-4 ward is real prior history with one casting day.
	if w.PaidSlot == 0 && w.Days == 0 && w.BaseSide == 0 && !w.Permanent && !w.Expanded {
		return w.Cube.Side <= PrivateSanctumMaxCube && w.ExpiresAt-w.StartedAt == PrivateSanctumSeconds
	}
	base := w.Cube
	base.Side = w.BaseSide
	cube, ok := SanctumCubeForSlot(base, w.PaidSlot, w.Expanded)
	return ok && cube.Side == w.Cube.Side && w.Days >= 1 && w.Days <= PrivateSanctumPermanentDays &&
		w.Permanent == (w.Days == PrivateSanctumPermanentDays) &&
		(w.Permanent && w.ExpiresAt == 0 || !w.Permanent && w.ExpiresAt-w.StartedAt == PrivateSanctumSeconds)
}

func (w SanctumWard) Live(now int) bool {
	return w.Valid() && w.StartedAt <= now && (w.Permanent || now < w.ExpiresAt)
}

// RenewSanctumWard counts distinct consecutive campaign dates on one exact
// footprint. A different cube never borrows the earlier ward's casting days.
func RenewSanctumWard(prior *SanctumWard, cast, caster uuid.UUID, base SanctumCube, slot int, expand bool, now int) (SanctumWard, error) {
	cube, ok := SanctumCubeForSlot(base, slot, expand)
	if !ok {
		return SanctumWard{}, fmt.Errorf("invalid Private Sanctum cube or slot")
	}
	w := SanctumWard{Cast: cast, Caster: caster, Cube: cube, StartedAt: now, ExpiresAt: now + PrivateSanctumSeconds, PaidSlot: slot, BaseSide: base.Side, Expanded: expand, Days: 1}
	if prior != nil {
		if !prior.Valid() || prior.Caster != caster || !prior.Cube.SamePoint(cube) || prior.Cube.Side != cube.Side || prior.StartedAt > now {
			return SanctumWard{}, fmt.Errorf("invalid Private Sanctum history")
		}
		days := max(1, prior.Days)
		switch {
		case prior.Permanent:
			w.Days = PrivateSanctumPermanentDays
		case prior.StartedAt/PrivateSanctumSeconds == now/PrivateSanctumSeconds:
			w.Days = days
		case prior.StartedAt/PrivateSanctumSeconds+1 == now/PrivateSanctumSeconds:
			w.Days = days + 1
		}
	}
	if w.Days == PrivateSanctumPermanentDays {
		w.Permanent = true
		w.ExpiresAt = 0
	}
	if !w.Valid() {
		return SanctumWard{}, fmt.Errorf("invalid Private Sanctum cast")
	}
	return w, nil
}

func (c SanctumCube) Description() string {
	return fmt.Sprintf("%d-foot cube, from %v to %v in the scene frame", c.Side, c.Corner, c.Opposite())
}
