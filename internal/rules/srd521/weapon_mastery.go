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
// Mastery choice. Cleave, Nick, Sap, Graze, Push, Slow, Topple and Vex are
// played. Nick changes only how the Light property's extra attack is paid
// (light_attack.go), so it has no effect on a hit.
const (
	MasteryCleave = "cleave"
	MasterySap    = "sap"
	MasteryGraze  = "graze"
	MasteryPush   = "push"
	MasterySlow   = "slow"
	MasteryTopple = "topple"
	MasteryVex    = "vex"
	MasteryNick   = "nick"

	// SapSource is the Sap mastery property.
	SapSource = prefix + "weapons/mastery-properties/sap"
	// SapDisadvantage labels the Disadvantage Sap gives the target's next
	// attack roll.
	SapDisadvantage = "Sapped by a weapon hit"
	// VexAdvantage labels the Advantage Vex gives the attacker's next attack
	// roll against the creature.
	VexAdvantage = "Vex: your next attack roll against it has Advantage"

	// PushFeet, SlowFeet: Push moves a creature up to 10 feet; Slow takes 10
	// feet of its Speed, never more however often it hits.
	PushFeet = 10
	SlowFeet = 10

	weaponMasterySource = prefix + "fighter/weapon-mastery"
)

// MasterySource is the mastery property's source ID.
func MasterySource(property string) string { return prefix + "weapons/mastery-properties/" + property }

// playedMasteries are the mastery properties an attack applies.
var playedMasteries = map[string]bool{MasteryCleave: true, MasterySap: true, MasteryGraze: true, MasteryPush: true, MasterySlow: true, MasteryTopple: true, MasteryVex: true, MasteryNick: true}

// MasteryReceipt records what a weapon's mastery property did on one attack.
type MasteryReceipt struct {
	Property         string `json:"property"`
	OriginalProperty string `json:"original_property,omitempty"`
	Weapon           string `json:"weapon"`
	// Applied reports that the property took effect; Effect says how, or why not.
	Applied bool   `json:"applied"`
	Effect  string `json:"effect"`
	// Damage is a Graze miss's damage, after any Resistance.
	Damage     int    `json:"damage,omitempty"`
	DamageType string `json:"damage_type,omitempty"`
	// Cleave is the extra attack against the second creature.
	Cleave *AttackReceipt `json:"cleave,omitempty"`
	// Save is the target's Topple saving throw.
	Save      *TargetSave `json:"save,omitempty"`
	DC        int         `json:"dc,omitempty"`
	SourceIDs []string    `json:"source_ids"`
}

// MasteryChoices reads the weapons a character masters: a Fighter's and a
// Barbarian's from their class choices, which grow with the level, and any
// other class's from its creation record
// (stats.srd521_creation.weapon_mastery). Missing state is no choice; a
// malformed record fails closed.
func MasteryChoices(stats []byte) ([]string, error) {
	var envelope struct {
		Creation json.RawMessage `json:"srd521_creation"`
		Build    struct {
			Class       string             `json:"class"`
			Classes     []ClassShare       `json:"classes"`
			Features    *FeatureFixture    `json:"features"`
			Multiclass  *MulticlassFixture `json:"multiclass"`
			Advancement *Advancement       `json:"advancement"`
		} `json:"srd521"`
	}
	if len(stats) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, fmt.Errorf("character stats are unreadable")
	}
	if classes := envelope.Build.Classes; len(classes) > 0 {
		var all []string
		for _, s := range classes {
			masteries, err := ClassMasteries(stats, s.Class)
			if err != nil {
				return nil, err
			}
			for _, name := range masteries {
				if !slices.Contains(all, name) {
					all = append(all, name)
				}
			}
		}
		return all, nil
	}
	if f := envelope.Build.Features; f != nil && f.FighterChoices != nil {
		return f.FighterChoices.Masteries, nil
	}
	if f := envelope.Build.Features; f != nil && f.BarbarianChoices != nil {
		return f.BarbarianChoices.Masteries, nil
	}
	if m := envelope.Build.Multiclass; m != nil && m.Enter.Class == "fighter" && envelope.Build.Advancement != nil && envelope.Build.Advancement.Entered == "fighter" && m.Enter.FighterChoices != nil {
		return m.Enter.FighterChoices.Masteries, nil
	}
	return createdMasteries(envelope.Creation)
}

func createdMasteries(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var creation struct {
		WeaponMastery []string `json:"weapon_mastery"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if err := decoder.Decode(&creation); err != nil {
		return nil, fmt.Errorf("unreadable weapon mastery choices")
	}
	return creation.WeaponMastery, nil
}

// ClassMasteries are the weapons that one class of a character masters.
func ClassMasteries(stats []byte, class string) ([]string, error) {
	var envelope struct {
		Creation json.RawMessage `json:"srd521_creation"`
		Build    Build           `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, fmt.Errorf("character stats are unreadable")
	}
	b := &envelope.Build
	if !b.Multi() {
		return MasteryChoices(stats)
	}
	f, share := b.Features, b.share(class)
	switch {
	case share == nil || f == nil:
		return nil, nil
	case class == "fighter" && f.FighterChoices != nil:
		return f.FighterChoices.Masteries, nil
	case class == "barbarian" && f.BarbarianChoices != nil:
		masteries := f.BarbarianChoices.Masteries
		return masteries[:min(len(masteries), BarbarianMasteryKinds(share.Level))], nil
	case class == b.Class:
		return createdMasteries(envelope.Creation)
	}
	return share.Masteries, nil
}

