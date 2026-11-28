package srd521

import "fmt"

// WizardFixtureProfile names the one stored higher-level caster the Acid Arrow
// slice (#354) projects. It is a validated test fixture: no creation,
// advancement or catalogue record produces it, and it grants no Wizard
// eligibility.
const WizardFixtureProfile = "wizard-3-acid-arrow-isolated-v1"

const wizardScope = "wizard-3-acid-arrow-isolated-fixture"

// WizardFixture stores the isolated caster's entitlement, level 2 slots and
// component rulings.
type WizardFixture struct {
	Profile           string `json:"profile"`
	Entitled          bool   `json:"isolated_entitlement"`
	AcidArrowPrepared bool   `json:"acid_arrow_prepared"`
	Level2Slots       int    `json:"level_2_slots"`
	Verbal            bool   `json:"verbal"`
	Somatic           bool   `json:"somatic"`
	Material          bool   `json:"material"`
}

// IsWizardFixture reports a sheet projected from the isolated Wizard fixture.
func IsWizardFixture(sheet *CharacterSheet) bool { return sheet != nil && sheet.Scope == wizardScope }

// projectWizardFixture derives the level 3 fixture's sheet. Every field that
// belongs to another class must be empty.
func projectWizardFixture(sheet *CharacterSheet, b *Build, level, hp, maxHP, xp int) (*CharacterSheet, error) {
	w := b.Wizard
	if w == nil || w.Profile != WizardFixtureProfile || !w.Entitled || level != 3 || b.Casting != nil || b.Advancement != nil || b.FightingStyle != "" || b.Armor != "none" || b.Shield || b.SecondWind != 0 || b.ActionSurgeSpent || b.LastFighterLongRest != nil || b.Bard != nil || b.Barbarian != nil || b.Features != nil {
		return nil, fmt.Errorf("supported Wizard projection: the entitled isolated level 3 fixture only")
	}
	sheet.Scope = wizardScope
	sheet.Proficiency = derived(term("Level 3 proficiency", 2, "character/proficiency"))
	if err := projectAbilities(sheet, b, "Wizard", "wizard/core-traits", "intelligence", "wisdom"); err != nil {
		return nil, err
	}
	constitution := sheet.Abilities["constitution"].Modifier.Value
	sheet.MaxHP = derived(term("Wizard first-level Hit Die", 6, "wizard/core-traits"), term("constitution", constitution, "character/hit-points"), term("Levels 2 and 3 (fixed 4 + Constitution each)", 2*max(1, 4+constitution), "character/level-advancement"))
	if maxHP != sheet.MaxHP.Value || hp < 0 || hp > maxHP || xp < 900 || b.HitDice < 0 || b.HitDice > level || w.Level2Slots < 0 || w.Level2Slots > 2 {
		return nil, fmt.Errorf("invalid level 3 Wizard fixture vitals or resources")
	}
	sheet.HP = derived(term("Current hit points", hp, "character/hit-points"))
	dexterity := sheet.Abilities["dexterity"].Modifier.Value
	sheet.Defenses["armor-class"] = derived(term("Unarmored", 10, "armor/unarmored"), term("dexterity", dexterity, "character/ability-modifiers"))
	sheet.Defenses["initiative"] = derived(term("dexterity", dexterity, "combat/initiative"))
	sheet.Resources = []Resource{{"spell-slot-2", "Level 2 spell slots", w.Level2Slots, 2, prefix + "wizard/spellcasting"}, {"hit-dice", "Hit Dice (d6)", b.HitDice, level, prefix + "character/hit-dice"}}
	sheet.Capabilities = []Capability{}
	sheet.Spellcasting = &Spellcasting{Ability: "intelligence", Modifier: sheet.Abilities["intelligence"].Modifier, Spells: []Spell{{ID: AcidArrowSpell, Label: "Acid Arrow", Known: true, Prepared: w.AcidArrowPrepared, Playable: true, Components: []string{"verbal", "somatic", "material (powdered rhubarb leaf)"}, ComponentsAvailable: w.Verbal && w.Somatic && w.Material, SlotLevels: []int{2}, SourceID: acidArrowSource}}}
	sheet.Progression = Progression{xp, 900, 2700, prefix + "character/level-advancement"}
	return sheet, nil
}
