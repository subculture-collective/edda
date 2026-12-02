package srd521

import (
	"encoding/json"
	"slices"
	"strings"
)

// Boon of the Night Spirit (SRD 5.2.1 PDF p. 88; adapted, see Attribution).
// The ability score increase is the feat's (feats.go). The boon adds two
// effects, both read from a trusted ruling of the light at the character's own
// space (`srd521_scene_light`, plus a light the character carries); a space the
// ruling doesn't name has unknown light and gets neither.
//
//   - Merge with Shadows: in Dim Light or Darkness, a Bonus Action gives the
//     character the Invisible condition. It ends immediately after the
//     character takes any later action, Bonus Action or Reaction; the
//     activation's own Bonus Action doesn't end it, and moving does not.
//   - Shadowy Form: in Dim Light or Darkness the character has Resistance to
//     every damage type except Psychic and Radiant.
const (
	// FeatBoonOfTheNightSpirit is the boon's ID.
	FeatBoonOfTheNightSpirit = "boon-of-the-night-spirit"

	// NightSpiritSource is the trusted source of Merge with Shadows' Invisible
	// condition; NightSpiritInstanceID its instance.
	NightSpiritSource     = prefix + "feats/boon-of-the-night-spirit"
	NightSpiritInstanceID = "merge-with-shadows"
)

// NightSpiritInstance is the Invisible condition Merge with Shadows gives.
func NightSpiritInstance() ConditionInstance {
	return ConditionInstance{ID: NightSpiritInstanceID, Condition: ConditionInvisible, Source: NightSpiritSource}
}

// InShadow reports Dim Light or Darkness.
func InShadow(light string) bool { return light == "dim" || light == "dark" }

// MergeWithShadowsReason names why the Bonus Action can't be used, or "": it
// needs the boon, a ruled Dim Light or Darkness at the character's space and
// no Merge with Shadows already in place.
func MergeWithShadowsReason(sheet *CharacterSheet, light string, ruled, merged bool) string {
	switch {
	case !HasFeat(sheet, FeatBoonOfTheNightSpirit):
		return "Merge with Shadows needs the Boon of the Night Spirit."
	case !ruled || !InShadow(light):
		return "Merge with Shadows needs Dim Light or Darkness at your space, and Edda has no such ruling."
	case merged:
		return "You are already merged with the shadows."
	}
	return ""
}

// ShadowyFormResistances are the Resistances the boon gives in Dim Light or
// Darkness: every damage type except Psychic and Radiant.
func ShadowyFormResistances() []ResistanceSource {
	var out []ResistanceSource
	for _, t := range strings.Fields(damageTypeNames) {
		if t == "psychic" || t == "radiant" {
			continue
		}
		out = append(out, ResistanceSource{ID: "shadowy-form:" + t, DamageType: t, Name: "Shadowy Form", Origin: NightSpiritSource, Ends: "when your space is no longer in Dim Light or Darkness"})
	}
	return out
}

// HasNightSpirit reports a stored feat selection fixture that holds the boon.
// It reads only the entitled fixture's saved feats, like the sheet does.
func HasNightSpirit(stats []byte) bool {
	var envelope struct {
		Build struct {
			Feats *FeatSelectionFixture `json:"feat_selection"`
		} `json:"srd521"`
	}
	if json.Unmarshal(stats, &envelope) != nil {
		return false
	}
	f := envelope.Build.Feats
	if f == nil || f.Profile != FeatSelectionFixtureProfile || !f.Entitled {
		return false
	}
	return slices.ContainsFunc(f.Feats, func(t SelectedFeat) bool { return t.Feat == FeatBoonOfTheNightSpirit })
}

// NightSpiritReceiptKind is the receipt kind of Merge with Shadows.
const NightSpiritReceiptKind = "merge-with-shadows"

// MergeReceipt is what a confirmed Merge with Shadows records.
type MergeReceipt struct {
	RulesVersion string   `json:"rules_version"`
	Kind         string   `json:"kind"`
	Condition    string   `json:"condition"`
	SourceIDs    []string `json:"source_ids"`
}

// NightSpiritReceipt is the receipt of a Merge with Shadows.
func NightSpiritReceipt() *MergeReceipt {
	return &MergeReceipt{RulesVersion: "srd-5.2.1", Kind: NightSpiritReceiptKind, Condition: ConditionInvisible, SourceIDs: []string{NightSpiritSource}}
}
