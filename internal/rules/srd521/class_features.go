package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The isolated class feature fixtures (SRD 5.2.1 PDF pp. 28-30 and 51;
// adapted, see Attribution): an explicitly entitled level 2, 7 or 18
// Barbarian and level 7 Monk. They exist to play Danger Sense, Feral Instinct,
// Evasion, Rage, Reckless Attack, Instinctive Pounce, Indomitable Might and
// the Short and Long Rests. They grant no other class feature and no
// production class admission.
const (
	FeatureDangerSense   = "danger-sense"
	FeatureFeralInstinct = "feral-instinct"
	FeatureEvasion       = "evasion"
	// FeatureRage is Rage's entry, extension and ending only (rage.go).
	FeatureRage = "rage"
	// FeatureIndomitableMight is the level 18 Barbarian feature.
	FeatureIndomitableMight = "indomitable-might"
	// FeatureRecklessAttack is the level 2 Barbarian feature (reckless.go).
	FeatureRecklessAttack = "reckless-attack"
	// FeatureInstinctivePounce is the level 7 Barbarian feature (rage.go).
	FeatureInstinctivePounce = "instinctive-pounce"

	// FeatureFixtureProfile names the only stored builds that have them.
	FeatureFixtureProfile = "class-features-isolated-v1"

	featureScopeSuffix = "-features-isolated-fixture"
	// IsolatedArmorClassSource marks the Armor Class the entitlement binds.
	IsolatedArmorClassSource = "edda:fixture/isolated-armor-class"
)

// FeatureFixture is the isolated entitlement. ArmorClass is bound by it,
// because Edda derives neither class's Unarmored Defense.
type FeatureFixture struct {
	Profile    string `json:"profile"`
	Entitled   bool   `json:"isolated_entitlement"`
	ArmorClass int    `json:"armor_class"`
	// RageSpent counts the Barbarian's expended Rage uses.
	RageSpent int `json:"rage_spent,omitempty"`
	// LastLongRest is the campaign second the last completed Long Rest
	// finished.
	LastLongRest *int `json:"last_long_rest,omitempty"`
}

type fixtureFeature struct{ id, label, source string }

type featureFixtureLevel struct {
	hitDie, fixedHP, proficiency, xp, nextXP int
	saves                                    []string
	features                                 []fixtureFeature
}

var (
	dangerSense   = fixtureFeature{FeatureDangerSense, "Danger Sense", "barbarian/danger-sense"}
	feralInstinct = fixtureFeature{FeatureFeralInstinct, "Feral Instinct", "barbarian/feral-instinct"}
	evasion       = fixtureFeature{FeatureEvasion, "Evasion", "monk/evasion"}
	rage          = fixtureFeature{FeatureRage, "Rage", "barbarian/rage"}
	indomitable   = fixtureFeature{FeatureIndomitableMight, "Indomitable Might", "barbarian/indomitable-might"}
	reckless      = fixtureFeature{FeatureRecklessAttack, "Reckless Attack", "barbarian/reckless-attack"}
	pounce        = fixtureFeature{FeatureInstinctivePounce, "Instinctive Pounce", "barbarian/instinctive-pounce"}
)

var featureFixtureLevels = map[string]map[int]featureFixtureLevel{
	"barbarian": {
		2:  {12, 7, 2, 300, 900, []string{"strength", "constitution"}, []fixtureFeature{rage, dangerSense, reckless}},
		7:  {12, 7, 3, 23000, 34000, []string{"strength", "constitution"}, []fixtureFeature{rage, dangerSense, reckless, feralInstinct, pounce}},
		18: {12, 7, 6, 265000, 305000, []string{"strength", "constitution"}, []fixtureFeature{rage, dangerSense, reckless, feralInstinct, pounce, indomitable}},
	},
	"monk": {
		7: {8, 5, 3, 23000, 34000, []string{"strength", "dexterity"}, []fixtureFeature{evasion}},
	},
}

var featureClassLabels = map[string]string{"barbarian": "Barbarian", "monk": "Monk"}

// IsClassFeatureFixture reports a sheet projected from one of these fixtures.
func IsClassFeatureFixture(sheet *CharacterSheet) bool {
	return sheet != nil && strings.HasSuffix(sheet.Scope, featureScopeSuffix)
}

// HasFeature reports a class feature the isolated fixture's projection gave
// the sheet. Catalogue records and capabilities of other sheets grant nothing.
func HasFeature(sheet *CharacterSheet, id string) bool {
	return IsClassFeatureFixture(sheet) && slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == id && c.Playable })
}

