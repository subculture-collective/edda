package srd521

import "fmt"

// InitiativeRoll is the player's Initiative roll when Advantage or
// Disadvantage touches it (SRD 5.2.1 PDF pp. 7, 13, 29 and 184). With one of
// them two d20s are rolled and one is kept; with both they cancel and one is
// rolled.
type InitiativeRoll struct {
	Mode         string     `json:"mode"`
	Dice         []CheckDie `json:"dice"`
	Advantage    []string   `json:"advantage,omitempty"`
	Disadvantage []string   `json:"disadvantage,omitempty"`
	SourceIDs    []string   `json:"source_ids"`
}

// InitiativeCircumstances lists what gives the character's own Initiative roll
// Advantage or Disadvantage. Feral Instinct gives only Advantage: it cancels
// no surprise and adds no bonus. Being Invisible when Initiative is rolled
// gives Advantage too.
func InitiativeCircumstances(sheet *CharacterSheet, conditions Conditions) (advantage, disadvantage []string) {
	if HasFeature(sheet, FeatureFeralInstinct) {
		advantage = []string{FeralInstinctAdvantage}
	}
	if HasRemarkableAthlete(sheet) {
		advantage = append(advantage, RemarkableAthleteAdvantage)
	}
	if conditions.Has(ConditionInvisible) {
		advantage = append(advantage, InvisibleInitiative)
	}
	if conditions.IsIncapacitated() {
		disadvantage = []string{IncapacitatedDisadvantage}
	}
	return advantage, disadvantage
}

// RollInitiativeDie rolls the d20 once for the encounter and returns the kept
// value. The receipt is nil for an ordinary roll.
func RollInitiativeDie(advantage, disadvantage []string, dice Dice) (int, *InitiativeRoll, error) {
	die, rolled, mode, err := rollNaturalD20(advantage, disadvantage, dice)
	if err != nil {
		if dice == nil {
			return 0, nil, err
		}
		return 0, nil, fmt.Errorf("invalid initiative dice")
	}
	if len(advantage) == 0 && len(disadvantage) == 0 {
		return die, nil, nil
	}
	sources := []string{prefix + "combat/initiative", prefix + "d20-tests/advantage-disadvantage"}
	for _, label := range advantage {
		if label == FeralInstinctAdvantage {
			sources = append(sources, feralInstinctSource)
		}
		if label == RemarkableAthleteAdvantage {
			sources = append(sources, RemarkableAthleteSource)
		}
	}
	if len(disadvantage) > 0 {
		sources = append(sources, incapacitatedSource)
	}
	return die, &InitiativeRoll{Mode: mode, Dice: rolled, Advantage: advantage, Disadvantage: disadvantage, SourceIDs: sources}, nil
}

// rollNaturalD20 keeps one face under the standard D20 Test cancellation
// rule. Only supported callers identify the source of each circumstance.
func rollNaturalD20(advantage, disadvantage []string, dice Dice) (int, []CheckDie, string, error) {
	if dice == nil {
		return 0, nil, "", fmt.Errorf("dice source required")
	}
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
	rolled := []CheckDie{}
	kept := 0
	for i := range count {
		value := dice.Intn(20) + 1
		if value < 1 || value > 20 {
			return 0, nil, "", fmt.Errorf("invalid d20")
		}
		rolled = append(rolled, CheckDie{Sides: 20, Value: value})
		if (mode == "advantage" && value > rolled[kept].Value) || (mode == "disadvantage" && value < rolled[kept].Value) {
			kept = i
		}
	}
	rolled[kept].Kept = true
	return rolled[kept].Value, rolled, mode, nil
}
