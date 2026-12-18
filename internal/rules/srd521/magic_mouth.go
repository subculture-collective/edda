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

// MagicMouthDeclaration is a GM-attested spoken casting declaration for one
// actual visible object and its future visual or audible trigger. It does not
// assert that the trigger has happened or that anyone has heard the message.
type MagicMouthDeclaration struct {
	Profile         string    `json:"profile"`
	Location        uuid.UUID `json:"location_id"`
	Object          uuid.UUID `json:"object_id"`
	Distance        *int      `json:"distance_feet"`
	Visible         *bool     `json:"visible"`
	CarriedByOther  *bool     `json:"carried_by_other"`
	Spoken          *bool     `json:"spoken"`
	Message         string    `json:"message"`
	DeliverySeconds int       `json:"delivery_seconds"`
	TriggerSense    string    `json:"trigger_sense"`
	Trigger         string    `json:"trigger"`
	Repeat          *bool     `json:"repeat"`
}

func plainMouthText(s string, max int) bool {
	return len(s) > 0 && len(s) <= max && strings.TrimSpace(s) == s && !strings.ContainsFunc(s, unicode.IsControl)
}
func (d MagicMouthDeclaration) Validate(location uuid.UUID) error {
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
