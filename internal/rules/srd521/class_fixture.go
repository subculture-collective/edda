package srd521

import (
	"fmt"
	"slices"
)

// classFixtureLevel is one supported level of an isolated class fixture, with
// its Proficiency Bonus and Experience Point range (SRD 5.2.1 PDF p. 23).
type classFixtureLevel struct{ proficiency, xp, nextXP int }

// classFixture is what a Bard and Barbarian projections share.
type classFixture struct {
	class, label     string
	levels           map[int]classFixtureLevel
	hitDie, perLevel int
	saves            []string
	// raise applies a feature's ability score increase to a saved score.
	raise func(name string, score int) int
}

// martialOrCasterFields reports a build that carries another class's state.
func martialOrCasterFields(b *Build) bool {
	return b.Casting != nil || b.Wizard != nil || b.Features != nil || b.Monk != nil || b.Advancement != nil || len(b.PriorAdvancements) != 0 || b.FightingStyle != "" || b.Shield || b.SecondWind != 0 || b.ActionSurgeSpent || b.LastFighterLongRest != nil
}

// project derives what every class sheet has: proficiency, abilities, saves,
// skills, maximum and current Hit Points, Initiative and Hit Dice. Levels
// after the first take the fixed Hit Points (die / 2 + 1), except saved
// advancements.
func (f classFixture) project(sheet *CharacterSheet, b *Build, level, hp, maxHP, xp int) error {
	table, ok := f.levels[level]
	if !ok {
		return fmt.Errorf("supported %s projection: the isolated fixture levels only", f.label)
	}
	sheet.Proficiency = b.proficiency(level, table.proficiency)
	if err := projectAbilitiesWith(sheet, b, f.raise, f.label, f.class+"/core-traits", b.saves(f.saves)...); err != nil {
		return err
	}
	maximum, err := f.maxHP(b, level, sheet.Abilities["constitution"].Modifier.Value)
	if err != nil {
		return err
	}
	sheet.MaxHP = maximum
	if maxHP != sheet.MaxHP.Value || hp < 0 || hp > maxHP || xp < table.xp || b.HitDice < 0 || b.HitDice > level {
		return fmt.Errorf("invalid %s fixture vitals or resources", f.label)
	}
	sheet.HP = derived(term("Current hit points", hp, "character/hit-points"))
	sheet.Defenses["initiative"] = derived(term("dexterity", sheet.Abilities["dexterity"].Modifier.Value, "combat/initiative"))
	sheet.Resources = []Resource{{"hit-dice", fmt.Sprintf("Hit Dice (d%d)", f.hitDie), b.HitDice, level, prefix + "character/hit-dice"}}
	sheet.Capabilities = []Capability{}
	sheet.Progression = Progression{xp, table.xp, table.nextXP, prefix + "character/level-advancement"}
	return nil
}

// maxHP derives maximum Hit Points: the first-level Hit Die, then the fixed
// value for each later level, except the levels gained by saved advancements,
// which take their saved dice. Constitution applies to every level.
func (f classFixture) maxHP(b *Build, level, constitution int) (Value, error) {
	if b.part != nil {
		return b.part.whole.classesMaxHP(b.part.total, constitution)
	}
	if b.Multi() {
		return b.classesMaxHP(level, constitution)
	}
	terms := []Term{term(f.label+" first-level Hit Die", f.hitDie, f.class+"/core-traits"), term("constitution", constitution, "character/hit-points")}
	history, err := advancementHistory(b, level)
	if err != nil {
		return Value{}, err
	}
	fixedTo := level - len(history)
	if fixedTo > 1 {
		terms = append(terms, term(fmt.Sprintf("Levels 2 to %d (fixed %d + Constitution each)", fixedTo, f.perLevel), (fixedTo-1)*max(1, f.perLevel+constitution), "character/level-advancement"))
	}
	for i := range history {
		saved, err := f.savedAdvancementTerm(&history[i], fixedTo+1+i, constitution)
		if err != nil {
			return Value{}, err
		}
		terms = append(terms, saved)
	}
	// Older isolated subclass records predate the HP grant. Only projections
	// that recorded Draconic Resilience include it (SRD 5.2.1 p. 69).
	if (b.CreationChoices != nil && b.CreationChoices.DraconicHP) || (b.Features != nil && b.Features.DraconicHP) {
		subclass, _ := classSubclass("sorcerer")
		if f.class != "sorcerer" || level < subclassLevel || (b.CreationChoices != nil && b.CreationChoices.Subclass != subclass.ID) || (b.Features != nil && b.Features.Subclass != subclass.ID) {
			return Value{}, fmt.Errorf("invalid Draconic Resilience grant")
		}
		terms = append(terms, Term{"Draconic Resilience", level, subclass.FeatureSourceID("draconic-resilience")})
	}
	if more := speciesHP(b, level); more != 0 {
		terms = append(terms, Term{b.species().Label() + " (each level)", more, b.species().source()})
	}
	return derived(terms...), nil
}

// IsClassFixture reports a sheet projected from a Bard, Barbarian,
// creation choice or feat selection fixture. None supports weapon attacks; only the Barbarian
// advances (advancement.go).
func IsClassFixture(sheet *CharacterSheet) bool {
	return IsBardFixture(sheet) || IsBarbarianFixture(sheet) || IsCreationChoiceFixture(sheet) || IsFeatSelectionFixture(sheet)
}

// hasTerm reports a derivation that includes a term from source.
func hasTerm(value Value, source string) bool {
	return slices.ContainsFunc(value.Derivation, func(t Term) bool { return t.SourceID == source })
}
