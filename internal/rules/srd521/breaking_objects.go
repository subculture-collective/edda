package srd521

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Breaking Objects (SRD 5.2.1 p. 178). See docs/scene-objects.md.

// ObjectBreakSource cites the rule.
const ObjectBreakSource = prefix + "rules-glossary/breaking-objects"

// ObjectBodyKey holds what an object of the scene is made of and what is left of it.
const ObjectBodyKey = "srd521_object_body"

// objectArmor is the Object Armor Class table.
var objectArmor = []struct {
	Material   string
	ArmorClass int
}{
	{"cloth", 11}, {"paper", 11}, {"rope", 11}, {"crystal", 13}, {"glass", 13}, {"ice", 13},
	{"wood", 15}, {"stone", 17}, {"iron", 19}, {"steel", 19}, {"mithral", 21}, {"adamantine", 23},
}

// objectHitPoints is the Object Hit Points table: the printed average, and the dice.
var objectHitPoints = []struct {
	Size               string
	Fragile, Resilient ObjectHP
}{
	{"tiny", ObjectHP{2, 1, 4}, ObjectHP{5, 2, 4}},
	{"small", ObjectHP{3, 1, 6}, ObjectHP{10, 3, 6}},
	{"medium", ObjectHP{4, 1, 8}, ObjectHP{18, 4, 8}},
	{"large", ObjectHP{5, 1, 10}, ObjectHP{27, 5, 10}},
}

// ObjectHP is one entry of that table.
type ObjectHP struct{ Average, Dice, Sides int }

// ObjectMaterials lists what an object can be made of.
func ObjectMaterials() []string {
	out := make([]string, len(objectArmor))
	for i, a := range objectArmor {
		out[i] = a.Material
	}
	return out
}

// ObjectSizes lists the sizes that have Hit Points. A bigger object is divided into
// sections of these sizes.
func ObjectSizes() []string {
	out := make([]string, len(objectHitPoints))
	for i, h := range objectHitPoints {
		out[i] = h.Size
	}
	return out
}

// ObjectArmorClass is the Armor Class of an object made of material, or 0.
func ObjectArmorClass(material string) int {
	for _, a := range objectArmor {
		if a.Material == material {
			return a.ArmorClass
		}
	}
	return 0
}

// ObjectHitPoints are the Hit Points of an object of this size.
func ObjectHitPoints(size string, fragile bool) (ObjectHP, bool) {
	for _, h := range objectHitPoints {
		if h.Size == size {
			if fragile {
				return h.Fragile, true
			}
			return h.Resilient, true
		}
	}
	return ObjectHP{}, false
}

// ObjectBody is an object that spells can damage. The storyteller, or the owner, agreed
// on what it is: nothing is guessed from its name.
type ObjectBody struct {
	MadeOf  string `json:"made_of"`
	Size    string `json:"size"`
	Fragile bool   `json:"fragile"`
	HP      int    `json:"hp"`
	MaxHP   int    `json:"max_hp"`
	// Holds is the container of the equipment list that it is, and Pints how much
	// liquid is in it.
	Holds string  `json:"container,omitempty"`
	Pints float64 `json:"pints,omitempty"`
	// Consumable is a Potion or a Scroll, which lacks the Resistance of other magic items.
	Consumable bool `json:"potion_or_scroll,omitempty"`
}

// NewObjectBody makes a whole object with the Hit Points of the table, or with rolled
// ones when dice isn't nil.
func NewObjectBody(material, size string, fragile bool, dice Dice) (ObjectBody, error) {
	b := ObjectBody{MadeOf: material, Size: size, Fragile: fragile}
	hp, ok := ObjectHitPoints(size, fragile)
	if !ok || ObjectArmorClass(material) == 0 {
		return b, fmt.Errorf("unsupported object")
	}
	b.MaxHP = hp.Average
	if dice != nil {
		_, total, err := RollCohortDice(hp.Dice, hp.Sides, dice)
		if err != nil {
			return b, err
		}
		b.MaxHP = total
	}
	b.HP = b.MaxHP
	return b, nil
}

