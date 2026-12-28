package srd521

import "fmt"

// Lightning Spheres of a Ring of Shooting Stars (SRD 5.2.1 PDF p. 239): the user makes one to
// four spheres and concentrates on them, and a Bonus Action sends them at creatures. Edda
// keeps no map, so a sphere stays clear of everybody until its user sends it at somebody.
const (
	// LightningSpheresID is the power that makes the spheres, and SpheresStrike the Bonus
	// Action that sends them.
	LightningSpheresID = "lightning-spheres"
	SpheresStrike      = "send-lightning-spheres"

	spheresCost  = 2
	spheresReach = 125
)

// sphereDice is the damage of each sphere, by how many were made: one, two, three or four.
var sphereDice = []DamageDice{{"lightning", 4, 12}, {"lightning", 5, 4}, {"lightning", 2, 6}, {"lightning", 2, 4}}

// SpheresMade is how many spheres a choice makes, or 0 for another choice.
func SpheresMade(choice string) int {
	for n := range sphereDice {
		if choice == spheresChoice(n+1) {
			return n + 1
		}
	}
	return 0
}

func spheresChoice(n int) string { return fmt.Sprintf("spheres-%d", n) }

// SphereDamage is the damage of each of that many spheres.
func SphereDamage(made int) DamageDice {
	if made < 1 || made > len(sphereDice) {
		return DamageDice{}
	}
	return sphereDice[made-1]
}

// Words is the damage as a player reads it: "4d12 Lightning".
func (d DamageDice) Words() string {
	return fmt.Sprintf("%dd%d %s", d.Count, d.Sides, titleWord(d.Type))
}

// toldPowerChoices are the ways to use an item's own power.
func toldPowerChoices(id string) []SpellChoice {
	if id != LightningSpheresID {
		return nil
	}
	out := make([]SpellChoice, len(sphereDice))
	for n, d := range sphereDice {
		out[n] = SpellChoice{ID: spheresChoice(n + 1), Label: fmt.Sprintf("%s: %s damage each", countOf("sphere", n+1), d.Words())}
	}
	out[0].Label = "1 sphere: " + sphereDice[0].Words() + " damage"
	return out
}

// CountOf words a number of things: "1 sphere", "3 spheres".
func CountOf(thing string, n int) string { return countOf(thing, n) }
