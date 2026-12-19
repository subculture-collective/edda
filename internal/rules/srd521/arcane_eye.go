package srd521

import (
	"strings"

	"github.com/google/uuid"
)

const (
	ArcaneEyeSpell      = "arcane-eye"
	ArcaneEyeMove       = "move-eye"
	ArcaneEyePerceive   = ClairvoyancePerceive
	ArcaneEyeStateKey   = "srd521_arcane_eye"
	ArcaneEyeRulingKey  = "srd521_arcane_eye_ruling"
	ArcaneEyeRange      = 30
	ArcaneEyeDarkvision = 30
	ArcaneEyeSeconds    = 3600
)

// ArcaneEyeSensor records the private, invulnerable sensor created by one
// particular Concentration. It is deliberately neither an NPC nor an item.
type ArcaneEyeSensor struct {
	Cast      uuid.UUID   `json:"cast_id"`
	Caster    uuid.UUID   `json:"caster_id"`
	Location  uuid.UUID   `json:"location_id"`
	StartedAt int         `json:"started_at"`
	ExpiresAt int         `json:"expires_at"`
	Moves     int         `json:"moves"`
	Routes    []uuid.UUID `json:"routes,omitempty"`
}

func (s ArcaneEyeSensor) Live(actor uuid.UUID, c *Concentration, now int) bool {
	return s.Cast != uuid.Nil && s.Caster == actor && s.Location != uuid.Nil && s.StartedAt >= 0 && s.ExpiresAt-s.StartedAt == ArcaneEyeSeconds && c != nil && c.ID == s.Cast.String() && c.Spell == ArcaneEyeSpell && c.StartedAt == s.StartedAt && c.ExpiresAt == s.ExpiresAt && now >= s.StartedAt && now < s.ExpiresAt
}

// ArcaneEyeRuling names only the current source-permitted visual observation
// and one bounded route. It never authorizes sound, creature facts or a map.
type ArcaneEyeRuling struct {
	Cast          uuid.UUID `json:"cast_id,omitempty"`
	Route         uuid.UUID `json:"route_id,omitempty"`
	Location      uuid.UUID `json:"location_id"`
	DistanceFeet  *int      `json:"distance_feet"`
	SolidBarrier  *bool     `json:"solid_barrier,omitempty"`
	OpeningInches *float64  `json:"opening_inches,omitempty"`
	SightFeet     *int      `json:"sight_feet,omitempty"`
	Light         string    `json:"light"`
	Obscurement   string    `json:"obscurement"`
	Visible       bool      `json:"visible"`
	Observation   string    `json:"visual_observation,omitempty"`
}

func (r ArcaneEyeRuling) Valid(initial bool) bool {
	if r.Location == uuid.Nil || initial != (r.Cast == uuid.Nil) || r.DistanceFeet == nil || *r.DistanceFeet < 0 || *r.DistanceFeet > ArcaneEyeRange {
		return false
	}
	if initial && !r.Visible {
		return false
	}
	if r.Route != uuid.Nil {
		if initial || r.SolidBarrier == nil || r.OpeningInches == nil || *r.OpeningInches < 0 || (*r.SolidBarrier && *r.OpeningInches < 1) {
			return false
		}
	} else if r.SolidBarrier != nil || r.OpeningInches != nil || (!initial && *r.DistanceFeet != 0) {
		return false
	}
	if r.Observation == "" {
		return true
	}
	return r.Visible && r.SightFeet != nil && ArcaneEyeSees(*r.SightFeet, r.Light, r.Obscurement) && strings.TrimSpace(r.Observation) != "" && len(r.Observation) <= 500
}

// ArcaneEyeSees applies the eye's 30-foot Darkvision to a GM-declared visual
// circumstance. The declaration itself still decides whether a fact is shown.
func ArcaneEyeSees(distance int, light, obscurement string) bool {
	if distance < 0 || (light != "bright" && light != "dim" && light != "dark") || (obscurement != "none" && obscurement != "light" && obscurement != "heavy") {
		return false
	}
	return obscurement != "heavy" && (light != "dark" || distance <= ArcaneEyeDarkvision)
}

var arcaneEyeSpells = []CohortSpell{{ID: ArcaneEyeSpell, Label: "Arcane Eye", Level: 4, Casting: CastingAction, Concentration: ArcaneEyeSeconds, RangeFeet: ArcaneEyeRange, Somatic: true, MaterialText: "a bit of bat fur"}}
