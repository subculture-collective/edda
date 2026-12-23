package srd521

import (
	"fmt"
	"github.com/google/uuid"
	"strings"
)

const IdentifySpell = "identify"
const IdentifyTouchKey = "srd521_identify_touch"
const IdentifyTouchProfile = "identify-touch-v1"
const IdentifyPearlID = "pearl"
const IdentifyPearlGP = 100

type IdentifyTouch struct {
	ItemID     uuid.UUID `json:"item_id"`
	Seconds    *int      `json:"touch_seconds"`
	Continuous *bool     `json:"continuous"`
}
type IdentifyRuling struct {
	Profile  string          `json:"profile"`
	Location string          `json:"location_id"`
	Items    []IdentifyTouch `json:"items"`
}

func (r IdentifyRuling) Validate(location string) error {
	if r.Profile != IdentifyTouchProfile || location == "" || r.Location != location || len(r.Items) < 1 || len(r.Items) > 20 {
		return fmt.Errorf("invalid Identify touch ruling")
	}
	seen := map[uuid.UUID]bool{}
	for _, t := range r.Items {
		if t.ItemID == uuid.Nil || seen[t.ItemID] || t.Seconds == nil || *t.Seconds < 0 || t.Continuous == nil {
			return fmt.Errorf("invalid Identify touch ruling")
		}
		seen[t.ItemID] = true
	}
	return nil
}
func (r IdentifyRuling) CanTouch(item uuid.UUID, seconds int) bool {
	for _, t := range r.Items {
		if t.ItemID == item {
			return t.Continuous != nil && *t.Continuous && t.Seconds != nil && *t.Seconds >= seconds
		}
	}
	return false
}

// IdentifiedObject describes only source-owned properties. Knowing a property
// does not grant permission to play an unimplemented effect or bypass attunement.
type IdentifiedObject struct {
	Name               string   `json:"name"`
	Properties         []string `json:"properties"`
	AttunementRequired *bool    `json:"attunement_required,omitempty"`
	Charges            *int     `json:"charges,omitempty"`
	Ongoing            []string `json:"ongoing_spells"`
	CreatedBy          string   `json:"created_by,omitempty"`
}

func (r IdentifiedObject) Summary() string {
	out := []string{r.Name}
	out = append(out, r.Properties...)
	if r.AttunementRequired != nil {
		if *r.AttunementRequired {
			out = append(out, "Requires Attunement.")
		} else {
			out = append(out, "No Attunement required.")
		}
	}
	if r.Charges != nil {
		out = append(out, fmt.Sprintf("Current charges: %d.", *r.Charges))
	}
	if len(r.Ongoing) > 0 {
		out = append(out, "Ongoing spells: "+strings.Join(r.Ongoing, ", ")+".")
	} else {
		out = append(out, "No ongoing spells.")
	}
	if r.CreatedBy != "" {
		out = append(out, "Created by "+r.CreatedBy+".")
	}
	return strings.Join(out, " ")
}

// IdentifyPinnedItem returns properties of the actual existing item source.
// Unknown records remain unavailable, not interpreted as nonmagical.
func IdentifyPinnedItem(id string, item ItemRecord) (IdentifiedObject, bool) {
	no, yes := false, true
	r := IdentifiedObject{Ongoing: []string{}, Properties: []string{}}
	switch id {
	case MissileWandID:
		if item.Charges == nil || *item.Charges < 0 || *item.Charges > MissileWandMax {
			return r, false
		}
		r.Name = "Wand of Magic Missiles"
		r.AttunementRequired = &no
		r.Charges = item.Charges
		r.Properties = []string{"While held, spend one to three of its seven charges to cast Magic Missile at the corresponding level. It regains 1d6+1 charges at dawn; spending the last charge risks destruction on a d20 result of 1."}
	case WandOfMagicDetectionID:
		if item.Charges == nil || *item.Charges < 0 || *item.Charges > WandMaxCharges {
			return r, false
		}
		r.Name = "Wand of Magic Detection"
		r.AttunementRequired = &no
		r.Charges = item.Charges
		r.Properties = []string{"While held, use a Magic action and one of its three charges to cast Detect Magic. It regains 1d3 charges at dawn."}
	case CloakOfProtectionID, RingOfProtectionID:
		r.AttunementRequired = &yes
		if id == CloakOfProtectionID {
			r.Name = "Cloak of Protection"
		} else {
			r.Name = "Ring of Protection"
		}
		r.Properties = []string{"While worn and attuned, gain +1 to Armor Class and saving throws."}
	case GauntletsOfOgrePowerID:
		r.Name = "Gauntlets of Ogre Power"
		r.AttunementRequired = &yes
		r.Properties = []string{"While worn and attuned, Strength is 19 unless already 19 or higher."}
	case RingOfJumpingID:
		r.Name = "Ring of Jumping"
		r.AttunementRequired = &yes
		r.Properties = []string{"While worn and attuned, cast Jump on yourself with a Bonus Action."}
	default:
		return r, false
	}
	return r, true
}

// IdentifyMagicItem describes any other magic item Edda plays, from its record.
func IdentifyMagicItem(properties []byte) (IdentifiedObject, bool) {
	item, ok := ReadMagicItem(properties)
	if !ok || !item.Playable() {
		return IdentifiedObject{}, false
	}
	gives, attunement := item.Gives(), item.NeedsAttunement()
	var charges *int
	if IsChargedItem(item.Family) {
		record, ok := DecodeItemRecord("", properties, true, false)
		if !ok {
			return IdentifiedObject{}, false
		}
		charges = record.Charges
	}
	return IdentifiedObject{Charges: charges, Name: item.Name, Properties: []string{strings.ToUpper(gives[:1]) + gives[1:] + "."}, AttunementRequired: &attunement, Ongoing: []string{}}, true
}
