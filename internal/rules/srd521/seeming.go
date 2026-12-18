package srd521

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"strings"
)

const (
	SeemingStudy        = "study-seeming"
	SeemingTouch        = "touch-seeming"
	SeemingDismiss      = "dismiss-seeming"
	SeemingDiscernedKey = "srd521_seeming_discerned"
	SeemingAudienceKey  = "srd521_seeming_audiences"
	SeemingSpell        = "seeming"
	SeemingRulingKey    = "srd521_seeming_ruling"
	SeemingMarkKey      = "srd521_seeming_marks"
	SeemingObserve      = "observe-seeming"
	SeemingSeconds      = 8 * 60 * 60
	SeemingMaxWitnesses = 16
)

type SeemingRecipient struct {
	Recipient uuid.UUID      `json:"recipient_id"`
	Disguise  DisguiseRuling `json:"disguise"`
}
type SeemingRuling struct {
	Scene      uuid.UUID          `json:"scene"`
	Recipients []SeemingRecipient `json:"recipients"`
}

func (r SeemingRuling) Valid() bool {
	if r.Scene == uuid.Nil || len(r.Recipients) < 1 || len(r.Recipients) > SeemingMaxWitnesses {
		return false
	}
	seen := map[uuid.UUID]bool{}
	for _, d := range r.Recipients {
		if d.Recipient == uuid.Nil || seen[d.Recipient] || d.Disguise.Scene != r.Scene || !d.Disguise.Valid() {
			return false
		}
		seen[d.Recipient] = true
	}
	return true
}

type SeemingMark struct {
	Cast      uuid.UUID      `json:"cast_id"`
	Caster    uuid.UUID      `json:"caster_id"`
	Recipient uuid.UUID      `json:"recipient_id"`
	Start     int            `json:"start"`
	DC        int            `json:"dc"`
	Slot      int            `json:"slot"`
	Ruling    DisguiseRuling `json:"ruling"`
}

func (m SeemingMark) Live(now int) bool {
	return m.Cast != uuid.Nil && m.Caster != uuid.Nil && m.Recipient != uuid.Nil && m.Start >= 0 && now >= m.Start && now-m.Start < SeemingSeconds && m.DC >= 1 && m.DC <= 40 && m.Slot >= 5 && m.Slot <= 9 && m.Ruling.Valid()
}
func (m SeemingMark) Digest() string {
	raw, _ := json.Marshal(m)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

type SeemingCastReceipt struct {
	Cast    uuid.UUID     `json:"cast_id"`
	End     int           `json:"expires_at"`
	Digests []string      `json:"recipient_digests"`
	Saves   []SeemingSave `json:"saves,omitempty"`
}

type SeemingDie struct {
	Sides int `json:"sides"`
	Face  int `json:"face"`
}
type SeemingSave struct {
	Recipient uuid.UUID    `json:"recipient_id"`
	Dice      []SeemingDie `json:"dice"`
	Saved     bool         `json:"saved"`
}

func SeemingStudyEntry(recipient uuid.UUID) string { return SeemingStudy + ":" + recipient.String() }
func ParseSeemingStudy(entry string) (uuid.UUID, bool) {
	v, ok := strings.CutPrefix(entry, SeemingStudy+":")
	id, err := uuid.Parse(v)
	return id, ok && err == nil && id != uuid.Nil
}
func SeemingObservationTarget(kind, entry string) (uuid.UUID, bool, bool) {
	if kind == AbilityCheck {
		id, ok := ParseSeemingStudy(entry)
		return id, ok, false
	}
	if kind == SeemingTouch {
		id, err := uuid.Parse(entry)
		return id, err == nil && id != uuid.Nil, true
	}
	return uuid.Nil, false, false
}

type SeemingDiscerned struct {
	Cast      uuid.UUID `json:"cast_id"`
	Recipient uuid.UUID `json:"recipient_id"`
	Action    uuid.UUID `json:"action_id"`
	End       int       `json:"expires_at"`
}
type SeemingInspectionReceipt struct {
	Cast        uuid.UUID     `json:"cast_id"`
	Recipient   uuid.UUID     `json:"recipient_id"`
	Discerned   bool          `json:"discerned"`
	OutcomeText string        `json:"outcome_text"`
	Check       *CheckReceipt `json:"check,omitempty"`
}
type SeemingDismissReceipt struct {
	Kind   string    `json:"kind"`
	Cast   uuid.UUID `json:"cast_id"`
	Caster uuid.UUID `json:"caster_id"`
	Count  int       `json:"recipient_count"`
}
