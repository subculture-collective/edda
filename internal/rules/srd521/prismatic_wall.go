package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Prismatic Wall raises seven layers of light, one behind another (SRD 5.2.1 PDF
// pp. 155–156; adapted, see Attribution). A creature that goes through takes them in
// order, and they can be destroyed only in that order.
const (
	PrismaticWallSpell = "prismatic-wall"

	// WallGlobe is its other shape besides WallFlat.
	WallGlobe = "globe"

	// PrismaticNear is how close to the wall a creature that sees it can be blinded, for
	// PrismaticBlinds seconds.
	PrismaticNear   = 20
	PrismaticBlinds = 60
	// The light that the wall sheds, in feet.
	PrismaticBright = 100
	PrismaticDim    = 100

	// What besides damage destroys a layer.
	MeansWind     = "strong-wind"
	MeansPassage  = "passage"
	MeansDaylight = "daylight"
	MeansDispel   = "dispel-magic"
)

// PrismaticLayer is one layer of a Prismatic Wall.
type PrismaticLayer struct {
	Color string
	// Damage is the type of the damage it deals, or "" for the last two, which give
	// Condition instead.
	Damage    string
	Condition string
	// Breaks is the type of damage that destroys it, once it has taken At. Means is
	// what else does, and By says it.
	Breaks string
	At     int
	Means  string
	By     string
}

var prismaticLayers = []PrismaticLayer{
	{Color: "red", Damage: "fire", Breaks: "cold", At: 25},
	{Color: "orange", Damage: "acid", Means: MeansWind, By: "a strong wind"},
	{Color: "yellow", Damage: "lightning", Breaks: "force", At: 60},
	{Color: "green", Damage: "poison", Means: MeansPassage, By: "Passwall, or another spell of level 5 or higher that opens a portal on a solid surface"},
	{Color: "blue", Damage: "cold", Breaks: "fire", At: 25},
	{Color: "indigo", Condition: ConditionRestrained, Means: MeansDaylight, By: "the Bright Light of the Daylight spell"},
	{Color: "violet", Condition: ConditionBlinded, Means: MeansDispel, By: "Dispel Magic"},
}

// PrismaticLayers are the layers of the wall in order.
func PrismaticLayers() []PrismaticLayer { return slices.Clone(prismaticLayers) }

// PrismaticLeft are the layers left of a wall that lost the first gone.
func PrismaticLeft(gone int) []PrismaticLayer {
	return slices.Clone(prismaticLayers[min(max(0, gone), len(prismaticLayers)):])
}

// PrismaticMeans are what besides damage destroys a layer.
func PrismaticMeans() []string {
	out := []string{}
	for _, l := range prismaticLayers {
		if l.Means != "" {
			out = append(out, l.Means)
		}
	}
	return out
}

// Needs says what destroys the layer.
func (l PrismaticLayer) Needs() string {
	if l.Means != "" {
		return l.By
	}
	return fmt.Sprintf("%d %s damage", l.At, strings.ToUpper(l.Breaks[:1])+l.Breaks[1:])
}

// Strike is what the layer does to a creature that goes through it.
func (l PrismaticLayer) Strike() WardStrike {
	s := WardStrike{Name: "the " + l.Color + " layer of the Prismatic Wall", Source: PrismaticWallSpell, Ability: "dexterity", Condition: l.Condition}
	if l.Damage != "" {
		s.Damage, s.Half = []DamageDice{{l.Damage, 12, 6}}, true
	}
	return s
}

// PrismaticGlare is what the light of the wall does to a creature that sees it from
// near.
func PrismaticGlare() WardStrike {
	return WardStrike{Name: "the light of the Prismatic Wall", Source: PrismaticWallSpell, Ability: "constitution", Condition: ConditionBlinded, Seconds: PrismaticBlinds}
}

// prismaticEffect is what a casting with choice does.
func prismaticEffect(choice string) string {
	shape := "a vertical wall up to 90 feet long and 30 feet high, or a globe up to 30 feet across"
	switch choice {
	case WallFlat:
		shape = "a vertical wall up to 90 feet long, 30 feet high and 1 inch thick"
	case WallGlobe:
		shape = "a globe up to 30 feet across"
	}
	order := []string{}
	for _, l := range prismaticLayers {
		order = append(order, l.Color)
	}
	return "Opaque light in seven colors springs up: " + shape + ". It sheds Bright Light for 100 feet and Dim Light for 100 feet more. The caster and the creatures named at the casting pass through it and stay near it without harm. Another creature that can see the wall and moves within 20 feet of it, or starts its turn there, makes a Constitution saving throw or is Blinded for 1 minute. One that reaches into the wall or passes through it takes the layers one at a time, " + strings.Join(order, ", ") + ", and makes a Dexterity saving throw against each. The first five deal 12d6 Fire, Acid, Lightning, Poison and Cold damage, or half as much on a success. The indigo layer gives the Restrained condition, and three failed Constitution saving throws after that turn the creature to stone. The violet layer gives the Blinded condition, and a failed Wisdom saving throw after that takes the creature to another plane. No spell can be cast through the wall, and no attack at range goes through it. Each layer is destroyed only by its own means, in that order. Dispel Magic destroys only the violet layer, and Antimagic Field does nothing to the wall."
}
