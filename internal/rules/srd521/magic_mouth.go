package srd521

import (
	"fmt"
	"github.com/google/uuid"
	"strings"
	"unicode"
)

const MagicMouthSpell = "magic-mouth"
const MagicMouthRulingKey = "srd521_magic_mouth_declaration"
const MagicMouthItemKey = "srd521_magic_mouth_messages"
const MagicMouthJadeID = "jade-dust"
const MagicMouthJadeGP = 10
const MagicMouthObserveKey = "srd521_magic_mouth_observation"
const MagicMouthEventsKey = "srd521_magic_mouth_events"
const MagicMouthTrigger = "observe-trigger"

// MagicMouthDeclaration is a GM-attested spoken casting declaration for one
// actual visible object and its future visual or audible trigger. It does not
// assert that the trigger has happened or that anyone has heard the message.
type MagicMouthDeclaration struct {
	Profile         string           `json:"profile"`
	Location        uuid.UUID        `json:"location_id"`
	Object          uuid.UUID        `json:"object_id"`
	Distance        *int             `json:"distance_feet"`
	Visible         *bool            `json:"visible"`
	CarriedByOther  *bool            `json:"carried_by_other"`
	Spoken          *bool            `json:"spoken"`
	Message         string           `json:"message"`
	DeliverySeconds int              `json:"delivery_seconds"`
	TriggerSense    string           `json:"trigger_sense"`
	Trigger         string           `json:"trigger"`
	Repeat          *bool            `json:"repeat"`
	Playback        *MagicMouthVoice `json:"playback,omitempty"`
}

func plainMouthText(s string, max int) bool {
	return len(s) > 0 && len(s) <= max && strings.TrimSpace(s) == s && !strings.ContainsFunc(s, unicode.IsControl)
}
func (d MagicMouthDeclaration) Validate(location uuid.UUID) error {
	if d.Playback != nil && !d.Playback.Valid() {
		return fmt.Errorf("invalid Magic Mouth playback declaration")
	}
	if d.Profile != "magic-mouth-declaration-v1" || location == uuid.Nil || d.Location != location || d.Object == uuid.Nil || d.Distance == nil || *d.Distance < 0 || d.Visible == nil || d.CarriedByOther == nil || d.Spoken == nil || !*d.Spoken || !plainMouthText(d.Message, 2048) || len(strings.Fields(d.Message)) > 25 || d.DeliverySeconds < 1 || d.DeliverySeconds > 600 || (d.TriggerSense != "visual" && d.TriggerSense != "audible") || !plainMouthText(d.Trigger, 2048) || d.Repeat == nil {
		return fmt.Errorf("invalid spoken Magic Mouth declaration")
	}
	return nil
}
func (d MagicMouthDeclaration) Eligible() bool {
	return d.Distance != nil && *d.Distance <= 30 && d.Visible != nil && *d.Visible && d.CarriedByOther != nil && !*d.CarriedByOther
}

type MagicMouthMark struct {
	CastID      uuid.UUID             `json:"cast_id"`
	Caster      uuid.UUID             `json:"caster_id"`
	StartedAt   int                   `json:"started_at"`
	Declaration MagicMouthDeclaration `json:"declaration"`
}

func (m MagicMouthMark) Valid() bool {
	return m.CastID != uuid.Nil && m.Caster != uuid.Nil && m.StartedAt >= 0 && m.Declaration.Validate(m.Declaration.Location) == nil && m.Declaration.Eligible()
}
func DecodeMagicMouthMarks(raw []byte) ([]MagicMouthMark, error) {
	var marks []MagicMouthMark
	_, err := strictKey(raw, MagicMouthItemKey, &marks)
	if err != nil {
		return nil, err
	}
	seen := map[uuid.UUID]bool{}
	for _, m := range marks {
		if !m.Valid() || seen[m.CastID] {
			return nil, fmt.Errorf("invalid Magic Mouth implant")
		}
		seen[m.CastID] = true
	}
	return marks, nil
}

// MagicMouthVoice is the GM-attested casting-time spoken volume and appearance
// of the actual object. The voice's identity is the existing mark caster.
type MagicMouthVoice struct {
	Volume    string `json:"spoken_volume"`
	MouthLike *bool  `json:"mouth_like"`
}

func (v *MagicMouthVoice) Valid() bool {
	return v != nil && plainMouthText(v.Volume, 120) && v.MouthLike != nil
}

// MagicMouthObservation is a specific GM-observed event. Distance is measured
// from the marked object, not its owner or the casting position.
type MagicMouthObservation struct {
	Event     uuid.UUID `json:"event_id"`
	Cast      uuid.UUID `json:"cast_id"`
	Object    uuid.UUID `json:"object_id"`
	Sense     string    `json:"sense"`
	Distance  *int      `json:"object_distance_feet"`
	Perceived *bool     `json:"perceived_from_object"`
	Matches   *bool     `json:"matches_trigger"`
	Heard     *bool     `json:"witness_heard"`
}

func (o MagicMouthObservation) Valid() bool {
	return o.Event != uuid.Nil && o.Cast != uuid.Nil && o.Object != uuid.Nil &&
		(o.Sense == "visual" || o.Sense == "audible") && o.Distance != nil && *o.Distance >= 0 &&
		o.Perceived != nil && o.Matches != nil && o.Heard != nil
}
func (o MagicMouthObservation) Triggers(m MagicMouthMark) bool {
	return o.Valid() && m.Valid() && o.Cast == m.CastID && o.Object == m.Declaration.Object &&
		o.Sense == m.Declaration.TriggerSense && *o.Distance <= 30 && *o.Perceived && *o.Matches && m.Declaration.Playback.Valid()
}

type MagicMouthPlayback struct {
	Event    uuid.UUID `json:"event_id"`
	Cast     uuid.UUID `json:"cast_id"`
	Recited  bool      `json:"recited"`
	Ended    bool      `json:"ended"`
	Message  string    `json:"message,omitempty"`
	Voice    string    `json:"voice,omitempty"`
	Volume   string    `json:"volume,omitempty"`
	Position string    `json:"position,omitempty"`
	Seconds  int       `json:"spoken_seconds,omitempty"`
}

func DecodeMagicMouthEvents(raw []byte) (map[string]int, error) {
	var events map[string]int
	_, err := strictKey(raw, MagicMouthEventsKey, &events)
	if events == nil {
		events = map[string]int{}
	}
	return events, err
}
