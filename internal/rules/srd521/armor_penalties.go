package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
)

// What worn armor costs its wearer (SRD 5.2.1 p. 92; adapted, see
// Attribution): 10 feet of Speed below the Strength the table asks for,
// Disadvantage on Dexterity (Stealth) checks where the table says so, and,
// for armor the wearer isn't trained in, Disadvantage on every D20 Test with
// Strength or Dexterity and no spellcasting. An untrained Shield only gives no
// Armor Class (featShield).

const armorStrengthFeet = 10

// wornArmor is what the armor a character wears costs it. The zero value costs
// nothing.
type wornArmor struct {
	name, source    string
	loud, untrained bool
}

// readBuild reads the class record from the stats, or nil.
func readBuild(stats []byte) *Build {
	var envelope struct {
		Build *Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &envelope) != nil {
		return nil
	}
	return envelope.Build
}

// applyArmorPenalties takes the worn armor's penalties to the sheet. It runs
// after the worn magic items, which can raise the Strength the armor asks for.
func applyArmorPenalties(sheet *CharacterSheet, stats []byte) {
	b, worn := readBuild(stats), readWearing(stats)
	trained := ArmorTraining(b)
	if worn.Shield && !slices.Contains(trained, "shields") {
		sheet.ArmorPenalties = append(sheet.ArmorPenalties, "Your Shield gives no Armor Class: you have no training with Shields.")
	}
	armor, ok := lookupArmor(worn.Armor)
	if !ok {
		return
	}
	name := armorNames[worn.Armor]
	sheet.armor = wornArmor{name: name, source: prefix + "armor/" + worn.Armor, loud: armor.StealthDisadvantage && !sheet.lightArmor, untrained: !sheet.trainedArmor && !slices.Contains(trained, armor.ArmorCategory)}
	if !sheet.lightArmor && !sheet.striding && sheet.Abilities["strength"].Score < armor.StrengthRequirement {
		reduceSpeed(sheet, b, Term{Label: fmt.Sprintf("%s (Strength under %d)", name, armor.StrengthRequirement), Value: -armorStrengthFeet, SourceID: sheet.armor.source})
		sheet.ArmorPenalties = append(sheet.ArmorPenalties, fmt.Sprintf("%s takes %d feet from your Speed: your Strength is under %d.", name, armorStrengthFeet, armor.StrengthRequirement))
	}
	if sheet.armor.loud {
		sheet.ArmorPenalties = append(sheet.ArmorPenalties, name+" gives you Disadvantage on Dexterity (Stealth) checks.")
	}
	if sheet.armor.untrained {
		sheet.ArmorPenalties = append(sheet.ArmorPenalties, "You have no training with "+name+": you have Disadvantage on every D20 Test that uses Strength or Dexterity, and you can't cast spells.")
	}
}

// reduceSpeed takes a term's feet from the walking Speed and from the Climb and
// Swim Speeds a feature sets equal to it, never below 0.
func reduceSpeed(sheet *CharacterSheet, b *Build, less Term) {
	before := derived(speciesSpeedTerm(b))
	if sheet.Speed != nil {
		before = *sheet.Speed
	}
	if before.Value == 0 {
		return
	}
	less.Value = max(less.Value, -before.Value)
	after := derived(append(slices.Clone(before.Derivation), less)...)
	sheet.changeSpeed(before.Value, after)
}

// changeSpeed sets the walking Speed that was before, and the Climb and Swim
// Speeds that are equal to it with it.
func (s *CharacterSheet) changeSpeed(before int, after Value) {
	for _, other := range []*int{&s.ClimbSpeed, &s.SwimSpeed} {
		if before > 0 && *other == before {
			*other = after.Value
		}
	}
	s.Speed = &after
}

// setAsideArmor ends the armor's penalties: what merges into a Wild Shape form
// has no effect in it. The form's own Speed replaces the reduced one.
func setAsideArmor(sheet *CharacterSheet) {
	sheet.armor, sheet.ArmorPenalties = wornArmor{}, nil
}

// Hindered lists why the worn armor, or the strain of a Resurrection, gives a D20
// Test with ability Disadvantage; skill is an ability check's, or "".
func (s *CharacterSheet) Hindered(ability, skill string) []string {
	if s == nil {
		return nil
	}
	reasons := s.strained()
	if s.armor.loud && ability == "dexterity" && skill == "stealth" {
		reasons = append(reasons, s.armor.name)
	}
	if s.armor.untrained && (ability == "strength" || ability == "dexterity") {
		reasons = append(reasons, "no training with "+s.armor.name)
	}
	return reasons
}

// HinderedBy are the rules behind Hindered's reasons.
func (s *CharacterSheet) HinderedBy(ability, skill string) (sources []string) {
	reasons := s.Hindered(ability, skill)
	if len(reasons) == 0 {
		return nil
	}
	if s.Strain != "" {
		sources = append(sources, SourceID(ResurrectionSpell))
	}
	if len(reasons) > len(sources) {
		sources = append(sources, s.armor.source)
	}
	return sources
}

// CastReason is why the worn armor or the strain of a Resurrection stops every spell
// cast, or "".
func (s *CharacterSheet) CastReason() string {
	switch {
	case s == nil:
		return ""
	case s.Strain != "":
		return "You can't cast spells until you finish a Long Rest: raising a creature dead a year or longer strained you."
	case !s.armor.untrained:
		return ""
	}
	return "You can't cast spells while you wear " + s.armor.name + ": you have no training with it."
}

// SetAsideArmorInForm ends the penalties on a sheet projected without its Wild
// Shape form while a form that merged with the armor is in force at now.
func SetAsideArmorInForm(stats []byte, sheet *CharacterSheet, now int) {
	if sheet != nil && sheet.armor.name != "" && GearAway(readBuild(stats), now) {
		setAsideArmor(sheet)
	}
}

// HinderAttack adds Hindered's Disadvantage to an attack roll with ability and returns
// the rules it added, if any. A reason already there is not added again.
func (s *CharacterSheet) HinderAttack(facts *IncomingAttack, ability string) (sources []string) {
	for _, reason := range s.Hindered(ability, "") {
		if !slices.Contains(facts.Disadvantage, reason) {
			facts.Disadvantage = append(slices.Clip(facts.Disadvantage), reason)
			sources = s.HinderedBy(ability, "")
		}
	}
	return sources
}

// HinderWeaponAttack is HinderAttack for an attack with w. facts must already
// name a spellcasting ability or a pact weapon the attack uses.
func (s *CharacterSheet) HinderWeaponAttack(facts *IncomingAttack, w Weapon) []string {
	return s.HinderAttack(facts, attackAbility(s, w, *facts))
}
