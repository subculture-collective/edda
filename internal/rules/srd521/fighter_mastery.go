package srd521

import (
	"fmt"
	"slices"
	"strings"
)

const FighterMasteryChoice = "fighter-mastery-choice"
const PaladinMasteryChoice = "paladin-mastery-choice"
const PaladinMasterySource = subclassCatalogue + "choice/paladin/weapon-mastery"
const FighterMasterySource = subclassCatalogue + "choice/fighter/weapon-mastery"

// A Barbarian and a Rogue master their first weapons at creation, so these
// kinds list the weapons and record a choice an older character never made.
const (
	BarbarianMasteryChoice = "barbarian-mastery-choice"
	RogueMasteryChoice     = "rogue-mastery-choice"
)

// masteryClass is one class whose weapon kinds are chosen together and
// replaced one at a time as a Long Rest ends.
type masteryClass struct {
	Kind, Name, Source string
	count              func(*CharacterSheet) int
	weapons            func() []string
}

var masteryClasses = []masteryClass{
	{FighterMasteryChoice, "Fighter", FighterMasterySource, FighterMasteryCount, FighterMasteryWeapons},
	{PaladinMasteryChoice, "Paladin", PaladinMasterySource, PaladinMasteryCount, PaladinMasteryWeapons},
	{BarbarianMasteryChoice, "Barbarian", barbarianMasterySource, barbarianMasteryCount, BarbarianMasteryWeapons},
	{RogueMasteryChoice, "Rogue", rogueMasterySource, rogueMasteryCount, RogueMasteryWeapons},
	{RangerMasteryChoice, "Ranger", RangerMasterySource, rangerMasteryCount, RangerMasteryWeapons},
}

func masteryClassOf(sheet *CharacterSheet) (masteryClass, bool) {
	i := slices.IndexFunc(masteryClasses, func(c masteryClass) bool { return c.count(sheet) > 0 })
	if i < 0 {
		return masteryClass{}, false
	}
	return masteryClasses[i], true
}

// MasteryChange is one class's mastered weapon kinds before and after a choice.
type MasteryChange struct {
	Class, Source string
	Before, After []string
}

// ChangeMastery is SelectMastery on a character's saved choices. With several
// classes, each has its own: kind names the class, and a replacement as a Long
// Rest ends finds the one that masters the weapon it gives up.
func ChangeMastery(stats []byte, sheet *CharacterSheet, kind, choice string, replacement bool) (MasteryChange, error) {
	change := func(class string) (MasteryChange, error) {
		current, err := ClassMasteries(stats, class)
		if err != nil {
			return MasteryChange{}, fmt.Errorf("Saved Weapon Mastery choices are invalid.")
		}
		next, source, err := SelectMastery(sheet.As(class), current, kind, choice, replacement)
		return MasteryChange{class, source, current, next}, err
	}
	if len(sheet.Classes) == 0 {
		return change("")
	}
	refused := fmt.Errorf("%s needs that class.", MasteryLabel(kind))
	for _, c := range masteryClasses {
		class := strings.ToLower(c.Name)
		if kind != "" && c.Kind != kind || c.count(sheet.As(class)) == 0 || !sheet.hasClass(class) {
			continue
		}
		changed, err := change(class)
		if err == nil {
			return changed, nil
		}
		refused = err
	}
	return MasteryChange{}, refused
}

// ListMasteries is MasteryList on a character's saved choices.
func ListMasteries(stats []byte, sheet *CharacterSheet, kind string) (reason string, options []string, ok bool) {
	class := ""
	for _, c := range masteryClasses {
		if c.Kind == kind {
			class = strings.ToLower(c.Name)
		}
	}
	current, err := ClassMasteries(stats, class)
	if err != nil {
		return "", nil, false
	}
	return MasteryList(sheet.As(class), kind, current)
}

// MasteryLabel names the class of a Weapon Mastery choice.
func MasteryLabel(kind string) string {
	for _, c := range masteryClasses {
		if c.Kind == kind {
			return c.Name + " Weapon Mastery"
		}
	}
	return "Weapon Mastery"
}

// MasteryList says what a Weapon Mastery choice of kind asks for and lists the
// weapon kinds sheet's holder can master, next to the ones it does.
func MasteryList(sheet *CharacterSheet, kind string, current []string) (reason string, options []string, ok bool) {
	c, ok := masteryClassOf(sheet)
	if !ok || c.Kind != kind {
		return "", nil, false
	}
	return fmt.Sprintf("Select %d proficient weapon kinds, or replace one when a Long Rest completes.", c.count(sheet)),
		[]string{"Available weapon kinds: " + strings.Join(c.weapons(), ", ") + ".", "Current mastery: " + strings.Join(current, ", ") + "."}, true
}

