package game

import (
	"encoding/json"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// nativeEldritchScribe accepts only the currently public first-class Warlock
// admission and its saved cantrip, not an isolated spell cohort or a list entry.
func nativeEldritchScribe(p craftParticipant, sheet *srd521.CharacterSheet) *srd521.ScribedCantrip {
	if p.Level != 1 || srd521.WarlockLevel(sheet) != 1 || sheet.Spellcasting == nil || sheet.Spellcasting.Ability != "charisma" {
		return nil
	}
	var record struct {
		Build     srd521.Build `json:"srd521"`
		Admission struct {
			Class    srd521.ClassOrigin `json:"class"`
			Cantrips []string           `json:"cantrips"`
		} `json:"srd521_warlock_admission"`
	}
	if json.Unmarshal(p.Stats, &record) != nil || record.Build.Class != "warlock" ||
		record.Admission.Class.Class != "warlock" || !slices.Contains(record.Admission.Cantrips, "eldritch-blast") {
		return nil
	}
	for _, spell := range sheet.Spellcasting.Spells {
		if spell.ID == "eldritch-blast" && spell.Known && spell.Playable && !spell.GrantedAction {
			bonus := sheet.Spellcasting.Modifier.Value + sheet.Proficiency.Value
			return &srd521.ScribedCantrip{Spell: spell.ID, Class: "warlock", Level: p.Level, SaveDC: 8 + bonus, AttackBonus: bonus}
		}
	}
	return nil
}
