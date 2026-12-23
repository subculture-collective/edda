package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The Halfling's traits (SRD 5.2.1 PDF p. 84; adapted, see Attribution).
//
// Luck: "When you roll a 1 on the d20 of a D20 Test, you can reroll the die,
// and you must use the new roll." Edda takes the reroll by itself, because the
// new roll is never lower than a 1. It acts first, on the d20 as rolled, so a
// failed roll window, Heroic Inspiration, Indomitable and Reliable Talent see
// the new face. One D20 Test has one Luck reroll: with Advantage or
// Disadvantage only one die that shows a 1 is rolled again, and a second 1
// stands. rollD20s is the one place that applies it.
//
// Naturally Stealthy lets a Halfling Hide when only a creature at least one
// size larger obscures it, and Halfling Nimbleness lets it move through such a
// creature's space without stopping there. Both read the owner's ruling that
// the creature stands between the Halfling and its foes (combat.Between).

// HalflingSource is the species record that the Halfling's traits cite.
const HalflingSource = speciesSource + "halfling"

// LargerReason says why a creature of size other isn't at least one size
// larger than one of size own, or "". An unknown size is never larger.
func LargerReason(name, own, other string) string {
	mine, theirs := slices.Index(creatureSizes, own), slices.Index(creatureSizes, other)
	switch {
	case mine < 0:
		return "Your own size is unknown."
	case theirs < 0:
		return fmt.Sprintf("%s's size is unknown.", name)
	case theirs <= mine:
		return fmt.Sprintf("%s is %s and you are %s: it must be at least one size larger than you.", name, sizeName(other), sizeName(own))
	}
	return ""
}

// CreatureSpaceFeet is the width of the space a creature of size controls: 5
// feet up to Medium, then 5 more for each size. Zero is an unknown size.
func CreatureSpaceFeet(size string) int {
	i := slices.Index(creatureSizes, size)
	if i < 0 {
		return 0
	}
	return 5 * max(1, i-slices.Index(creatureSizes, "medium")+1)
}

func sizeName(size string) string { return strings.ToUpper(size[:1]) + size[1:] }

// LuckReroll records a d20 that showed a 1 and the roll that replaced it.
type LuckReroll struct {
	Rolled int `json:"rolled"`
	New    int `json:"new,omitempty"`
	// Creature names a roller other than the acting character.
	Creature string `json:"creature,omitempty"`
}

// Note tells the player about the reroll. Another character's new roll stays
// with the server.
func (r *LuckReroll) Note() string {
	switch {
	case r == nil:
		return ""
	case r.Creature != "":
		return fmt.Sprintf("%s's Luck: a 1 was rerolled.", r.Creature)
	}
	return fmt.Sprintf("Luck: %d rerolled to %d.", r.Rolled, r.New)
}

// LuckNoter is a dice source that keeps each Luck reroll made with it.
type LuckNoter interface {
	NoteLuck(LuckReroll)
}

// HasLuck reports that the character rerolls a 1 on its own D20 Tests.
func HasLuck(sheet *CharacterSheet) bool { return HasSpeciesTrait(sheet, TraitHalflingLuck) }

// roller is who rolls a D20 Test's d20s: whether Luck applies, and the name of
// a creature that is not the acting character.
type roller struct {
	lucky    bool
	creature string
}

// rollD20s rolls count d20s for one D20 Test. For a lucky roller the first die
// that shows a 1 is rolled once more and holds the new face.
func rollD20s(count int, by roller, dice Dice) ([]int, *LuckReroll, error) {
	if dice == nil {
		return nil, nil, fmt.Errorf("dice source required")
	}
	roll := func() (int, error) {
		face := dice.Intn(20) + 1
		if face < 1 || face > 20 {
			return 0, fmt.Errorf("dice source returned an invalid d20 value")
		}
		return face, nil
	}
	faces := make([]int, 0, 2)
	for range count {
		face, err := roll()
		if err != nil {
			return nil, nil, err
		}
		faces = append(faces, face)
	}
	i := slices.Index(faces, 1)
	if !by.lucky || i < 0 {
		return faces, nil, nil
	}
	face, err := roll()
	if err != nil {
		return nil, nil, err
	}
	faces[i] = face
	reroll := &LuckReroll{Rolled: 1, New: face, Creature: by.creature}
	if noter, ok := dice.(LuckNoter); ok {
		noter.NoteLuck(*reroll)
	}
	return faces, reroll, nil
}
