package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Planar items take their user to another plane (SRD 5.2.1 PDF pp. 209, 216 and 253; adapted,
// see Attribution). Two of them cast Plane Shift or Gate, and the Well of Many Worlds opens a
// portal of its own. The travel spells carry them (travel_spells.go).
const (
	AmuletOfThePlanesID = "amulet-of-the-planes"
	CubeOfForceID       = "cube-of-force"
	CubicGateID         = "cubic-gate"
	WellOfManyWorldsID  = "well-of-many-worlds"

	// ItemPlanesKey is the plane that each side of a Cubic Gate is keyed to, in the
	// properties of the item.
	ItemPlanesKey = "srd521_planes"
	// ItemOpenKey marks a Well of Many Worlds whose cloth lies open somewhere.
	ItemOpenKey = "srd521_open"

	cubicGateSides = 6
	// AmuletDC is what the Intelligence (Arcana) check with an Amulet of the Planes has to
	// meet, and AmuletFeet how near the creatures are that a failure takes along.
	AmuletDC   = 15
	AmuletFeet = 15
	// WellFeet is how wide the portal of a Well of Many Worlds is. It stands within touchFeet.
	WellFeet = 6
	// wellRestDie is how many hours it takes before the Well can open another portal.
	wellRestDie = 8
)

// The planes of the amulet's table: 1d6 for the Inner Planes, and 1d8 for each half of the
// Outer Planes.
var (
	innerPlanes = []string{"Plane of Air", "Plane of Earth", "Plane of Fire", "Plane of Water", Feywild, "Shadowfell"}
	upperPlanes = []string{"Arborea", "Arcadia", "Beastlands", "Bytopia", "Elysium", "Mechanus", "Mount Celestia", "Ysgard"}
	lowerPlanes = []string{"Abyss", "Acheron", "Carceri", "Gehenna", "Hades", "Limbo", "Nine Hells", "Pandemonium"}
	// articledPlanes are the planes of the table that take an article: “in the Abyss”.
	articledPlanes = []string{Feywild, "Shadowfell", "Beastlands", "Abyss", "Nine Hells"}
)

// InPlane says that something is on a plane: “on the Astral Plane”, “in the Feywild”, “in
// Limbo”.
func InPlane(plane string) string {
	plane = PlaneName(plane)
	switch {
	case strings.Contains(plane, "Plane"):
		return "on the " + plane
	case slices.Contains(articledPlanes, plane):
		return "in the " + plane
	case slices.Contains(upperPlanes, plane), slices.Contains(lowerPlanes, plane):
		return "in " + plane
	}
	return "on the " + plane
}

// PlanarStray is where a failed check with an Amulet of the Planes takes its wearer.
type PlanarStray struct {
	D100 int `json:"d100"`
	// Die is the second roll, for a row with several planes, or 0.
	Die   int    `json:"die,omitempty"`
	Plane string `json:"plane"`
}

// RollStray rolls on the amulet's table. named is the plane that its wearer named.
func RollStray(named string, dice Dice) (PlanarStray, error) {
	_, d100, err := RollCohortDice(1, 100, dice)
	if err != nil {
		return PlanarStray{}, err
	}
	stray, among := PlanarStray{D100: d100, Plane: PlaneName(named)}, []string(nil)
	switch {
	case d100 <= 60:
	case d100 <= 70:
		among = innerPlanes
	case d100 <= 80:
		among = upperPlanes
	case d100 <= 90:
		among = lowerPlanes
	default:
		stray.Plane = AstralPlane
	}
	if among != nil {
		if _, stray.Die, err = RollCohortDice(1, len(among), dice); err != nil {
			return PlanarStray{}, err
		}
		stray.Plane = among[stray.Die-1]
	}
	return stray, nil
}

// RollSides keys the sides of a new Cubic Gate: one to the Material Plane and the others to
// five different planes. The source leaves those to the GM, and Edda rolls them.
func RollSides(dice Dice) ([]string, error) {
	left := slices.Concat(innerPlanes, upperPlanes, lowerPlanes, []string{AstralPlane})
	sides := []string{MaterialPlane}
	for len(sides) < cubicGateSides {
		_, n, err := RollCohortDice(1, len(left), dice)
		if err != nil {
			return nil, err
		}
		sides, left = append(sides, left[n-1]), slices.Delete(left, n-1, n)
	}
	return sides, nil
}

// readSides are the planes of a Cubic Gate's sides, or nil for a cube whose planes nobody has
// set.
func readSides(properties []byte) []string {
	var p struct {
		Planes []string `json:"srd521_planes"`
	}
	if json.Unmarshal(properties, &p) != nil || len(p.Planes) != cubicGateSides || slices.Contains(p.Planes, "") {
		return nil
	}
	return p.Planes
}

// SidesText names the planes of a cube's sides.
func SidesText(sides []string) string {
	var out []string
	for _, plane := range sides {
		if in := InPlane(plane); strings.Contains(in, " the ") {
			plane = "the " + plane
		}
		out = append(out, plane)
	}
	return joinWords(out)
}

// joinWords lists words: “a”, “a and b”, “a, b and c”.
func joinWords(words []string) string {
	if len(words) < 2 {
		return strings.Join(words, "")
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

// From is the trip that an item makes. None needs the forked metal rod of Plane Shift.
func (t Trip) From(item ItemFacts, sides []string) Trip {
	t.Rod = false
	switch item.ID {
	case CubicGateID:
		t.Keyed = sides
	case AmuletOfThePlanesID:
		t.Strays = AmuletFeet
	}
	return t
}

// Unkeyed says why a trip can't end on a plane, or "".
func (t Trip) Unkeyed(plane string) string {
	if len(t.Keyed) == 0 || plane == "" || slices.ContainsFunc(t.Keyed, func(side string) bool { return SamePlane(side, plane) }) {
		return ""
	}
	return fmt.Sprintf("No side of the Cubic Gate is keyed to that plane. They are keyed to %s.", SidesText(t.Keyed))
}

// openWell is the portal of a Well of Many Worlds. It is no spell, so nothing dispels it.
func openWell() StorySpell {
	return StorySpell{CohortSpell: itemPowers[WellOfManyWorldsID], Open: true, Once: true,
		Effect: fmt.Sprintf("The cloth lies unfolded on a solid surface and is a round portal, %d feet across, to a place on another plane or world. Nobody can choose where it leads. It works both ways, and any creature can go through. It stays open until a creature within 5 feet of the cloth folds it up with a Magic action.", WellFeet),
		Tells:  "Through the portal"}
}
