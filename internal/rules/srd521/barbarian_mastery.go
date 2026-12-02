package srd521

import (
	"fmt"
	"slices"
)

// The Barbarian's Weapon Mastery choices (SRD 5.2.1 PDF p. 29; adapted, see
// Attribution): two kinds of Simple or Martial melee weapon at level 1, three
// from level 4 and four from level 10. Like the Rogue's, they are choice
// storage only: the property each gives comes from the Weapons table and is
// played by the weapon attacks that read it, and no weapon in the inventory is
// mastered because of them. A completed Long Rest allows replacing exactly one
// choice. The choices are saved as the Weapon Mastery choices
// (stats.srd521_creation.weapon_mastery).
const (
	barbarianMasterySource = prefix + "barbarian/weapon-mastery"

	barbarianMasteryBase    = 2
	barbarianMasteryLevel4  = 4
	barbarianMasteryLevel10 = 10
)

// BarbarianMasteryKinds is how many kinds of weapon a Barbarian masters at a
// Barbarian level: 2, then 3 at level 4 and 4 at level 10.
func BarbarianMasteryKinds(level int) int {
	switch {
	case level >= barbarianMasteryLevel10:
		return 4
	case level >= barbarianMasteryLevel4:
		return 3
	}
	return barbarianMasteryBase
}

// barbarianMasteryWeapon returns the weapon a choice names (its Weapons table
// name) when a Barbarian can master it: a Simple or Martial melee weapon with
// a mastery property Edda plays. A ranged-only weapon is not a choice.
func barbarianMasteryWeapon(name string) (Weapon, error) {
	LookupWeapon(Dagger) // loads the table
	for _, w := range weaponsTable {
		if w.Name != name {
			continue
		}
		switch {
		case w.ProficiencyCategory != "simple" && w.ProficiencyCategory != "martial":
			return Weapon{}, fmt.Errorf("%s is not a Simple or Martial weapon", name)
		case w.AttackKind != "melee":
			return Weapon{}, fmt.Errorf("%s is not a melee weapon", name)
		case !playedMasteries[w.Mastery]:
			return Weapon{}, fmt.Errorf("%s has no mastery property Edda plays", name)
		}
		return w, nil
	}
	return Weapon{}, fmt.Errorf("unknown weapon %q", name)
}

// ValidateBarbarianMastery checks a Barbarian's Weapon Mastery choices at a
// Barbarian level: exactly BarbarianMasteryKinds different kinds of Simple or
// Martial melee weapon.
func ValidateBarbarianMastery(level int, choices []string) error {
	if level < 1 || level > 20 {
		return fmt.Errorf("a Barbarian level from 1 to 20 is required")
	}
	if want := BarbarianMasteryKinds(level); len(choices) != want {
		return fmt.Errorf("choose %d different kinds of melee weapon to master at Barbarian level %d", want, level)
	}
	for i, name := range choices {
		if slices.Contains(choices[:i], name) {
			return fmt.Errorf("choose different kinds of weapon: %s repeats", name)
		}
		if _, err := barbarianMasteryWeapon(name); err != nil {
			return err
		}
	}
	return nil
}

// ReplaceBarbarianMastery swaps exactly one mastered weapon for another when a
// Long Rest has finished. A rest that has only started, or was interrupted,
// changes nothing. It returns the new choices and leaves current untouched.
func ReplaceBarbarianMastery(level int, current []string, drop, add string, longRestFinished bool) ([]string, error) {
	if err := ValidateBarbarianMastery(level, current); err != nil {
		return nil, err
	}
	i := slices.Index(current, drop)
	switch {
	case !longRestFinished:
		return nil, fmt.Errorf("a Weapon Mastery weapon changes only when a Long Rest finishes")
	case i < 0:
		return nil, fmt.Errorf("replace one of the weapons you master")
	case slices.Contains(current, add):
		return nil, fmt.Errorf("you already master %s", add)
	}
	next := slices.Clone(current)
	next[i] = add
	if err := ValidateBarbarianMastery(level, next); err != nil {
		return nil, err
	}
	return next, nil
}