// Valid reports a readable body.
func (b ObjectBody) Valid() bool {
	hp, ok := ObjectHitPoints(b.Size, b.Fragile)
	return ok && ObjectArmorClass(b.MadeOf) > 0 && b.MaxHP >= 1 && b.MaxHP <= hp.Dice*hp.Sides && b.HP >= 0 && b.HP <= b.MaxHP &&
		b.Pints >= 0 && (b.Pints == 0 || b.Pints <= LiquidPints(b.Holds)) && (b.Holds == "" || LiquidPints(b.Holds) > 0)
}

// AllDamage names every type of damage in a list of Resistances.
const AllDamage = "all"

// Takes damages the object and returns what it took. An object is immune to Poison and
// Psychic damage. resists are the types that it has Resistance to: a magic item to all
// damage (SRD 5.2.1 p. 206), and anything underwater to Fire damage.
func (b *ObjectBody) Takes(parts []DamagePart, resists ...string) int {
	byType := map[string]int{}
	for _, p := range parts {
		if p.Type != "poison" && p.Type != "psychic" {
			byType[p.Type] += max(p.Amount, 0)
		}
	}
	taken := 0
	for kind, amount := range byType {
		if slices.Contains(resists, kind) || slices.Contains(resists, AllDamage) {
			amount /= 2
		}
		taken += amount
	}
	b.HP = max(b.HP-taken, 0)
	return taken
}

// Left says what is left of the object, for the storyteller.
func (b ObjectBody) Left() string {
	kind := "resilient"
	if b.Fragile {
		kind = "fragile"
	}
	out := fmt.Sprintf("%s, %s, %s, AC %d, %d of %d Hit Points", b.MadeOf, b.Size, kind, ObjectArmorClass(b.MadeOf), b.HP, b.MaxHP)
	if b.Pints > 0 {
		out += ", with " + Pints(b.Pints) + " in it"
	} else if b.Holds != "" {
		out += ", empty"
	}
	return out
}

// Pints writes an amount of liquid.
func Pints(n float64) string {
	unit := " pints of liquid"
	if n == 1 {
		unit = " pint of liquid"
	}
	return strconv.FormatFloat(n, 'g', 4, 64) + unit
}

// LiquidContainers lists the containers of the equipment list that hold liquid.
func LiquidContainers() []string {
	return []string{"barrel", "bottle-glass", "flask", "jug", "pot-iron", "vial", "waterskin"}
}

// pintsIn is how many pints one unit of a printed capacity is.
var pintsIn = map[string]float64{"ounce": 1.0 / 16, "pint": 1, "gallon": 8}

// LiquidPints is how much liquid the container holds by its record, or 0.
func LiquidPints(slug string) float64 {
	if !slices.Contains(LiquidContainers(), slug) {
		return 0
	}
	l, err := EquipmentListingFor(EquipmentIdentityForSlug(slug))
	if err != nil || l.gear == nil {
		return 0
	}
	for _, m := range l.gear.Measures {
		if unit := pintsIn[strings.TrimSuffix(m.Unit, "s")]; unit > 0 && strings.HasSuffix(m.Name, "capacity") && m.Denominator > 0 {
			return unit * float64(m.Numerator) / float64(m.Denominator)
		}
	}
	return 0
}

// FillContainer says why the container can't hold this much, or "".
func FillContainer(slug string, pints float64) string {
	switch most := LiquidPints(slug); {
	case !slices.Contains(LiquidContainers(), slug):
		return "container must be one of " + strings.Join(LiquidContainers(), ", ")
	case pints < 0 || math.IsNaN(pints):
		return "pints can't be less than 0"
	case pints > most:
		return fmt.Sprintf("that container holds at most %s, not %s", Pints(most), Pints(pints))
	}
	return ""
}
