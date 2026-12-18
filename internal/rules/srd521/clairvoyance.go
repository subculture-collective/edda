package srd521

import (
	"fmt"
	"github.com/google/uuid"
)

const (
	ClairvoyanceSpell     = "clairvoyance"
	ClairvoyanceRulingKey = "srd521_clairvoyance_location"
	ClairvoyanceSensorKey = "srd521_clairvoyance_sensor"
	ClairvoyanceSeeing    = "seeing"
	ClairvoyanceHearing   = "hearing"
	ClairvoyanceRangeFeet = 5280
	ClairvoyanceSeconds   = 600
)

type ClairvoyanceRuling struct {
	Profile        string    `json:"profile"`
	CasterLocation uuid.UUID `json:"caster_location_id"`
	Destination    uuid.UUID `json:"destination_id"`
	DistanceFeet   *int      `json:"distance_feet"`
	Familiarity    string    `json:"familiarity"`
	Door           uuid.UUID `json:"door_id,omitempty"`
}

func (r ClairvoyanceRuling) Valid(location uuid.UUID) bool {
	return r.Profile == "clairvoyance-location-v1" && location != uuid.Nil && r.CasterLocation == location && r.Destination != uuid.Nil && r.DistanceFeet != nil && *r.DistanceFeet >= 0 && *r.DistanceFeet <= ClairvoyanceRangeFeet &&
		((r.Familiarity == "seen" || r.Familiarity == "visited") && r.Door == uuid.Nil || r.Familiarity == "obvious-behind-door" && r.Door != uuid.Nil && r.Destination != r.CasterLocation)
}
func ClairvoyanceFocus(mode string) string {
	switch mode {
	case ClairvoyanceSeeing:
		return "glass-eye"
	case ClairvoyanceHearing:
		return "jeweled-horn"
	}
	return ""
}

// ClairvoyanceSensor is a private source-owned sensor, not a creature or
// object. Its location is fixed at manifestation, never taken from a new
// ruling; no encounter move, damage, or item transfer can target it.
type ClairvoyanceSensor struct {
	Cast        uuid.UUID `json:"cast_id"`
	Caster      uuid.UUID `json:"caster_id"`
	Destination uuid.UUID `json:"destination_id"`
	Mode        string    `json:"mode"`
	StartedAt   int       `json:"started_at"`
	ExpiresAt   int       `json:"expires_at"`
}

func (s ClairvoyanceSensor) Valid() bool {
	return s.Cast != uuid.Nil && s.Caster != uuid.Nil && s.Destination != uuid.Nil && ClairvoyanceFocus(s.Mode) != "" && s.StartedAt >= 0 && s.ExpiresAt-s.StartedAt == ClairvoyanceSeconds
}
func (s ClairvoyanceSensor) Live(actor uuid.UUID, c *Concentration, now int) bool {
	return s.Valid() && s.Caster == actor && c != nil && c.ID == s.Cast.String() && c.Spell == ClairvoyanceSpell && c.StartedAt == s.StartedAt && c.ExpiresAt == s.ExpiresAt && now >= s.StartedAt && now < s.ExpiresAt
}
func DecodeClairvoyanceSensor(raw []byte, actor uuid.UUID, c *Concentration, now int) (*ClairvoyanceSensor, error) {
	var s ClairvoyanceSensor
	found, err := strictKey(raw, ClairvoyanceSensorKey, &s)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, nil
	}
	if !s.Valid() {
		return nil, fmt.Errorf("invalid Clairvoyance sensor")
	}
	if !s.Live(actor, c, now) {
		return nil, nil
	}
	return &s, nil
}
