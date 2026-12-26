package srd521

import (
	"fmt"
	"github.com/google/uuid"
	"slices"
	"strings"
	"time"
	"unicode"
)

const ScryingSpell = "scrying"
const ScryingRulingKey = "srd521_scrying_subject"
const ScryingAttemptsKey = "srd521_scrying_attempts"
const ScryingCooldownSeconds = 24 * 3600

// ScryingRuling binds only the caster's known subject and existing locations.
// It establishes same-plane and relationship facts, not a sensor or remote sight.
type ScryingRuling struct {
	Profile        string    `json:"profile"`
	CasterLocation uuid.UUID `json:"caster_location_id"`
	Target         uuid.UUID `json:"target_id"`
	TargetLocation uuid.UUID `json:"target_location_id"`
	SamePlane      *bool     `json:"same_plane"`
	Knowledge      string    `json:"knowledge"`
	Connection     string    `json:"connection"`
	ConnectionItem uuid.UUID `json:"connection_item_id"`
	SensorDistance *int      `json:"sensor_distance_feet,omitempty"`
}

func (r ScryingRuling) Modifier() (int, bool) {
	modifier, ok := ScryingModifier(r.Knowledge, r.Connection)
	return modifier, ok && ((r.Connection == "none") == (r.ConnectionItem == uuid.Nil))
}

// ScryingModifier is what the target adds to its save against Scrying for how well the
// caster knows it, and for what the caster has of it.
func ScryingModifier(knowledge, connection string) (int, bool) {
	know, known := map[string]int{"secondhand": 5, "firsthand": 0, "extensive": -5}[knowledge]
	has, tied := map[string]int{"none": 0, "likeness": -2, "possession": -4, "body-part": -10}[connection]
	return know + has, known && tied
}
func (r ScryingRuling) Validate(location uuid.UUID) error {
	_, ok := r.Modifier()
	if r.Profile != "scrying-subject-v1" || location == uuid.Nil || r.CasterLocation != location || r.Target == uuid.Nil || r.TargetLocation == uuid.Nil || r.SamePlane == nil || !ok || r.SensorDistance != nil && (*r.SensorDistance < 0 || *r.SensorDistance > 10) {
		return fmt.Errorf("invalid Scrying subject facts")
	}
	return nil
}

// ScryingFocusID is a mirror, font or other object made for Scrying.
const (
	ScryingFocusID = "scrying-focus"
	ScryingFocusGP = 1000
)

func ScryingFocusIdentity(id string) bool {
	return slices.Contains([]string{ScryingFocusID, "crystal-ball", "mirror", "water-filled-font"}, id)
}

type ScryingAttempt struct {
	CastID   uuid.UUID `json:"cast_id"`
	Target   uuid.UUID `json:"target_id"`
	At       int       `json:"at"`
	Modifier int       `json:"source_modifier"`
	Save     SaveRoll  `json:"private_save"`
}

func (a ScryingAttempt) Valid() bool {
	if a.CastID == uuid.Nil || a.Target == uuid.Nil || a.At < 0 || a.Modifier < -15 || a.Modifier > 5 || a.Save.DC < 1 || a.Save.Auto || len(a.Save.Dice) < 1 || len(a.Save.Dice) > 2 || a.Save.Success != (a.Save.Total >= a.Save.DC) {
		return false
	}
	kept := 0
	for _, d := range a.Save.Dice {
		if d < 1 || d > 20 {
			return false
		}
		kept = max(kept, d)
	}
	base := a.Save.Total - kept - a.Modifier
	return a.Save.Die == kept && base >= -10 && base <= 20
}
func DecodeScryingAttempts(raw []byte) ([]ScryingAttempt, error) {
	var attempts []ScryingAttempt
	_, err := strictKey(raw, ScryingAttemptsKey, &attempts)
	if err != nil {
		return nil, err
	}
	seen := map[uuid.UUID]bool{}
	for _, a := range attempts {
		if !a.Valid() || seen[a.CastID] {
			return nil, fmt.Errorf("invalid Scrying attempt history")
		}
		seen[a.CastID] = true
	}
	return attempts, nil
}
func ScryingBlocked(attempts []ScryingAttempt, target uuid.UUID, now int) bool {
	for _, a := range attempts {
		if a.Target == target && a.Save.Success && now < a.At+ScryingCooldownSeconds {
			return true
		}
	}
	return false
}

type ScryingReceipt struct {
	// The subject was already known to the caster. Never project the location,
	// target's save roll or modifier, nor any remote observation.
	Subject       string `json:"subject"`
	Outcome       string `json:"outcome"`
	SensorPending bool   `json:"sensor_pending,omitempty"`
	SensorActive  bool   `json:"sensor_active,omitempty"`
}

const (
	ScryingSensorKey = "srd521_scrying_sensor"
	ScryingViewKey   = "srd521_scrying_view"
	ScryingOrbKey    = "srd521_scrying_orb"
	ScryingObserve   = "observe"
)

type ScryingSensor struct {
	Cast                  uuid.UUID `json:"cast_id"`
	Caster                uuid.UUID `json:"caster_id"`
	Target                uuid.UUID `json:"target_id"`
	InitialCasterLocation uuid.UUID `json:"initial_caster_location_id"`
	InitialTargetLocation uuid.UUID `json:"initial_target_location_id"`
	RelativeDistance      int       `json:"relative_distance_feet"`
	StartedAt             int       `json:"started_at"`
	ExpiresAt             int       `json:"expires_at"`
}

