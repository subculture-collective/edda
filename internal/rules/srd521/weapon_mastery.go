package srd521

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
)

// Weapon mastery (SRD 5.2.1 p. 90, Mastery Properties; adapted, see
// Attribution). An attacker uses a weapon's mastery property only when the
// weapon has it and the attacker's build recorded that weapon as a Weapon
// Mastery choice. The Longsword is the one weapon a supported attack wields,
// so Sap is the one property played.
const (
	MasterySap = "sap"

	// SapSource is the Sap mastery property.
	SapSource = prefix + "weapons/mastery-properties/sap"
	// SapDisadvantage labels the Disadvantage Sap gives the target's next
	// attack roll.
	SapDisadvantage = "Sapped by a Longsword hit"
)

// masteryWeapons maps a supported attack weapon (its srd521_id) to the name
// the build records as a mastery choice and the weapon's mastery property, as
// the Weapons table (p. 91) prints it.
var masteryWeapons = map[string]struct{ name, mastery string }{
	"longsword": {"Longsword", MasterySap},
}

// MasteryReceipt records what a weapon's mastery property did on one attack.
type MasteryReceipt struct {
	Property string `json:"property"`
	Weapon   string `json:"weapon"`
	// Applied reports that the property took effect; Effect says how, or why not.
	Applied   bool     `json:"applied"`
	Effect    string   `json:"effect"`
	SourceIDs []string `json:"source_ids"`
}

// MasteryChoices reads the weapons recorded at creation as Weapon Mastery
// choices (stats.srd521_creation.weapon_mastery). Missing state is no choice;
// a malformed record fails closed.
func MasteryChoices(stats []byte) ([]string, error) {
	var envelope struct {
		Creation json.RawMessage `json:"srd521_creation"`
	}
	if len(stats) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, fmt.Errorf("character stats are unreadable")
	}
	if len(envelope.Creation) == 0 || string(envelope.Creation) == "null" {
		return nil, nil
	}
	var creation struct {
		WeaponMastery []string `json:"weapon_mastery"`
	}
	decoder := json.NewDecoder(bytes.NewReader(envelope.Creation))
	if err := decoder.Decode(&creation); err != nil {
		return nil, fmt.Errorf("unreadable weapon mastery choices")
	}
	return creation.WeaponMastery, nil
}

// WeaponMastery returns the mastery property sheet's holder uses with weapon
// (an srd521_id): the weapon must have a supported property, the sheet must
// have the Weapon Mastery feature, and the build must have recorded the
// weapon as a choice. Otherwise it returns "".
func WeaponMastery(sheet *CharacterSheet, stats []byte, weapon string) (string, error) {
	w, ok := masteryWeapons[weapon]
	if !ok || sheet == nil || !slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == "weapon-mastery" }) {
		return "", nil
	}
	choices, err := MasteryChoices(stats)
	if err != nil {
		return "", err
	}
	if !slices.Contains(choices, w.name) {
		return "", nil
	}
	return w.mastery, nil
}

// ApplySap records the Sap property on a Longsword attack. A hit gives the
// target Disadvantage on its next attack roll before the start of the
// attacker's next turn. Outside an encounter there is no turn order, so the
// property has nothing to apply to.
func ApplySap(r *AttackReceipt, inEncounter bool) {
	m := &MasteryReceipt{Property: MasterySap, Weapon: r.Weapon, SourceIDs: []string{prefix + "fighter/weapon-mastery", SapSource}}
	switch {
	case r.Outcome == "miss":
		m.Effect = "Sap has no effect on a miss."
	case !inEncounter:
		m.Effect = "Sap has no effect outside an encounter: there is no next turn to end it."
	default:
		m.Applied = true
		m.Effect = fmt.Sprintf("%s has Disadvantage on its next attack roll before the start of your next turn.", r.Target)
	}
	r.Mastery = m
	r.SourceIDs = append(r.SourceIDs, m.SourceIDs...)
}
