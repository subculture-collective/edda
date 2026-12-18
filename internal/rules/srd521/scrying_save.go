package srd521

import (
	"fmt"
	"github.com/google/uuid"
	"slices"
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
}

func (r ScryingRuling) Modifier() (int, bool) {
	know, ok := map[string]int{"secondhand": 5, "firsthand": 0, "extensive": -5}[r.Knowledge]
	if !ok {
		return 0, false
	}
	connection, ok := map[string]int{"none": 0, "likeness": -2, "possession": -4, "body-part": -10}[r.Connection]
	return know + connection, ok && ((r.Connection == "none") == (r.ConnectionItem == uuid.Nil))
}
func (r ScryingRuling) Validate(location uuid.UUID) error {
	_, ok := r.Modifier()
	if r.Profile != "scrying-subject-v1" || location == uuid.Nil || r.CasterLocation != location || r.Target == uuid.Nil || r.TargetLocation == uuid.Nil || r.SamePlane == nil || !ok {
		return fmt.Errorf("invalid Scrying subject facts")
	}
	return nil
}
func ScryingFocusIdentity(id string) bool {
	return slices.Contains([]string{"scrying-focus", "crystal-ball", "mirror", "water-filled-font"}, id)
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
}
