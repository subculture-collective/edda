package srd521

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Carried load, the Mounts and Cargo pull limit and barding follow SRD 5.2.1
// p. 100, for the eight table animals only. A capacity is the table value as
// written; nothing is derived from Strength, size or a trait, and the source
// states no overload penalty, so a load above capacity is unavailable.

const (
	CarryingSourceID = "srd-5.2.1:content/equipment/mounts-and-vehicles"
	PullSourceID     = "srd-5.2.1:content/equipment/mounts-and-cargo"
	BardingSourceID  = "srd-5.2.1:content/equipment/barding"
)

// pullFactor is how many times its carrying capacity an animal can pull.
const pullFactor = 5

// Pounds is an exact weight as a reduced fraction of a pound.
type Pounds struct {
	Numerator   int64 `json:"numerator"`
	Denominator int64 `json:"denominator"`
}

// WholePounds is a weight of n pounds.
func WholePounds(n int64) Pounds { return Pounds{Numerator: n, Denominator: 1} }

func reducePounds(numerator, denominator int64) Pounds {
	a, b := numerator, denominator
	for b != 0 {
		a, b = b, a%b
	}
	if a < 0 {
		a = -a
	}
	if a == 0 {
		return WholePounds(0)
	}
	return Pounds{Numerator: numerator / a, Denominator: denominator / a}
}

// normal treats the zero value as no weight.
func (p Pounds) normal() Pounds {
	if p.Denominator == 0 {
		return WholePounds(0)
	}
	return p
}

// Add sums two weights exactly.
func (p Pounds) Add(q Pounds) Pounds {
	p, q = p.normal(), q.normal()
	return reducePounds(p.Numerator*q.Denominator+q.Numerator*p.Denominator, p.Denominator*q.Denominator)
}

// Less takes a part's weight away, and is never below nothing.
func (p Pounds) Less(q Pounds) Pounds {
	p, q = p.normal(), q.normal()
	if q.GreaterThan(p) {
		return WholePounds(0)
	}
	return reducePounds(p.Numerator*q.Denominator-q.Numerator*p.Denominator, p.Denominator*q.Denominator)
}

// Times is the weight of n units.
func (p Pounds) Times(n int64) Pounds {
	p = p.normal()
	return reducePounds(p.Numerator*n, p.Denominator)
}

// Over reports whether the weight is more than limit whole pounds.
func (p Pounds) Over(limit int64) bool {
	p = p.normal()
	return p.Numerator > limit*p.Denominator
}

// String writes the weight, for example "430 lb." or "58 1/2 lb.".
func (p Pounds) String() string {
	p = p.normal()
	whole, rest := p.Numerator/p.Denominator, p.Numerator%p.Denominator
	switch {
	case rest == 0:
		return strconv.FormatInt(whole, 10) + " lb."
	case whole == 0:
		return fmt.Sprintf("%d/%d lb.", rest, p.Denominator)
	}
	return fmt.Sprintf("%d %d/%d lb.", whole, rest, p.Denominator)
}

// tableWeight is one catalogue row's printed weight. A dash, and the weight of
// a filled container whose contents no record states, leave it unlisted.
type tableWeight struct {
	listed bool
	// bundle marks a row whose weight is for its listed bundle of pieces.
	bundle bool
	pounds Pounds
}

// readRow reads the weight from the one payload of a mundane batch's typed
// details, with the armor or weapon categories a magic item's base names.
func (l *EquipmentListing) readRow(details any) error {
	data, err := json.Marshal(details)
	if err != nil {
		return err
	}
	type fraction struct {
		Listed      bool   `json:"listed"`
		Numerator   int64  `json:"pounds_numerator"`
		Denominator int64  `json:"pounds_denominator"`
		Condition   string `json:"condition"`
	}
	var row struct {
		Armor *struct {
			Category string `json:"armor_category"`
			Pounds   int64  `json:"weight_pounds"`
		} `json:"armor"`
		Weapon *struct {
			Proficiency string   `json:"proficiency_category"`
			Attack      string   `json:"attack_kind"`
			Weight      fraction `json:"weight"`
		} `json:"weapon"`
		Gear *struct {
			Contents []ItemGearContent `json:"contents"`
			Traits   []string          `json:"traits"`
			Weight   fraction          `json:"weight"`
			Measures []ItemGearMeasure `json:"measures"`
		} `json:"gear"`
		Tool *ItemTool `json:"tool"`
	}
	if err := json.Unmarshal(data, &row); err != nil {
		return err
	}
	printed := func(f fraction) tableWeight {
		if !f.Listed || f.Denominator <= 0 || f.Condition != "" && f.Condition != "none" {
			return tableWeight{}
		}
		return tableWeight{listed: true, pounds: reducePounds(f.Numerator, f.Denominator)}
	}
	switch {
	case row.Armor != nil:
		l.armor, l.weight = row.Armor.Category, tableWeight{listed: row.Armor.Pounds > 0, pounds: WholePounds(row.Armor.Pounds)}
	case row.Weapon != nil:
		l.proficiency, l.attack, l.weight = row.Weapon.Proficiency, row.Weapon.Attack, printed(row.Weapon.Weight)
	case row.Gear != nil:
		l.gear = &ItemGear{Measures: row.Gear.Measures, Contents: row.Gear.Contents, Traits: row.Gear.Traits}
		l.weight = printed(row.Gear.Weight)
		for _, m := range row.Gear.Measures {
			l.weight.bundle = l.weight.bundle || m.Name == "bundle-amount"
		}
	case row.Tool != nil:
		l.tool = row.Tool
		l.weight = tableWeight{listed: row.Tool.Weight.Listed && row.Tool.Weight.Pounds > 0, pounds: WholePounds(int64(row.Tool.Weight.Pounds))}
	default:
		return errors.New("the row has no weighed payload")
	}
	return nil
}

