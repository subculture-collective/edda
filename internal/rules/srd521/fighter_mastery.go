package srd521

import (
	"fmt"
	"slices"
	"strings"
)

const FighterMasteryChoice = "fighter-mastery-choice"
const FighterMasterySource = subclassCatalogue + "choice/fighter/weapon-mastery"

func IsWeaponMasteryChoice(kind string) bool {
	return kind == RangerMasteryChoice || kind == FighterMasteryChoice
}

func FighterMasteryCount(sheet *CharacterSheet) int {
	if !IsClassFeatureFixture(sheet) {
		return 0
	}
	level := fixtureClassLevel(sheet, "fighter")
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

// SelectMastery is the authoritative isolated class adapter shared by the
// initial explicit choice and one replacement on a completed Long Rest.
func SelectMastery(sheet *CharacterSheet, current []string, choiceKind, choice string, replacement bool) (next []string, source string, err error) {
	if replacement && choiceKind == "" {
		choiceKind = RangerMasteryChoice
		if FighterMasteryCount(sheet) != 0 {
			choiceKind = FighterMasteryChoice
		}
	}
	if choiceKind == RangerMasteryChoice {
		next, err = RangerMasterySelection(sheet, current, choice, replacement)
		return next, RangerMasterySource, err
	}
	count := FighterMasteryCount(sheet)
	if choiceKind != FighterMasteryChoice || count == 0 {
		return nil, "", fmt.Errorf("Weapon Mastery requires the isolated Fighter's own class level.")
	}
	known := FighterMasteryWeapons()
	parts := strings.Split(choice, ">")
	if !replacement && len(current) == 0 && correctMasteryKinds(parts, known, count) {
		return parts, FighterMasterySource, nil
	}
	if replacement && len(parts) == 2 && correctMasteryKinds(current, known, count) {
		if i := slices.Index(current, parts[0]); i >= 0 && slices.Contains(known, parts[1]) && !slices.Contains(current, parts[1]) {
			next := slices.Clone(current)
			next[i] = parts[1]
			return next, FighterMasterySource, nil
		}
	}
	return nil, "", fmt.Errorf("Choose %d distinct proficient Fighter weapon kinds once, or during a completed Long Rest replace exactly one current kind with a different eligible kind.", count)
}
