package srd521

import (
	"fmt"
	"github.com/google/uuid"
	"strings"
	"unicode"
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

// The retained foci: a glass eye to see and a jeweled horn to hear.
const (
	ClairvoyanceEyeID   = "glass-eye"
	ClairvoyanceHornID  = "jeweled-horn"
	ClairvoyanceFocusGP = 100
)

func ClairvoyanceFocus(mode string) string {
	switch mode {
	case ClairvoyanceSeeing:
		return ClairvoyanceEyeID
	case ClairvoyanceHearing:
		return ClairvoyanceHornID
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

const (
	ClairvoyancePerceive = "perceive"
	ClairvoyanceSwitch   = "switch-sense"
	ClairvoyanceViewKey  = "srd521_clairvoyance_view"
	ClairvoyanceOrbKey   = "srd521_clairvoyance_orb"
)

func ClairvoyanceFollowUp(choice string) bool {
	return choice == ClairvoyancePerceive || choice == ClairvoyanceSwitch
}
func OtherClairvoyanceSense(mode string) string {
	if mode == ClairvoyanceSeeing {
		return ClairvoyanceHearing
	}
	if mode == ClairvoyanceHearing {
		return ClairvoyanceSeeing
	}
	return ""
}

type ClairvoyanceViewRuling struct {
	Cast     uuid.UUID `json:"cast_id"`
	Location uuid.UUID `json:"location_id"`
	Seeing   string    `json:"seeing,omitempty"`
	Hearing  string    `json:"hearing,omitempty"`
}

func (v ClairvoyanceViewRuling) Valid() bool {
	valid := func(s string) bool {
		return s == strings.TrimSpace(s) && len([]rune(s)) <= 500 && !strings.ContainsFunc(s, unicode.IsControl)
	}
	return v.Cast != uuid.Nil && v.Location != uuid.Nil && valid(v.Seeing) && valid(v.Hearing) && (v.Seeing != "" || v.Hearing != "")
}

type ClairvoyanceView struct {
	ClairvoyanceViewRuling
	At int `json:"at"`
}

func (v ClairvoyanceView) For(s ClairvoyanceSensor, mode string, now int) string {
	if !v.Valid() || v.At != now || v.Cast != s.Cast || v.Location != s.Destination {
		return ""
	}
	if mode == ClairvoyanceSeeing {
		return v.Seeing
	}
	if mode == ClairvoyanceHearing {
		return v.Hearing
	}
	return ""
}

type ClairvoyanceOrbRuling struct {
	Caster      uuid.UUID `json:"caster_id"`
	Cast        uuid.UUID `json:"cast_id"`
	Location    uuid.UUID `json:"location_id"`
	Distance    *int      `json:"distance_feet"`
	ClearPath   *bool     `json:"clear_path"`
	Light       string    `json:"light"`
	Obscurement string    `json:"obscurement"`
}

func (r ClairvoyanceOrbRuling) Valid(location uuid.UUID) bool {
	return location != uuid.Nil && r.Location == location && r.Caster != uuid.Nil && r.Cast != uuid.Nil && r.Distance != nil && *r.Distance >= 0 && r.ClearPath != nil && (r.Light == "bright" || r.Light == "dim" || r.Light == "dark") && (r.Obscurement == "none" || r.Obscurement == "light" || r.Obscurement == "heavy")
}

type ClairvoyanceOrbAccess struct {
	ClairvoyanceOrbRuling
	At int `json:"at"`
}

// ClairvoyanceOrbSenses returns only actual source-bound visual spell effects,
// never a presumed ability to see all Invisible things.
func ClairvoyanceOrbSenses(effects []RangerEffect, observer string, distance, now int) (see, trueSight *RangerEffect) {
	if e, ok := governingRangerEffect(effects, SeeInvisibilitySpell, observer, now); ok {
		see = &e
	}
	if e, ok := governingRangerEffect(effects, TrueSeeingSpell, observer, now); ok && e.Potency >= distance && e.Potency > 0 {
		trueSight = &e
	}
	return
}
