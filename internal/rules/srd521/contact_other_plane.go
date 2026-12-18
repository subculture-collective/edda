package srd521

import (
	"fmt"
	"github.com/google/uuid"
	"strings"
)

const ContactOtherPlaneSpell = "contact-other-plane"
const ContactOtherPlaneSource = "srd-5.2.1:content/spells/contact-other-plane"
const ContactRulingKey = "srd521_contact_plane"
const ContactWindowKey = "srd521_contact_window"
const ContactRulingProfile = "contact-plane-v1"
const ContactDC = 15
const ContactWindowSeconds = 60
const ContactMaxQuestions = 5
const ContactDismiss = "dismiss-contact"
const ContactPatronChoice = "patron"
const FeatureContactPatron = "contact-patron"
const ContactPatronLevel = 9
const ContactPatronSource = prefix + "warlock/contact-patron"

type ContactQuestionRuling struct {
	ID             uuid.UUID `json:"id"`
	Question       string    `json:"question"`
	Answer         string    `json:"answer"`
	MisleadingWord bool      `json:"misleading_word,omitempty"`
}
type ContactRuling struct {
	Profile    string    `json:"profile"`
	EntityID   uuid.UUID `json:"entity_id"`
	EntityKind string    `json:"entity_kind"`
	// PatronID is the actor's patron identity explicitly bound by the campaign GM, not the player.
	PatronID   *uuid.UUID              `json:"patron_id,omitempty"`
	OtherPlane *bool                   `json:"other_plane"`
	Questions  []ContactQuestionRuling `json:"questions"`
}

func ContactQuestion(choice string) (uuid.UUID, bool) {
	raw, ok := strings.CutPrefix(choice, "ask-")
	id, err := uuid.Parse(raw)
	return id, ok && err == nil && id != uuid.Nil && id.String() == raw
}
func (r ContactRuling) Validate() error {
	if r.Profile != ContactRulingProfile || r.EntityID == uuid.Nil || r.OtherPlane == nil || !*r.OtherPlane || r.Questions == nil || len(r.Questions) > 20 {
		return fmt.Errorf("invalid contact ruling")
	}
	if r.PatronID != nil && *r.PatronID == uuid.Nil {
		return fmt.Errorf("invalid patron identity")
	}
	switch r.EntityKind {
	case "demigod", "long-dead-sage", "knowledgeable-entity":
	default:
		return fmt.Errorf("invalid contact entity")
	}
	seen := map[uuid.UUID]bool{}
	for _, q := range r.Questions {
		n := len(strings.Fields(q.Answer))
		if q.ID == uuid.Nil || seen[q.ID] || !DivinationAnswerValid(q.Question) || !DivinationAnswerValid(q.Answer) || n < 1 || (n > 1 && (!q.MisleadingWord || n > 10)) {
			return fmt.Errorf("invalid contact question")
		}
		seen[q.ID] = true
	}
	return nil
}
func (r ContactRuling) OwnPatron() bool {
	return r.PatronID != nil && *r.PatronID == r.EntityID && r.Validate() == nil
}
func (r ContactRuling) Select(id uuid.UUID) (ContactQuestionRuling, bool) {
	for _, q := range r.Questions {
		if q.ID == id {
			return q, true
		}
	}
	return ContactQuestionRuling{}, false
}

type ContactWindow struct {
	CastID    uuid.UUID `json:"cast_id"`
	EntityID  uuid.UUID `json:"entity_id"`
	StartedAt int       `json:"started_at"`
	ExpiresAt int       `json:"expires_at"`
	Asked     int       `json:"asked"`
}

func (w ContactWindow) Valid() bool {
	return w.CastID != uuid.Nil && w.EntityID != uuid.Nil && w.StartedAt >= 0 && w.ExpiresAt-w.StartedAt == ContactWindowSeconds && w.Asked >= 0 && w.Asked <= ContactMaxQuestions
}
func (w ContactWindow) Active(now int) bool {
	return w.Valid() && w.StartedAt <= now && now < w.ExpiresAt
}
func (w ContactWindow) Live(now int) bool { return w.Active(now) && w.Asked < ContactMaxQuestions }

// ContactWindowView is the caster-visible timing/count, not the private
// GM entity identity retained in ContactWindow.
type ContactWindowView struct {
	CastID    uuid.UUID `json:"cast_id"`
	StartedAt int       `json:"started_at"`
	ExpiresAt int       `json:"expires_at"`
	Asked     int       `json:"asked"`
}

func (w ContactWindow) PlayerView() *ContactWindowView {
	return &ContactWindowView{CastID: w.CastID, StartedAt: w.StartedAt, ExpiresAt: w.ExpiresAt, Asked: w.Asked}
}

type ContactReceipt struct {
	PatronAutomaticSuccess bool                      `json:"patron_automatic_success,omitempty"`
	PatronUses             *UsesChange               `json:"patron_uses,omitempty"`
	Save                   *CheckReceipt             `json:"save,omitempty"`
	DamageDice             []int                     `json:"damage_dice,omitempty"`
	RawDamage              int                       `json:"raw_damage,omitempty"`
	Damage                 int                       `json:"damage,omitempty"`
	TempHPAbsorbed         int                       `json:"temp_hp_absorbed,omitempty"`
	Resistance             *ResistanceReceipt        `json:"resistance,omitempty"`
	ZeroHP                 *ZeroHPReceipt            `json:"zero_hp,omitempty"`
	HPBefore               *int                      `json:"hp_before,omitempty"`
	HPAfter                *int                      `json:"hp_after,omitempty"`
	Incapacitated          *ConditionInstanceReceipt `json:"incapacitated,omitempty"`
	Window                 *ContactWindowView        `json:"window,omitempty"`
	Question               string                    `json:"question,omitempty"`
	Answer                 string                    `json:"answer,omitempty"`
}

func RollContactDamage(dice Dice) ([]int, int, error) {
	if dice == nil {
		return nil, 0, fmt.Errorf("dice required")
	}
	var rolls []int
	sum := 0
	for i := 0; i < 6; i++ {
		n := dice.Intn(6) + 1
		if n < 1 || n > 6 {
			return nil, 0, fmt.Errorf("invalid damage die")
		}
		rolls = append(rolls, n)
		sum += n
	}
	return rolls, sum, nil
}