// projectFeatureFixture derives the isolated sheet. Every field another
// fixture owns must be empty.
func projectFeatureFixture(sheet *CharacterSheet, b *Build, level, hp, maxHP, xp int) (*CharacterSheet, error) {
	f := b.Features
	table, supported := featureFixtureLevels[b.Class][level]
	if !supported || f.Profile != FeatureFixtureProfile || !f.Entitled || f.ArmorClass < 10 || f.ArmorClass > 30 || b.Casting != nil || b.Wizard != nil || b.Advancement != nil || b.FightingStyle != "" || b.Armor != "none" || b.Shield || b.SecondWind != 0 || b.ActionSurgeSpent || b.LastFighterLongRest != nil || len(b.Expertise) != 0 {
		return nil, fmt.Errorf("supported class feature projection: the entitled isolated level 2, 7 or 18 Barbarian or level 7 Monk fixture only")
	}
	label := featureClassLabels[b.Class]
	sheet.Scope = fmt.Sprintf("%s-%d%s", b.Class, level, featureScopeSuffix)
	sheet.Proficiency = derived(term(fmt.Sprintf("Level %d proficiency", level), table.proficiency, "character/proficiency"))
	if err := projectAbilities(sheet, b, label, b.Class+"/core-traits", table.saves...); err != nil {
		return nil, err
	}
	constitution := sheet.Abilities["constitution"].Modifier.Value
	sheet.MaxHP = derived(term(label+" first-level Hit Die", table.hitDie, b.Class+"/core-traits"), term("constitution", constitution, "character/hit-points"), term(fmt.Sprintf("Levels 2 to %d (fixed %d + Constitution each)", level, table.fixedHP), (level-1)*max(1, table.fixedHP+constitution), "character/level-advancement"))
	rages := rageUses[b.Class][level]
	if maxHP != sheet.MaxHP.Value || hp < 0 || hp > maxHP || xp < table.xp || b.HitDice < 0 || b.HitDice > level || f.RageSpent < 0 || f.RageSpent > rages {
		return nil, fmt.Errorf("invalid class feature fixture vitals or resources")
	}
	sheet.HP = derived(term("Current hit points", hp, "character/hit-points"))
	dexterity := sheet.Abilities["dexterity"].Modifier.Value
	sheet.Defenses["armor-class"] = derived(Term{Label: "Armor Class bound by the isolated fixture; Unarmored Defense is not derived", Value: f.ArmorClass, SourceID: IsolatedArmorClassSource})
	sheet.Defenses["initiative"] = derived(term("dexterity", dexterity, "combat/initiative"))
	sheet.Resources = []Resource{{"hit-dice", fmt.Sprintf("Hit Dice (d%d)", table.hitDie), b.HitDice, level, prefix + "character/hit-dice"}}
	sheet.RageDamage = rageDamage[b.Class][level]
	if rages > 0 {
		sheet.Resources = append(sheet.Resources, Resource{FeatureRage, "Rage", rages - f.RageSpent, rages, rageSource})
	}
	sheet.Capabilities = []Capability{}
	for _, feature := range table.features {
		sheet.Capabilities = append(sheet.Capabilities, Capability{feature.id, feature.label, prefix + feature.source, true})
	}
	sheet.Progression = Progression{xp, table.xp, table.nextXP, prefix + "character/level-advancement"}
	return sheet, nil
}

const (
	dangerSenseSource   = prefix + "barbarian/danger-sense"
	feralInstinctSource = prefix + "barbarian/feral-instinct"
	evasionSource       = prefix + "monk/evasion"
	incapacitatedSource = prefix + "rules-glossary/incapacitated"
)

// Circumstance labels shown with a roll.
const (
	DangerSenseAdvantage      = "Danger Sense"
	FeralInstinctAdvantage    = "Feral Instinct"
	IncapacitatedDisadvantage = "Incapacitated"
)

// DangerSenseApplies reports Advantage on a Dexterity saving throw: the sheet
// has Danger Sense and its holder is known not to be Incapacitated. Unknown
// conditions (nil) give nothing. Neither sight nor Rage matters.
func DangerSenseApplies(sheet *CharacterSheet, check Check) bool {
	return check.Kind == SavingThrow && check.Ability == "dexterity" && HasFeature(sheet, FeatureDangerSense) && check.Conditions != nil && !check.Conditions.IsIncapacitated()
}
