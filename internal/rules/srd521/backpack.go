package srd521

import (
	"fmt"
	"slices"
	"strings"
)

const BackpackIdentity = "srd-5.2.1:content/items/backpack/variant/standard"
const BackpackStore = "backpack-store"
const BackpackContentsKey = "srd521_backpack_contents"
const BackpackVolumeKey = "srd521_backpack_volumes"

// ContainerLiquidKey holds how many ounces of water are in a vessel.
const ContainerLiquidKey = "srd521_water_ounces"

// Container is what a piece of gear holds (SRD 5.2.1 pp. 94-100).
type Container struct {
	Slug, Name string
	// Pounds is the most weight it holds, or 0 where the source sets no limit.
	Pounds int64
	// Volume is the room in it in thousandths of a cubic foot, or 0 when it holds no things.
	Volume int64
	// Ounces is how much liquid it holds, or 0.
	Ounces int
	// Sheets is a Map or Scroll Case: 10 sheets of paper or 5 of parchment.
	Sheets bool
	// Soft gear folds up when it is empty. Another container takes as much room as it holds.
	Soft bool

	// The rest is for magic containers (magic_containers.go). Space is room outside the
	// container itself, so that it always weighs Weighs pounds.
	Space  bool
	Weighs int64
	// Rift is a space that is torn open when another one is put into it.
	Rift bool
	// Long takes things that are too long for any other container.
	Long bool
	// AtHand has whatever is sought lying on top, a Bonus Action away.
	AtHand bool
	// Unfolds has to lie open before anybody reaches into it.
	Unfolds bool
	// pockets are parts with limits of their own, and shafts and longs count what an
	// Efficient Quiver holds.
	pockets       []pocket
	shafts, longs int
}

// caseSheets is what fills a Map or Scroll Case, in sheets of paper. A sheet of parchment
// counts for two.
const caseSheets = 10

// Ounces. Half a cubic foot of liquid is what a Bucket holds.
const pint, gallon, halfCubicFoot = 16, 128, 478

var containers = []Container{
	{Slug: "backpack", Name: "Backpack", Pounds: 30, Volume: 1000, Soft: true},
	{Slug: "barrel", Name: "Barrel", Volume: 4000, Ounces: 40 * gallon},
	{Slug: "basket", Name: "Basket", Pounds: 40, Volume: 2000},
	{Slug: "bottle-glass", Name: "Glass Bottle", Ounces: pint * 3 / 2},
	{Slug: "bucket", Name: "Bucket", Volume: 500, Ounces: halfCubicFoot},
	{Slug: "case-map-or-scroll", Name: "Map or Scroll Case", Sheets: true},
	{Slug: "chest", Name: "Chest", Volume: 12000},
	{Slug: "flask", Name: "Flask", Ounces: pint},
	{Slug: "jug", Name: "Jug", Ounces: gallon},
	{Slug: "pot-iron", Name: "Iron Pot", Ounces: gallon},
	{Slug: "pouch", Name: "Pouch", Pounds: 6, Volume: 200, Soft: true},
	{Slug: "sack", Name: "Sack", Pounds: 30, Volume: 1000, Soft: true},
	{Slug: "vial", Name: "Vial", Ounces: 4},
	{Slug: "waterskin", Name: "Waterskin", Ounces: 4 * pint, Soft: true},
}

// ContainerOf is the container that a catalogue identity names.
func ContainerOf(identity string) (Container, bool) {
	for _, all := range [][]Container{containers, magicContainers} {
		if i := slices.IndexFunc(all, func(c Container) bool { return EquipmentIdentityForSlug(c.Slug) == identity }); i >= 0 {
			return all[i], true
		}
	}
	return Container{}, false
}

// Packs reports a container that things can be put into.
func (c Container) Packs() bool { return c.Volume > 0 || c.Sheets || c.longs > 0 }

// Limits names what it holds.
func (c Container) Limits() string {
	switch {
	case c.pockets != nil:
		return "200 lb. and 25 cubic feet in each of its two side pouches, and 500 lb. and 64 cubic feet in the middle"
	case c.longs > 0:
		return fmt.Sprintf("%d Arrows or Bolts, loaded as ammunition, %d Javelins or things like them, and %d long things such as bows, staffs and Spears", quiverShots, c.shafts, c.longs)
	}
	var out []string
	if c.Pounds > 0 {
		out = append(out, fmt.Sprintf("%d lb.", c.Pounds))
	}
	if c.Volume > 0 {
		out = append(out, cubicFeet(c.Volume))
	}
	if c.Sheets {
		out = append(out, "10 sheets of paper or 5 of parchment")
	}
	return strings.Join(out, " and ")
}