func (s ScryingSensor) Valid() bool {
	return s.Cast != uuid.Nil && s.Caster != uuid.Nil && s.Target != uuid.Nil && s.InitialCasterLocation != uuid.Nil && s.InitialTargetLocation != uuid.Nil && s.RelativeDistance >= 0 && s.RelativeDistance <= 10 && s.StartedAt >= 0 && s.ExpiresAt-s.StartedAt == 600
}
func (s ScryingSensor) Live(caster uuid.UUID, c *Concentration, now int) bool {
	return s.Valid() && caster == s.Caster && c != nil && c.Spell == ScryingSpell && c.ID == s.Cast.String() && c.StartedAt == s.StartedAt && c.ExpiresAt == s.ExpiresAt && now >= s.StartedAt && now < s.ExpiresAt
}
func DecodeScryingSensor(raw []byte, caster uuid.UUID, c *Concentration, now int) (*ScryingSensor, error) {
	var s ScryingSensor
	found, err := strictKey(raw, ScryingSensorKey, &s)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, nil
	}
	if !s.Valid() {
		return nil, fmt.Errorf("invalid Scrying sensor")
	}
	if !s.Live(caster, c, now) {
		return nil, nil
	}
	attempts, err := DecodeScryingAttempts(raw)
	if err != nil {
		return nil, err
	}
	for _, a := range attempts {
		if a.CastID == s.Cast && a.Target == s.Target && a.At == s.StartedAt && !a.Save.Success {
			return &s, nil
		}
	}
	return nil, fmt.Errorf("Scrying sensor has no failed-save source")
}

type ScryingViewRuling struct {
	Cast           uuid.UUID `json:"cast_id"`
	CasterLocation uuid.UUID `json:"caster_location_id"`
	TargetLocation uuid.UUID `json:"target_location_id"`
	SamePlane      *bool     `json:"same_plane"`
	Seeing         string    `json:"seeing,omitempty"`
	Hearing        string    `json:"hearing,omitempty"`
}

func (v ScryingViewRuling) Valid() bool {
	valid := func(s string) bool {
		return s == strings.TrimSpace(s) && len([]rune(s)) <= 500 && !strings.ContainsFunc(s, unicode.IsControl)
	}
	return v.Cast != uuid.Nil && v.CasterLocation != uuid.Nil && v.TargetLocation != uuid.Nil && v.SamePlane != nil && *v.SamePlane && valid(v.Seeing) && valid(v.Hearing) && (v.Seeing != "" || v.Hearing != "")
}

type ScryingView struct {
	ScryingViewRuling
	At             int       `json:"at"`
	TargetRevision time.Time `json:"target_revision"`
}

type ScryingOrbAccess struct {
	ClairvoyanceOrbAccess
	TargetRevision time.Time `json:"target_revision"`
}

const (
	ScryingLocationChoice    = "location"
	ScryingLocationRulingKey = "srd521_scrying_location_ruling"
	ScryingLocationSensorKey = "srd521_scrying_location_sensor"
)

type ScryingLocationRuling struct {
	Profile        string    `json:"profile"`
	CasterLocation uuid.UUID `json:"caster_location_id"`
	Location       uuid.UUID `json:"location_id"`
	Seen           *bool     `json:"seen_before"`
	SamePlane      *bool     `json:"same_plane"`
}

func (r ScryingLocationRuling) Valid(casterLocation uuid.UUID) bool {
	return r.Profile == "scrying-seen-location-v1" && casterLocation != uuid.Nil && r.CasterLocation == casterLocation && r.Location != uuid.Nil && r.Seen != nil && *r.Seen && r.SamePlane != nil && *r.SamePlane
}

// ScryingLocationSensor is distinct from the creature's failed-save source.
// Its authorized seen location is permanently fixed for this one cast.
type ScryingLocationSensor struct {
	Cast                  uuid.UUID `json:"cast_id"`
	Caster                uuid.UUID `json:"caster_id"`
	InitialCasterLocation uuid.UUID `json:"initial_caster_location_id"`
	Location              uuid.UUID `json:"location_id"`
	StartedAt             int       `json:"started_at"`
	ExpiresAt             int       `json:"expires_at"`
}

func (s ScryingLocationSensor) Valid() bool {
	return s.Cast != uuid.Nil && s.Caster != uuid.Nil && s.InitialCasterLocation != uuid.Nil && s.Location != uuid.Nil && s.StartedAt >= 0 && s.ExpiresAt-s.StartedAt == 600
}
func (s ScryingLocationSensor) Live(caster uuid.UUID, c *Concentration, now int) bool {
	return s.Valid() && s.Caster == caster && c != nil && c.Spell == ScryingSpell && c.ID == s.Cast.String() && c.StartedAt == s.StartedAt && c.ExpiresAt == s.ExpiresAt && now >= s.StartedAt && now < s.ExpiresAt
}
func DecodeScryingLocationSensor(raw []byte, caster uuid.UUID, c *Concentration, now int) (*ScryingLocationSensor, error) {
	var s ScryingLocationSensor
	found, err := strictKey(raw, ScryingLocationSensorKey, &s)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, nil
	}
	if !s.Valid() {
		return nil, fmt.Errorf("invalid fixed Scrying location sensor")
	}
	if !s.Live(caster, c, now) {
		return nil, nil
	}
	return &s, nil
}
