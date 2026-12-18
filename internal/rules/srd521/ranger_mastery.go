package srd521

import (
	"fmt"
	"slices"
	"strings"
)

const RangerMasteryChoice = "ranger-mastery-choice"
const RangerMasterySource = subclassCatalogue + "choice/ranger/weapon-mastery"

func RangerMasteryWeapons() []string {
	LookupWeapon(Dagger)
	var names []string
	for _, w := range weaponsTable {
		if WeaponProficient("ranger", w.ItemWeapon) && playedMasteries[w.Mastery] {
			names = append(names, w.Name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func SplitRangerMasteryRest(entry string) (base, choice string, ok bool) {
	base, choice, found := strings.Cut(entry, "+weapon-mastery=")
	return base, choice, !found || (choice != "" && !strings.Contains(choice, "+"))
}

func RangerMasterySelection(sheet *CharacterSheet, current []string, choice string, replacement bool) ([]string, error) {
	if !IsClassFeatureFixture(sheet) || fixtureClassLevel(sheet, "ranger") < 1 {
		return nil, fmt.Errorf("Weapon Mastery choice requires the isolated Ranger's own class level.")
	}
	known := RangerMasteryWeapons()
	left, right, ok := strings.Cut(choice, ">")
	if !ok || left == right || !slices.Contains(known, left) || !slices.Contains(known, right) {
		return nil, fmt.Errorf("Choose two distinct proficient weapon kinds with executed Weapon Mastery.")
	}
	if !replacement && len(current) == 0 {
		return []string{left, right}, nil
	}
	if replacement && len(current) == 2 && current[0] != current[1] && slices.Contains(known, current[0]) && slices.Contains(known, current[1]) {
		i := slices.Index(current, left)
		if i >= 0 && !slices.Contains(current, right) {
			next := slices.Clone(current)
			next[i] = right
			return next, nil
		}
	}
	return nil, fmt.Errorf("Mastery is chosen once; a completed Long Rest replaces one currently mastered weapon with a different one.")
}
