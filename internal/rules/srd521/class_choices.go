package srd521

import (
	"fmt"
	"slices"
)

// A class offers choices of its own between levels: a subclass, a Fighting
// Style, Expertise, or the spells it prepares. Here they are resolved for
// every class in one place, on that class's part of the record.

type classChoice struct {
	class   string
	resolve func(b *Build, sheet *CharacterSheet, entry string) (*CreationChoiceReceipt, *Build, error)
}

var classChoices = map[string]classChoice{
	ChoosePaladinStyle: {"paladin", func(b *Build, sheet *CharacterSheet, entry string) (*CreationChoiceReceipt, *Build, error) {
		receipt, features, err := ResolvePaladinStyle(b, sheet, entry)
		if err != nil {
			return nil, nil, err
		}
		next := *b
		next.Features = features
		return receipt, &next, nil
	}},
	ChooseRangerStyle: {"ranger", func(b *Build, sheet *CharacterSheet, entry string) (*CreationChoiceReceipt, *Build, error) {
		receipt, cohort, err := ResolveRangerStyle(b, sheet, entry)
		if err != nil {
			return nil, nil, err
		}
		next, casting := *b, *b.Casting
		casting.SpellCohort, next.Casting = cohort, &casting
		return receipt, &next, nil
	}},
	ChooseRogueExpert:   {"rogue", ResolveRogueExpertise},
	ChooseRangerDeft:    {"ranger", ResolveRangerDeftChoice},
	ChooseRanger:        {"ranger", ResolveRangerChoice},
	ChooseCleric:        {"cleric", ResolveClericChoice},
	ChoosePaladinSpells: {"paladin", ResolvePaladinSpellChoice},
	ChooseDruid:         {"druid", ResolveDruidChoice},
	ChooseSorcerer:      {"sorcerer", ResolveSorcererChoice},
	ChooseBard:          {"bard", ResolveBardChoice},
	ChooseWarlock:       {"warlock", ResolveWarlockChoice},
}

// subclassChoices are the subclasses chosen between levels. The other classes
// choose theirs with the level that gives it.
var subclassChoices = map[string]string{OpenHand: "monk", OathOfDevotion: "paladin"}

// ClassChoiceKind reports a choice ResolveClassChoice settles.
func ClassChoiceKind(kind string) bool { return classChoices[kind].resolve != nil }

// ResolveClassChoice settles one choice of the class it belongs to and returns
// the character's record with it.
func ResolveClassChoice(b *Build, sheet *CharacterSheet, level int, kind, entry string) (*CreationChoiceReceipt, *Build, error) {
	choice, ok := classChoices[kind]
	if class := subclassChoices[entry]; kind == ChooseSubclass && class != "" {
		choice, ok = classChoice{class, resolveSubclass(level)}, true
	}
	if !ok || b == nil {
		return nil, nil, fmt.Errorf("unavailable class choice")
	}
	if !b.Multi() {
		return choice.resolve(b, sheet, entry)
	}
	part, classLevel := b.Part(choice.class, level)
	if part == nil {
		return nil, nil, fmt.Errorf("that choice needs a %s", featureClassLabels[choice.class])
	}
	if kind == ChooseSubclass {
		choice.resolve = resolveSubclass(classLevel)
	}
	receipt, next, err := choice.resolve(part, sheet.As(choice.class), entry)
	if err != nil {
		return nil, nil, err
	}
	whole := b.copied()
	if err := whole.Merge(next); err != nil {
		return nil, nil, err
	}
	if reason := whole.repeatedStyle(level); reason != "" {
		return nil, nil, playerError(reason)
	}
	return receipt, whole, nil
}

func resolveSubclass(level int) func(*Build, *CharacterSheet, string) (*CreationChoiceReceipt, *Build, error) {
	return func(b *Build, sheet *CharacterSheet, entry string) (*CreationChoiceReceipt, *Build, error) {
		receipt, err := ResolveCreationChoice(sheet, b.Class, level, ChooseSubclass, entry)
		if err != nil {
			return nil, nil, err
		}
		next := *b
		if b.Monk != nil {
			monk := *b.Monk
			monk.Subclass, next.Monk = entry, &monk
			return receipt, &next, nil
		}
		features := b.Features.clone()
		features.Subclass, next.Features = entry, &features
		return receipt, &next, nil
	}
}

// copied is the record with class lists of its own, so changing it leaves b.
func (b *Build) copied() *Build {
	out := *b
	out.Classes = slices.Clone(b.Classes)
	if b.Features != nil {
		features := b.Features.clone()
		out.Features = &features
	}
	return &out
}
