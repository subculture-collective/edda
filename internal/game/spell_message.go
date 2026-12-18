package game

import (
	"encoding/json"
	"strings"
	"unicode"

	"github.com/google/uuid"
)

const MessageStateKey = "srd521_spell_message"

type MessagePathInput struct {
	Recipient   uuid.UUID `json:"recipient_id"`
	Distance    *int      `json:"distance_feet"`
	Silence     *bool     `json:"magical_silence"`
	Barrier     string    `json:"barrier"`
	Inches      *int      `json:"barrier_inches"`
	Familiar    *bool     `json:"familiar"`
	KnownBeyond *bool     `json:"known_beyond"`
}

func (p MessagePathInput) Valid() bool {
	if p.Recipient == uuid.Nil || p.Distance == nil || *p.Distance < 0 || *p.Distance > 1000000 ||
		p.Silence == nil || p.Inches == nil || *p.Inches < 0 || *p.Inches > 1000000 || p.Familiar == nil || p.KnownBeyond == nil {
		return false
	}
	switch p.Barrier {
	case "open":
		return *p.Inches == 0
	case "stone", "metal", "wood", "lead", "other-solid":
		return *p.Inches > 0
	}
	return false
}

func (p MessagePathInput) Passes() bool {
	if !p.Valid() || *p.Silence || *p.Distance > 120 {
		return false
	}
	switch p.Barrier {
	case "open":
		return true
	case "lead":
		return false
	case "stone", "metal", "wood":
		if *p.Inches >= 12 {
			return false
		}
	}
	return *p.Familiar && *p.KnownBeyond
}

func ValidWhisper(s string) bool {
	return s != "" && strings.TrimSpace(s) == s && len([]rune(s)) <= 500 && !strings.ContainsFunc(s, unicode.IsControl)
}

type MessagePath struct {
	MessagePathInput
	Scene uuid.UUID `json:"scene"`
	At    int       `json:"at"`
}

type MessageDelivery struct {
	Cast      uuid.UUID `json:"cast_id"`
	Recipient uuid.UUID `json:"recipient_id"`
	Scene     uuid.UUID `json:"scene"`
	SentAt    int       `json:"sent_at"`
	ExpiresAt int       `json:"expires_at"`
	Whisper   string    `json:"whisper"`
	Reply     string    `json:"reply,omitempty"`
}

type MessageState struct {
	Path  *MessagePath     `json:"path,omitempty"`
	Draft string           `json:"draft,omitempty"`
	Last  *MessageDelivery `json:"delivery,omitempty"`
}

func ReadMessageState(stats []byte) MessageState {
	var data struct {
		Message MessageState `json:"srd521_spell_message"`
	}
	if json.Unmarshal(stats, &data) != nil {
		return MessageState{}
	}
	return data.Message
}
