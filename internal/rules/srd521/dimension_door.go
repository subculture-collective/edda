package srd521

import (
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
)

const (
	DimensionDoorSpell          = "dimension-door"
	DimensionDoorRange          = 500
	DimensionDoorCompanionRange = 5
	DimensionDoorForceDice      = 4
	DimensionDoorForceSides     = 6
	DimensionDoorOfferKey       = "srd521_dimension_door_offer"
	DimensionDoorConsentKey     = "srd521_dimension_door_consent"
)

// DoorVector is a GM-surveyed displacement in feet (east, north, up).
// An absent displacement is not the zero vector.
type DoorVector [3]int

func (x *DoorVector) UnmarshalJSON(raw []byte) error {
	var values []*int
	if err := json.Unmarshal(raw, &values); err != nil || len(values) != 3 {
		return fmt.Errorf("expected exactly three integer offsets")
	}
	for i, v := range values {
		if v == nil {
			return fmt.Errorf("missing surveyed offset")
		}
		x[i] = *v
	}
	return nil
}

func (x DoorVector) Within(feet int) bool {
	squares := 0
	for _, v := range x {
		if v < -feet || v > feet {
			return false
		}
		squares += v * v
	}
	return squares <= feet*feet
}

type DimensionDoorCompanion struct {
	Actor       uuid.UUID       `json:"actor_id"`
	Arrival     uuid.UUID       `json:"arrival_id"`
	FromCaster  *DoorVector     `json:"origin_offset"`
	FromArrival *DoorVector     `json:"arrival_offset"`
	Free        *bool           `json:"unoccupied_arrival,omitempty"`
	Fill        *DoorObjectFill `json:"object_fill,omitempty"`
}

type DimensionDoorRuling struct {
	Actor     uuid.UUID               `json:"actor_id"`
	Origin    uuid.UUID               `json:"origin_id"`
	Arrival   uuid.UUID               `json:"arrival_id"`
	Revision  string                  `json:"pose_revision"`
	Mode      string                  `json:"destination_mode"`
	Offset    *DoorVector             `json:"offset"`
	Free      *bool                   `json:"unoccupied_arrival,omitempty"`
	Fill      *DoorObjectFill         `json:"object_fill,omitempty"`
	Companion *DimensionDoorCompanion `json:"companion,omitempty"`
}

func (r DimensionDoorRuling) Valid() bool {
	if r.Actor == uuid.Nil || r.Origin == uuid.Nil || r.Arrival == uuid.Nil || r.Origin == r.Arrival ||
		r.Revision == "" || r.Offset == nil || *r.Offset == (DoorVector{}) || !r.Offset.Within(DimensionDoorRange) || !validDoorArrival(r.Free, r.Fill) {
		return false
	}
	switch r.Mode {
	case "seen", "visualized", "mapped":
	default:
		return false
	}
	if p := r.Companion; p != nil {
		return p.Actor != uuid.Nil && p.Actor != r.Actor && p.Arrival != uuid.Nil && p.Arrival != r.Origin && p.Arrival != r.Arrival &&
			p.FromCaster != nil && *p.FromCaster != (DoorVector{}) && p.FromCaster.Within(DimensionDoorCompanionRange) &&
			p.FromArrival != nil && *p.FromArrival != (DoorVector{}) && p.FromArrival.Within(DimensionDoorCompanionRange) &&
			validDoorArrival(p.Free, p.Fill) && (p.Fill == nil) == (r.Fill == nil)
	}
	return true
}

// DoorObjectFill is a GM-only survey of actual objects at this exact point.
// It is never inferred from an object's presence or approximate dimensions.
type DoorObjectFill struct {
	Complete *bool       `json:"completely_filled"`
	Objects  []uuid.UUID `json:"object_ids"`
}

func validDoorArrival(free *bool, fill *DoorObjectFill) bool {
	if fill == nil {
		return free != nil && *free
	}
	if free != nil || fill.Complete == nil || fill.Objects == nil || len(fill.Objects) > 16 || (*fill.Complete && len(fill.Objects) == 0) {
		return false
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range fill.Objects {
		if id == uuid.Nil || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

// RollDoorCollision is each traveler's independent Force packet.
func RollDoorCollision(d Dice) (DamageRoll, error) {
	if d == nil {
		return DamageRoll{}, fmt.Errorf("dice required")
	}
	r := DamageRoll{Type: "force"}
	for i := 0; i < DimensionDoorForceDice; i++ {
		face := d.Intn(DimensionDoorForceSides) + 1
		if face < 1 || face > DimensionDoorForceSides {
			return DamageRoll{}, fmt.Errorf("invalid collision die")
		}
		r.Dice = append(r.Dice, face)
		r.Total += face
	}
	return r, nil
}

type DoorCollisionDamage struct {
	Traveler      string           `json:"traveler"`
	Rolled        DamageRoll       `json:"rolled"`
	Taken         *int             `json:"damage_taken,omitempty"`
	Concentration []*EffectReceipt `json:"concentration,omitempty"`
}

// DimensionDoorReceipt records the exact resolved scene choices privately.
type DimensionDoorReceipt struct {
	Offer            uuid.UUID             `json:"offer_id"`
	Origin           uuid.UUID             `json:"origin_id"`
	Arrival          uuid.UUID             `json:"arrival_id"`
	Mode             string                `json:"destination_mode"`
	Offset           DoorVector            `json:"offset"`
	Companion        *uuid.UUID            `json:"companion_id,omitempty"`
	CompanionArrival *uuid.UUID            `json:"companion_arrival_id,omitempty"`
	Failed           bool                  `json:"failed,omitempty"`
	Collision        []DoorCollisionDamage `json:"collision,omitempty"`
}
