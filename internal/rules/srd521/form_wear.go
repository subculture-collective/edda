package srd521

import (
	"encoding/json"
	"slices"
)

// What a Wild Shape form wears (SRD 5.2.1 PDF p. 43; adapted, see Attribution). The
// GM decides whether it is practical for the form to wear a piece of equipment, based on
// the form's size and shape, and the equipment changes neither for it. The storyteller
// rules on each magic item that the Druid wears. Edda lets no form wear armor or a Shield
// or hold anything.

// FormWearKey holds the storyteller's ruling in the Druid's stats.
const FormWearKey = "srd521_form_wear"

const formWearProfile = "form-wear-v1"

// WornThing is one magic item that a character wears.
type WornThing struct{ ID, Name string }

// FormWear is the ruling on one form: which of the asked items it can wear.
type FormWear struct {
	Profile string   `json:"profile"`
	Form    string   `json:"form"`
	Asked   []string `json:"asked"`
	Fits    []string `json:"fits"`
}

// FormWearables are the magic items a character wears that a form could wear too.
func FormWearables(stats []byte) []WornThing {
	var envelope struct {
		Worn []json.RawMessage `json:"srd521_worn"`
	}
	if json.Unmarshal(stats, &envelope) != nil {
		return nil
	}
	var out []WornThing
	for _, raw := range envelope.Worn {
		var row struct {
			ID string `json:"id"`
		}
		m, ok := ReadMagicItem(raw)
		if _, held := m.handItem(); !ok || held || IsWearable(m.Base) || json.Unmarshal(raw, &row) != nil || row.ID == "" {
			continue
		}
		out = append(out, WornThing{row.ID, m.Name})
	}
	return out
}

// RuleFormWear is the ruling that form can wear these of the items a character wears.
func RuleFormWear(stats []byte, form string, fits []string) FormWear {
	r := FormWear{Profile: formWearProfile, Form: form, Asked: []string{}, Fits: []string{}}
	for _, thing := range FormWearables(stats) {
		r.Asked = append(r.Asked, thing.ID)
		if slices.Contains(fits, thing.ID) {
			r.Fits = append(r.Fits, thing.ID)
		}
	}
	return r
}

// ReadFormWear is what form can wear of the magic items the character has on. ruled is
// false until the storyteller has said so for each of them.
func ReadFormWear(stats []byte, form string) (fits []WornThing, ruled bool) {
	var envelope struct {
		Ruling *FormWear `json:"srd521_form_wear"`
	}
	if json.Unmarshal(stats, &envelope) != nil || envelope.Ruling == nil || envelope.Ruling.Profile != formWearProfile || envelope.Ruling.Form != form {
		return nil, false
	}
	for _, thing := range FormWearables(stats) {
		if !slices.Contains(envelope.Ruling.Asked, thing.ID) {
			return nil, false
		}
		if slices.Contains(envelope.Ruling.Fits, thing.ID) {
			fits = append(fits, thing)
		}
	}
	return fits, true
}

// formWears are the worn items that work in the Wild Shape form a build has, and whether
// the form wears any. All other gear has merged into it.
func formWears(b *Build) ([]string, bool) {
	if b == nil || b.Polymorph != nil || b.Features == nil || b.Features.WildShape == nil || b.Features.WildShape.Equipment != EquipmentWear {
		return nil, false
	}
	return b.Features.WildShape.Worn, true
}

// WornByForm names the magic items that the character's Wild Shape form wears.
func WornByForm(stats []byte) (names []string) {
	ids, _ := formWears(readBuild(stats))
	for _, thing := range FormWearables(stats) {
		if slices.Contains(ids, thing.ID) {
			names = append(names, thing.Name)
		}
	}
	return names
}

// itemMerged reports an item that has merged into the character's shape at campaign
// second now.
func itemMerged(b *Build, id string, now int) bool {
	worn, _ := formWears(b)
	return GearAway(b, now) && !slices.Contains(worn, id)
}