// Barding is the priced, weighted variant of one Light, Medium or Heavy armor
// record. It states no Armor Class, Strength, Stealth, training or don and doff
// entry: the source gives a mount none, so barding is only weighed and priced.
type Barding struct {
	Armor   string `json:"armor"`
	Name    string `json:"name"`
	PriceCP int64  `json:"price_cp"`
	Weight  Pounds `json:"weight"`
}

// ErrNoBarding is the reason an identity has no barding.
var ErrNoBarding = errors.New("barding derives only from a Light, Medium or Heavy armor record of the Armor table; Shield barding is not supported")

// BardingFor derives the barding of an Armor table record: four times its cost
// and twice its weight.
func BardingFor(armorIdentity string) (Barding, error) {
	listing, err := EquipmentListingFor(armorIdentity)
	if errors.Is(err, ErrNoEquipmentListing) {
		return Barding{}, ErrNoBarding
	}
	if err != nil {
		return Barding{}, err
	}
	if listing.Category != "armor" || !slices.Contains([]string{"light", "medium", "heavy"}, listing.armor) || !listing.weight.listed {
		return Barding{}, ErrNoBarding
	}
	return Barding{Armor: listing.Identity, Name: listing.Name + " barding", PriceCP: 4 * listing.PriceCP, Weight: listing.weight.pounds.Times(2)}, nil
}

// CargoRecord is what one inventory record says about its weight.
type CargoRecord struct {
	// Identity is the catalogue variant the record names, if any.
	Identity string
	// Barding is the armor variant a barding record is derived from.
	Barding string
	// ListedUnit reports that one unit of the record is one listed row, as a
	// bought item is. Only then is a bundle row's weight its own.
	ListedUnit bool
	Quantity   int
}

// ErrUnknownWeight is the reason a record cannot be loaded.
var ErrUnknownWeight = errors.New("no catalogue row gives this record an exact weight")

// NoListedWeight reports catalogue gear whose row prints a dash for its weight.
func NoListedWeight(identity string) bool {
	listing, err := EquipmentListingFor(identity)
	return err == nil && !listing.weight.listed
}

// CargoWeight is the record's exact weight: unit weight times quantity, from
// the item catalogues, the barding derivation or a carried Rowboat's p. 100
// weight. A name or description never supplies a weight.
func CargoWeight(r CargoRecord) (Pounds, error) {
	if r.Quantity < 1 {
		return Pounds{}, ErrUnknownWeight
	}
	unit, err := cargoUnitWeight(r)
	if err != nil {
		return Pounds{}, err
	}
	return unit.Times(int64(r.Quantity)), nil
}

func cargoUnitWeight(r CargoRecord) (Pounds, error) {
	switch {
	case r.Barding != "" && r.Identity != "":
		return Pounds{}, ErrUnknownWeight
	case r.Barding != "":
		barding, err := BardingFor(r.Barding)
		return barding.Weight, err
	case r.Identity == "":
		return Pounds{}, ErrUnknownWeight
	}
	if row, ok := VesselRowNamed(r.Identity); ok && strings.HasPrefix(r.Identity, "srd-5.2.1:") {
		if row.CarriedPound == 0 {
			return Pounds{}, ErrUnknownWeight
		}
		return WholePounds(row.CarriedPound), nil
	}
	if pounds, ok := tackWeight(r.Identity); ok {
		return WholePounds(pounds), nil
	}
	potion, ok, err := healingPotionVariant(r.Identity)
	if err != nil {
		return Pounds{}, err
	}
	if ok {
		if w := potion.Weight; w != nil && w.Listed && w.PoundsDenominator > 0 {
			return reducePounds(int64(w.PoundsNumerator), int64(w.PoundsDenominator)), nil
		}
		return Pounds{}, ErrUnknownWeight
	}
	listing, err := EquipmentListingFor(r.Identity)
	if errors.Is(err, ErrNoEquipmentListing) {
		return Pounds{}, ErrUnknownWeight
	}
	if err != nil {
		return Pounds{}, err
	}
	if !listing.weight.listed || listing.weight.bundle && !r.ListedUnit {
		return Pounds{}, ErrUnknownWeight
	}
	return listing.weight.pounds, nil
}

// PackLoad is the weight of a pack animal's cargo, refused above the row's
// table carrying capacity.
func PackLoad(animal AnimalRow, cargo []Pounds) (Pounds, error) {
	total := WholePounds(0)
	for _, w := range cargo {
		total = total.Add(w)
	}
	if total.Over(animal.CapacityPound) {
		return total, fmt.Errorf("%s exceeds the %s carrying capacity of %s", total, animal.Name, WholePounds(animal.CapacityPound))
	}
	return total, nil
}

// PullLimit adds the animals' carrying capacities and then multiplies by five.
func PullLimit(animals []AnimalRow) int64 {
	var capacity int64
	for _, a := range animals {
		capacity += a.CapacityPound
	}
	return capacity * pullFactor
}

// HitchLoad is the weight a team pulls: the vehicle's own weight and its cargo.
// It is refused above the team's pull limit.
func HitchLoad(vehicle DrawnVehicleRow, animals []AnimalRow, cargo []Pounds) (Pounds, int64, error) {
	if len(animals) == 0 {
		return Pounds{}, 0, errors.New("a drawn vehicle needs at least one hitched animal")
	}
	total, limit := WholePounds(vehicle.WeightPound), PullLimit(animals)
	for _, w := range cargo {
		total = total.Add(w)
	}
	if total.Over(limit) {
		return total, limit, fmt.Errorf("%s with the %s's own weight exceeds the pull limit of %s", total, vehicle.Name, WholePounds(limit))
	}
	return total, limit, nil
}