func cubicFeet(milli int64) string {
	switch {
	case milli == 1000:
		return "1 cubic foot"
	case milli%1000 == 0:
		return fmt.Sprintf("%d cubic feet", milli/1000)
	case milli%500 == 0:
		return "half a cubic foot"
	}
	return fmt.Sprintf("1/%d cubic foot", 1000/milli)
}

// LiquidText names an amount of liquid in the largest unit that fits it.
func LiquidText(ounces int) string {
	n, unit := ounces, "ounce"
	switch {
	case ounces == halfCubicFoot:
		return "half a cubic foot"
	case ounces >= gallon && ounces%gallon == 0:
		n, unit = ounces/gallon, "gallon"
	case ounces == pint*3/2:
		return "1 1/2 pints"
	case ounces >= pint && ounces%pint == 0:
		n, unit = ounces/pint, "pint"
	}
	if n != 1 {
		unit += "s"
	}
	return fmt.Sprintf("%d %s", n, unit)
}

// BackpackContentMeasure is the weight and the room of one packed record.
type BackpackContentMeasure struct {
	Weight          Pounds
	VolumeMilliCuFt int64
	// Sheets is what it takes of a Map or Scroll Case, or 0 when it doesn't go in one.
	Sheets int
	// Identity is the listing that says how long it is, and Quantity how many there are.
	Identity string
	Quantity int
}

// CaseSheets is how much of a Map or Scroll Case the records of an identity take.
func CaseSheets(identity string, quantity int) int {
	switch identity {
	case EquipmentIdentityForSlug("paper"):
		return quantity
	case EquipmentIdentityForSlug("parchment"), EquipmentIdentityForSlug("map"):
		return 2 * quantity
	}
	if strings.HasPrefix(identity, itemIdentityPrefix+"spell-scroll/") {
		return 2 * quantity
	}
	return 0
}

// RoughVolume is the room an item takes that nobody measured. The source gives no volumes, so
// it goes by the Backpack, where 30 pounds fill 1 cubic foot. A hard vessel takes at least as
// much room as it holds.
func RoughVolume(identity string, weight Pounds, quantity int) int64 {
	weight = weight.normal()
	volume := (weight.Numerator*1000 + weight.Denominator*30 - 1) / (weight.Denominator * 30)
	if c, ok := ContainerOf(identity); ok && !c.Soft {
		// A cubic foot is a little more than 957 ounces.
		volume = max(volume, int64(quantity)*max(c.Volume, int64(c.Ounces)*1000/957))
	}
	return max(volume, int64(quantity))
}

// tooLong is gear that no container closes over, besides a weapon with the Heavy or Reach
// property.
var tooLong = []string{"ladder", "pole", "quarterstaff", "spear", "javelin", "trident", "lance", "ram-portable"}

// TooLong reports gear that is too long to pack.
func TooLong(identity string) bool {
	slug := packSlug(identity)
	w, ok := LookupWeapon(slug)
	return slices.Contains(tooLong, slug) || ok && (w.Has("heavy") || w.Has("reach"))
}

// Holds adds up what is in the container, or says why it doesn't fit.
func (c Container) Holds(items []BackpackContentMeasure) (Pounds, int64, error) {
	total := WholePounds(0)
	var volume int64
	sheets := 0
	for _, item := range items {
		if item.Weight.Denominator <= 0 || item.Weight.Numerator < 0 || item.VolumeMilliCuFt <= 0 || item.VolumeMilliCuFt > 1000000000000 {
			return total, volume, fmt.Errorf("Unknown or excessive contents weight/volume.")
		}
		total = total.Add(item.Weight)
		volume += item.VolumeMilliCuFt
		if c.Sheets {
			if sheets += item.Sheets; item.Sheets == 0 {
				return total, volume, fmt.Errorf("A %s holds only sheets of paper or parchment, maps and scrolls.", c.Name)
			}
			if sheets > caseSheets {
				return total, volume, fmt.Errorf("The %s holds %s.", c.Name, c.Limits())
			}
			continue
		}
		if c.Pounds > 0 && total.Over(c.Pounds) {
			return total, volume, fmt.Errorf("%s contents exceed %d lb.", c.Name, c.Pounds)
		}
		if c.Volume > 0 && volume > c.Volume {
			return total, volume, fmt.Errorf("%s contents exceed %s.", c.Name, cubicFeet(c.Volume))
		}
	}
	switch {
	case c.pockets != nil:
		return total, volume, c.inPockets(items)
	case c.longs > 0:
		return total, volume, c.inQuiver(items)
	}
	return total, volume, nil
}

type BackpackReceipt struct {
	RulesVersion string   `json:"rules_version"`
	Kind         string   `json:"kind"`
	Reason       string   `json:"reason"`
	Count        int      `json:"count"`
	SourceIDs    []string `json:"source_ids"`
}
