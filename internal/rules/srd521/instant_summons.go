package srd521

import (
	"fmt"
	"github.com/google/uuid"
	"slices"
)

const InstantSummonsSpell = "instant-summons"
const InstantSummonsSource = prefix + "spells/instant-summons"
const InstantSummonsRulingKey = "srd521_instant_summons_touch"
const InstantSummonsObjectKey = "srd521_instant_summons_marks"
const InstantSummonsGemKey = "srd521_instant_summons_sapphire"
const InstantSummonsSapphireID = "sapphire"
const InstantSummonsMinGP = 1000
const InstantSummonsMaxPounds = 10
const InstantSummonsMaxInches = 72

// SummonsCrush is the later use of Instant Summons: speaking the object's name and
// crushing its sapphire.
const SummonsCrush = "crush-summons"

// SummonsWhereKey holds the ruling on who has a marked object that is not in any
// character's inventory.
const SummonsWhereKey = "srd521_instant_summons_where"

// SummonsItemTouch says how long the caster can touch something it carries, and whether
// without a break.
type SummonsItemTouch struct {
	ItemID     uuid.UUID `json:"item_id"`
	Seconds    *int      `json:"touch_seconds"`
	Continuous *bool     `json:"continuous"`
}

type SummonsObjectTouch struct {
	Touch         SummonsItemTouch `json:"touch"`
	LongestInches *int             `json:"longest_inches"`
}
type SummonsTouchRuling struct {
	Profile   string               `json:"profile"`
	Location  uuid.UUID            `json:"location_id"`
	Sapphires []SummonsItemTouch   `json:"sapphires"`
	Objects   []SummonsObjectTouch `json:"objects"`
}

func (r SummonsTouchRuling) Validate(location uuid.UUID) error {
	if r.Profile != "instant-summons-touch-v1" || location == uuid.Nil || r.Location != location || len(r.Sapphires) < 1 || len(r.Sapphires) > 20 || len(r.Objects) < 1 || len(r.Objects) > 20 {
		return fmt.Errorf("invalid Instant Summons touch ruling")
	}
	ids := map[uuid.UUID]bool{}
	add := func(t SummonsItemTouch) bool {
		if t.ItemID == uuid.Nil || ids[t.ItemID] || t.Continuous == nil || t.Seconds == nil || *t.Seconds < 0 {
			return false
		}
		ids[t.ItemID] = true
		return true
	}
	for _, t := range r.Sapphires {
		if !add(t) {
			return fmt.Errorf("invalid sapphire touch")
		}
	}
	for _, o := range r.Objects {
		if !add(o.Touch) || o.LongestInches == nil || *o.LongestInches <= 0 {
			return fmt.Errorf("invalid object dimensions or touch")
		}
	}
	return nil
}
func SummonsTouchValid(t SummonsItemTouch, seconds int) bool {
	return t.Continuous != nil && *t.Continuous && t.Seconds != nil && *t.Seconds >= seconds
}
func SummonsObjectEligible(t SummonsObjectTouch, w Pounds, seconds int) bool {
	return SummonsTouchValid(t.Touch, seconds) && t.LongestInches != nil && *t.LongestInches > 0 && *t.LongestInches <= InstantSummonsMaxInches && w.Numerator > 0 && w.Denominator > 0 && !w.Over(InstantSummonsMaxPounds)
}

type InstantSummonsMark struct {
	CastID        uuid.UUID `json:"cast_id"`
	Caster        uuid.UUID `json:"caster_id"`
	Object        uuid.UUID `json:"object_id"`
	Sapphire      uuid.UUID `json:"sapphire_id"`
	Name          string    `json:"object_name"`
	StartedAt     int       `json:"started_at"`
	Weight        Pounds    `json:"weight"`
	LongestInches int       `json:"longest_inches"`
	SapphireGP    int       `json:"sapphire_gp"`
}

func (m InstantSummonsMark) Valid() bool {
	return m.CastID != uuid.Nil && m.Caster != uuid.Nil && m.Object != uuid.Nil && m.Sapphire != uuid.Nil && m.Object != m.Sapphire && m.Name != "" && m.StartedAt >= 0 && m.Weight.Numerator > 0 && m.Weight.Denominator > 0 && !m.Weight.Over(InstantSummonsMaxPounds) && m.LongestInches > 0 && m.LongestInches <= InstantSummonsMaxInches && m.SapphireGP >= InstantSummonsMinGP
}
func DecodeSummonsMarks(raw []byte) ([]InstantSummonsMark, error) {
	var marks []InstantSummonsMark
	_, err := strictKey(raw, InstantSummonsObjectKey, &marks)
	if err != nil {
		return nil, err
	}
	for i, m := range marks {
		if !m.Valid() || slices.ContainsFunc(marks[:i], func(o InstantSummonsMark) bool { return o.CastID == m.CastID || o.Sapphire == m.Sapphire }) {
			return nil, fmt.Errorf("invalid Instant Summons marks")
		}
	}
	return marks, nil
}

// HeldSummonsReceipt is what crushing a sapphire did: the object came back to the
// caster's hand, or another creature has it, and the caster learns who and where.
type HeldSummonsReceipt struct {
	Object   string `json:"object"`
	Returned bool   `json:"returned,omitempty"`
	Carrier  string `json:"carrier,omitempty"`
	Location string `json:"location,omitempty"`
}
