package srd521

import (
	"fmt"
	"slices"
)

// InitiativeRoll is the player's Initiative roll when Advantage or
// Disadvantage, or a Halfling's Luck, touches it (SRD 5.2.1 PDF pp. 7, 13, 29 and 184). With one of
// them two d20s are rolled and one is kept; with both they cancel and one is
// rolled.
type InitiativeRoll struct {
	Mode         string     `json:"mode"`
	Dice         []CheckDie `json:"dice"`
	Advantage    []string   `json:"advantage,omitempty"`
	Disadvantage []string   `json:"disadvantage,omitempty"`
	// Luck records the 1 a Halfling's Luck rerolled; Dice hold the new face.
	Luck      *LuckReroll `json:"luck,omitempty"`
	SourceIDs []string    `json:"source_ids"`
}

// InitiativeCircumstances lists what gives the character's own Initiative roll
// Advantage or Disadvantage. Feral Instinct gives only Advantage: it cancels
// no surprise and adds no bonus. Being Invisible when Initiative is rolled
// gives Advantage too, and armor without training Disadvantage: Initiative is
// a Dexterity check.
func InitiativeCircumstances(sheet *CharacterSheet, conditions Conditions) (advantage, disadvantage []string) {
	if HasFeature(sheet, FeatureFeralInstinct) {
		advantage = []string{FeralInstinctAdvantage}
	}
	if HasRemarkableAthlete(sheet) {
		advantage = append(advantage, RemarkableAthleteAdvantage)
	}
	if sheet != nil {
		warded, _ := sheet.Wards.Advantage("", "dexterity")
		advantage = append(advantage, warded...)
		if item, has := sheet.itemAdvantage[AdvantageInitiative]; has {
			advantage = append(advantage, item.Label)
		}
	}
	if conditions.Has(ConditionInvisible) {
		advantage = append(advantage, InvisibleInitiative)
	}
	if conditions.IsIncapacitated() {
		disadvantage = []string{IncapacitatedDisadvantage}
	}
	disadvantage = append(disadvantage, sheet.ArmorDisadvantage("dexterity", "")...)
	return advantage, disadvantage
}

// RollInitiativeDie rolls the d20 once for the encounter and returns the kept
// value. The receipt is nil for an ordinary roll. lucky says the roller has a
// Halfling's Luck.
func RollInitiativeDie(advantage, disadvantage []string, lucky bool, dice Dice) (int, *InitiativeRoll, error) {
	die, rolled, mode, luck, err := rollNaturalD20(advantage, disadvantage, lucky, dice)
	if err != nil {
		if dice == nil {
			return 0, nil, err
		}
		return 0, nil, fmt.Errorf("invalid initiative dice")
	}
	if len(advantage) == 0 && len(disadvantage) == 0 && luck == nil {
		return die, nil, nil
	}
	sources := []string{prefix + "combat/initiative"}
	if len(advantage) > 0 || len(disadvantage) > 0 {
		sources = append(sources, prefix+"d20-tests/advantage-disadvantage")
	}
	if luck != nil {
		sources = append(sources, HalflingSource)
	}
	for _, label := range advantage {
		if label == FeralInstinctAdvantage {
			sources = append(sources, feralInstinctSource)
		}
		if label == RemarkableAthleteAdvantage {
			sources = append(sources, RemarkableAthleteSource)
		}
		if source := WardSource(label); source != "" {
			sources = append(sources, source)
		}
	}
	if slices.Contains(disadvantage, IncapacitatedDisadvantage) {
		sources = append(sources, incapacitatedSource)
	}
	return die, &InitiativeRoll{Mode: mode, Dice: rolled, Advantage: advantage, Disadvantage: disadvantage, Luck: luck, SourceIDs: sources}, nil
}

// rollNaturalD20 keeps one face under the standard D20 Test cancellation
// rule. Only supported callers identify the source of each circumstance.
func rollNaturalD20(advantage, disadvantage []string, lucky bool, dice Dice) (int, []CheckDie, string, *LuckReroll, error) {
	mode := "ordinary"
	switch {
	case len(advantage) > 0 && len(disadvantage) == 0:
		mode = "advantage"
	case len(disadvantage) > 0 && len(advantage) == 0:
		mode = "disadvantage"
	}
	count := 1
	if mode != "ordinary" {
		count = 2
	}
	faces, luck, err := rollD20s(count, roller{lucky: lucky}, dice)
	if err != nil {
		return 0, nil, "", nil, err
	}
	rolled := []CheckDie{}
	kept := 0
	for i, value := range faces {
		rolled = append(rolled, CheckDie{Sides: 20, Value: value})
		if (mode == "advantage" && value > rolled[kept].Value) || (mode == "disadvantage" && value < rolled[kept].Value) {
			kept = i
		}
	}
	rolled[kept].Kept = true
	return rolled[kept].Value, rolled, mode, luck, nil
}
