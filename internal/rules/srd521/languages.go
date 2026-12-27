package srd521

import (
	"encoding/json"
	"slices"
	"strings"
)

// languagesOf names the languages a character knows: Common and the two taken
// at creation, then what the class gives: Thieves' Cant and one more to a
// Rogue, Druidic to a Druid, and the two a Ranger takes with Deft Explorer.
// Common always comes with a creation record, so a record without one names
// only what the class gives.
func languagesOf(sheet *CharacterSheet, stats []byte, b *Build) []string {
	if b == nil {
		return nil
	}
	var known []string
	add := func(language string) {
		if language != "" && !slices.Contains(known, language) {
			known = append(known, language)
		}
	}
	var saved map[string]json.RawMessage
	var admission struct {
		Origin *OriginRecord `json:"origin"`
	}
	if json.Unmarshal(stats, &saved) == nil && json.Unmarshal(saved["srd521_"+b.Class+"_admission"], &admission) == nil && admission.Origin != nil {
		for _, l := range admission.Origin.Languages {
			add(l.Language)
		}
	}
	f := b.Features
	if f == nil || !f.Entitled {
		return known
	}
	if b.Class == "rogue" {
		for _, l := range RogueLanguages(f.Language) {
			add(l.Language)
		}
	}
	if l, ok := DruidicKnowledge(b, sheet); ok {
		add(l.Language)
	}
	for _, language := range f.DeftLanguages {
		add(language)
	}
	return known
}

// nameMasteries puts the weapons a Paladin, Ranger or Rogue masters on the
// sheet's Weapon Mastery line, which otherwise says only how many kinds the
// class gives. A Barbarian's and a Fighter's line already names them.
func nameMasteries(sheet *CharacterSheet, stats []byte, b *Build) {
	if b == nil || b.Multiclass != nil || (b.Class != "paladin" && b.Class != "ranger" && b.Class != "rogue") {
		return
	}
	i := slices.IndexFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == FeatureWeaponMastery })
	weapons, err := MasteryChoices(stats)
	if i >= 0 && err == nil && len(weapons) > 0 {
		sheet.Capabilities[i].Label = "Weapon Mastery (" + strings.Join(weapons, ", ") + ")"
	}
}
