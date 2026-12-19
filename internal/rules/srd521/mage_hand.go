package srd521

import "github.com/google/uuid"

const (
	// MageHandSource identifies the pinned Mage Hand spell record.
	MageHandSource = prefix + "spells/mage-hand"
	// MageHandSeconds is the spell's one-minute duration.
	MageHandSeconds = 60
	// MageHandRange is both its initial range and the distance beyond which it ends.
	MageHandRange = 30
	// MageHandMoveFeet is the distance one Magic action can move the hand.
	MageHandMoveFeet = 30
	// MageHandWeightPounds is the most the hand can carry.
	MageHandWeightPounds = 10
	// MageHandManifest casts a hand at its ruled point.
	MageHandManifest = "manifest"
	// MageHandUse casts a hand and performs one ruled manipulation as part of the cast.
	MageHandUse = "use"
	// MageHandMarkKey stores the live hand on its caster's sheet.
	MageHandMarkKey = "srd521_mage_hand"
)

// MageHandMark records the only live hand that belongs to a caster. It is
// deliberately independent of Concentration, because Mage Hand does not use
// Concentration.
type MageHandMark struct {
	Cast     uuid.UUID `json:"cast"`
	Caster   uuid.UUID `json:"caster"`
	Location uuid.UUID `json:"location_id"`
	Start    int       `json:"start"`
	End      int       `json:"end"`
	Distance int       `json:"distance_feet"`
	// Clock is the latest non-encounter spell clock that may control this hand.
	Clock int `json:"clock"`
	// Encounter and Round bind a controlled hand to a later turn in one combat.
	Encounter uuid.UUID `json:"encounter_id,omitempty"`
	Round     int       `json:"round,omitempty"`
}

// Live reports whether the mark is still this caster's hand at their current
// location and within the spell's stated distance.
func (m MageHandMark) Live(caster uuid.UUID, location *uuid.UUID, now, distance int) bool {
	return m.Cast != uuid.Nil && m.Caster == caster && location != nil && m.Location == *location &&
		m.Start <= now && now < m.End && m.End-m.Start == MageHandSeconds &&
		m.Distance >= -MageHandRange && m.Distance <= MageHandRange && distance >= -MageHandRange && distance <= MageHandRange
}

// MageHandReceipt is the public, replay-safe result of making or controlling
// a Mage Hand. Object facts remain server-only.
type MageHandReceipt struct {
	Cast      uuid.UUID `json:"cast"`
	End       int       `json:"end"`
	Distance  int       `json:"distance_feet"`
	Operation string    `json:"operation,omitempty"`
	ObjectID  uuid.UUID `json:"object_id,omitempty"`
}