func rangerMasteryCount(sheet *CharacterSheet) int {
	if !IsClassFeatureFixture(sheet) || fixtureClassLevel(sheet, "ranger") < 1 {
		return 0
	}
	return 2
}

func barbarianMasteryCount(sheet *CharacterSheet) int {
	if !IsClassFeatureFixture(sheet) || fixtureClassLevel(sheet, "barbarian") < 1 {
		return 0
	}
	return BarbarianMasteryKinds(fixtureClassLevel(sheet, "barbarian"))
}

func rogueMasteryCount(sheet *CharacterSheet) int {
	if !IsClassFeatureFixture(sheet) || fixtureClassLevel(sheet, "rogue") < 1 {
		return 0
	}
	return RogueMasteryKinds
}

// BarbarianMasteryWeapons are the weapon kinds a Barbarian can master.
func BarbarianMasteryWeapons() []string {
	return masterable(func(name string) bool { _, err := barbarianMasteryWeapon(name); return err == nil })
}

// RogueMasteryWeapons are the weapon kinds a Rogue can master.
func RogueMasteryWeapons() []string {
	return masterable(func(name string) bool { _, err := rogueMasteryWeapon(name); return err == nil })
}

func masterable(can func(string) bool) []string {
	LookupWeapon(Dagger) // loads the table
	var names []string
	for _, w := range weaponsTable {
		if can(w.Name) {
			names = append(names, w.Name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func IsWeaponMasteryChoice(kind string) bool {
	return slices.ContainsFunc(masteryClasses, func(c masteryClass) bool { return c.Kind == kind })
}

func FighterMasteryCount(sheet *CharacterSheet) int {
	if !IsClassFeatureFixture(sheet) {
		return 0
	}
	return fighterMasteryCount(fixtureClassLevel(sheet, "fighter"))
}

func fighterMasteryCount(level int) int {
	switch {
	case level >= 16:
		return 6
	case level >= 10:
		return 5
	case level >= 4:
		return 4
	case level >= 1:
		return 3
	default:
		return 0
	}
}

func PaladinMasteryCount(sheet *CharacterSheet) int {
	if level := PaladinLevel(sheet); level >= 1 && level <= 20 {
		return 2
	}
	return 0
}

func PaladinMasteryWeapons() []string { return masteryWeapons("paladin") }

func FighterMasteryWeapons() []string {
	return masteryWeapons("fighter")
}

func masteryWeapons(class string) []string {
	LookupWeapon(Dagger)
	var names []string
	for _, w := range weaponsTable {
		if WeaponProficient(class, w.ItemWeapon) && playedMasteries[w.Mastery] {
			names = append(names, w.Name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func correctMasteryKinds(kinds, known []string, count int) bool {
	if len(kinds) != count || count == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, kind := range kinds {
		if seen[kind] || !slices.Contains(known, kind) {
			return false
		}
		seen[kind] = true
	}
	return true
}

// SelectMastery is the one reader of the initial explicit choice and of the
// one replacement a completed Long Rest allows.
func SelectMastery(sheet *CharacterSheet, current []string, choiceKind, choice string, replacement bool) (next []string, source string, err error) {
	class, ok := masteryClassOf(sheet)
	if replacement && choiceKind == "" {
		choiceKind = class.Kind
	}
	if choiceKind == RangerMasteryChoice {
		next, err = RangerMasterySelection(sheet, current, choice, replacement)
		return next, RangerMasterySource, err
	}
	if !ok || choiceKind != class.Kind {
		return nil, "", fmt.Errorf("%s needs that class.", MasteryLabel(choiceKind))
	}
	count, known := class.count(sheet), class.weapons()
	parts := strings.Split(choice, ">")
	if !replacement && len(current) == 0 && correctMasteryKinds(parts, known, count) {
		return parts, class.Source, nil
	}
	if replacement && len(parts) == 2 && correctMasteryKinds(current, known, count) {
		if i := slices.Index(current, parts[0]); i >= 0 && slices.Contains(known, parts[1]) && !slices.Contains(current, parts[1]) {
			next := slices.Clone(current)
			next[i] = parts[1]
			return next, class.Source, nil
		}
	}
	return nil, "", fmt.Errorf("Choose %d distinct proficient %s weapon kinds once, or during a completed Long Rest replace exactly one current kind with a different eligible kind.", count, class.Name)
}