// WeaponMastery returns the mastery property sheet's holder uses with weapon
// (an srd521_id): the weapon must have a played property, the sheet must have
// the Weapon Mastery feature, and the build must have recorded the weapon by
// its Weapons table name. Otherwise it returns "".
func WeaponMastery(sheet *CharacterSheet, stats []byte, weapon string) (string, error) {
	w, ok := LookupWeapon(weapon)
	if !ok || !playedMasteries[w.Mastery] || sheet == nil || !slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == "weapon-mastery" }) {
		return "", nil
	}
	choices, err := MasteryChoices(stats)
	if err != nil {
		return "", err
	}
	if len(sheet.Classes) > 0 {
		// ClassMasteries counted each class's own.
		if !slices.Contains(choices, w.Name) {
			return "", nil
		}
		return w.Mastery, nil
	}
	if count := FighterMasteryCount(sheet); count != 0 && !correctMasteryKinds(choices, FighterMasteryWeapons(), count) {
		return "", nil
	}
	// A Barbarian's next mastery can be recorded just before the level that gives it.
	if count := barbarianMasteryCount(sheet); count > 0 && len(choices) > count {
		choices = choices[:count]
	}
	if !slices.Contains(choices, w.Name) {
		return "", nil
	}
	return w.Mastery, nil
}

// MasteryPreview says, for an attack preview, what the property does.
func MasteryPreview(property string) string {
	return map[string]string{
		MasteryCleave: "Weapon Mastery (Cleave): once per turn in an encounter, a melee hit lets you attack a second foe within 5 feet of the first and within your reach; name it with the attack. Its damage omits a positive ability modifier.",
		MasterySap:    "Weapon Mastery (Sap): in an encounter, a hit gives the target Disadvantage on its next attack roll before the start of your next turn.",
		MasteryGraze:  "Weapon Mastery (Graze): a miss still deals damage equal to the attack's ability modifier (if positive), of the weapon's type.",
		MasteryPush:   "Weapon Mastery (Push): in an encounter, a hit pushes a Large or smaller target 10 feet straight away from you.",
		MasterySlow:   "Weapon Mastery (Slow): in an encounter, a hit that deals damage takes 10 feet of the target's Speed until the start of your next turn.",
		MasteryTopple: "Weapon Mastery (Topple): in an encounter, a hit forces a Constitution saving throw (DC 8 + the attack's ability modifier + your Proficiency Bonus); on a failure the target has the Prone condition.",
		MasteryNick:   "Weapon Mastery (Nick): the Light property's extra attack with this weapon can be made as part of the Attack action instead of with the Bonus Action, once per turn.",
		MasteryVex:    "Weapon Mastery (Vex): in an encounter, a hit that deals damage gives your next attack roll against that creature Advantage before the end of your next turn.",
	}[property]
}

// NewMastery starts the receipt of property on attack r.
func NewMastery(property string, r *AttackReceipt) *MasteryReceipt {
	m := &MasteryReceipt{Property: property, Weapon: r.Weapon, SourceIDs: []string{weaponMasterySource, MasterySource(property)}}
	r.Mastery = m
	r.SourceIDs = append(r.SourceIDs, m.SourceIDs...)
	return m
}

// ApplySap records the Sap property on an attack. A hit gives the target
// Disadvantage on its next attack roll before the start of the attacker's
// next turn. Outside an encounter there is no turn order, so the property has
// nothing to apply to.
func ApplySap(r *AttackReceipt, inEncounter bool) {
	m := NewMastery(MasterySap, r)
	switch {
	case r.Outcome == "miss":
		m.Effect = "Sap has no effect on a miss."
	case !inEncounter:
		m.Effect = "Sap has no effect outside an encounter: there is no next turn to end it."
	default:
		m.Applied = true
		m.Effect = fmt.Sprintf("%s has Disadvantage on its next attack roll before the start of your next turn.", r.Target)
	}
}

// GrazeDamage is the damage a Graze miss deals: the attack's ability
// modifier, only if it is positive. No other bonus, such as Rage Damage or a
// Magic Weapon, adds to it.
func GrazeDamage(sheet *CharacterSheet, w Weapon) int {
	return max(0, sheet.Abilities[WeaponAbility(sheet, w)].Modifier.Value)
}

// ToppleDC is the Constitution saving throw DC of Topple: 8 plus the attack's
// ability modifier plus the Proficiency Bonus.
func ToppleDC(sheet *CharacterSheet, w Weapon) int {
	return 8 + sheet.Abilities[WeaponAbility(sheet, w)].Modifier.Value + sheet.Proficiency.Value
}

// PushSizeAllows reports a target Push can move: Large or smaller. An
// unknown size returns an error.
func PushSizeAllows(size string) (bool, error) {
	switch size {
	case "tiny", "small", "medium", "large":
		return true, nil
	case "huge", "gargantuan":
		return false, nil
	}
	return false, fmt.Errorf("Clarify the creature's size before a Push.")
}

// ResolveCleaveAttack rolls Cleave's extra melee attack with w against a second
// creature. On a hit it deals the weapon's damage without the ability
// modifier, unless that modifier is negative; a Magic Weapon bonus still adds.
func ResolveCleaveAttack(sheet *CharacterSheet, w Weapon, armorClass int, facts IncomingAttack, dice Dice) (*AttackReceipt, error) {
	if sheet == nil {
		return nil, fmt.Errorf("supported sheet, target and dice required")
	}
	return resolveWeaponAttack(sheet, w, armorClass, facts, dice, min(0, sheet.Abilities[attackAbility(sheet, w, facts)].Modifier.Value))
}
