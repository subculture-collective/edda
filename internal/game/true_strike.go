package game

import (
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func trueStrikeReason(stats []byte, sheet *srd521.CharacterSheet, level int, w srd521.Weapon, properties []byte) string {
	var source struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &source) != nil || source.Build.Class != "sorcerer" ||
		level < 1 || level > 4 || !srd521.CohortEntitledAt(&source.Build, srd521.CasterClassLevel(sheet), srd521.TrueStrikeSpell) {
		return "Choose True Strike on the isolated Sorcerer; its higher-level scaling is not played."
	}
	if !source.Build.Casting.Somatic {
		return "True Strike requires Somatic gestures, not Verbal components."
	}
	if !srd521.TrueStrikeTraining(sheet, w) {
		return "True Strike requires proficiency with that weapon."
	}
	var item struct {
		Conjured bool `json:"srd521_pact_weapon"`
		ValueCP  *int `json:"value_cp"`
	}
	_ = json.Unmarshal(properties, &item)
	price, err := srd521.EquipmentListingFor(srd521.EquipmentIdentityForSlug(w.ID))
	if err != nil || price.PriceCP < 1 || item.Conjured || item.ValueCP != nil && *item.ValueCP < 1 {
		return "True Strike requires that weapon to be worth at least 1 CP."
	}
	return ""
}
