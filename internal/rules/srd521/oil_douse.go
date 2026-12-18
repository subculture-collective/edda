package srd521

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"strings"
)

const OilDouseIdentity = "srd-5.2.1:content/items/oil/variant/standard"
const OilDouse = "oil-douse"
const OilCoatingKey = "srd521_oil_coating"
const OilDouseRange = 20
const OilDrySeconds = 60
const OilBonusFire = 5

func OilDouseDC(dexterity, proficiency int) int { return 8 + dexterity + proficiency }

type OilCoating struct {
	ActionID  uuid.UUID `json:"action_id"`
	CasterID  uuid.UUID `json:"caster_id"`
	StartedAt int       `json:"started_at"`
	ExpiresAt int       `json:"expires_at"`
}

func (c *OilCoating) Live(now int) bool { return c != nil && c.StartedAt <= now && now < c.ExpiresAt }
func DecodeOilCoating(raw []byte) (*OilCoating, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var c *OilCoating
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&c); err != nil || c == nil || c.ActionID == uuid.Nil || c.CasterID == uuid.Nil || c.StartedAt < 0 || c.ExpiresAt-c.StartedAt != OilDrySeconds {
		return nil, fmt.Errorf("invalid Oil coating")
	}
	return c, nil
}

type OilDouseReceipt struct {
	RulesVersion   string   `json:"rules_version"`
	Kind           string   `json:"kind"`
	Target         string   `json:"target"`
	Save           SaveRoll `json:"save"`
	Coated         bool     `json:"coated"`
	ExpiresAt      int      `json:"expires_at,omitempty"`
	QuantityBefore int      `json:"quantity_before"`
	QuantityAfter  int      `json:"quantity_after"`
	SourceIDs      []string `json:"source_ids"`
	Reason         string   `json:"reason"`
}

// WithBurningOil records the same fire damage instance's additive source
// after the existing damage owner has applied the actual resistance rules.
func WithBurningOil(r *ResistanceReceipt, before, after int) *ResistanceReceipt {
	if r == nil {
		r = &ResistanceReceipt{RulesVersion: "srd-5.2.1", Before: before, After: after, Applied: []ResistedDamage{}}
	}
	r.OilExtra = OilBonusFire
	r.SourceIDs = append(r.SourceIDs, OilDouseIdentity)
	r.Reason = strings.TrimSpace("Burning Oil adds 5 Fire damage before it dries. " + r.Reason)
	return r
}
