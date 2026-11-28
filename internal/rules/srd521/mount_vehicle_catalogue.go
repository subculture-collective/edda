package srd521

import (
	_ "embed"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// The Mounts and Other Animals and Tack, Harness, and Drawn Vehicles tables
// (SRD 5.2.1 p. 100) and the Airborne and Waterborne Vehicles table (p. 101)
// are the three equipment tables the planning inventory left outside its item
// families. This file catalogues their rows with the item record contract. A
// record is a table row: it is not read by any purchase, inventory, creature,
// travel or combat code, and it makes nothing playable.

//go:embed testdata/mounts-vehicles.json
var mountVehicleJSON []byte

const (
	mountVehicleBatch = "data-mounts-vehicles"
	mountVehicleIssue = 2074

	categoryMount        = "mount"
	categoryDrawnTack    = "tack-harness-drawn-vehicle"
	categoryLargeVehicle = "large-vehicle"
)

// The mechanic keys later tasks own. Every one is unavailable.
const (
	keyTableCarryingCapacity = "animal.table-carrying-capacity"
	keyDrawnVehiclePull      = "vehicle.drawn-pull"
	keyBardingDerivation     = "barding.armor-derivation"
	keySaddleMilitary        = "saddle.military-remain-mounted-benefit"
	keySaddleExotic          = "saddle.exotic-mount-requirement"
	keyVesselSpeed           = "vessel.speed"
	keyVesselCrew            = "vessel.crew"
	keyVesselPassengers      = "vessel.passengers"
	keyVesselCargo           = "vessel.cargo"
	keyVesselDamageThreshold = "vessel.damage-threshold"
	keyVesselShipRepair      = "vessel.ship-repair"
)

// ItemQuantity is one table cell as an exact fraction with its printed unit.
// Listed is false where the table prints a dash, which is not a value of zero.
type ItemQuantity struct {
	Listed      bool   `json:"listed"`
	Numerator   int    `json:"numerator"`
	Denominator int    `json:"denominator"`
	Unit        string `json:"unit"`
}

// ItemMount is one row of the Mounts and Other Animals table. The stat block
// key is an opaque reference: the creature's statistics stay with the monster
// catalogue, and the capacity is never recomputed from them.
type ItemMount struct {
	CarryingCapacity   ItemQuantity `json:"carrying_capacity"`
	StatBlockSourceKey string       `json:"stat_block_source_key"`
	SourcePages        []int        `json:"source_pages"`
}

// ItemTack is one priced row of the Tack, Harness, and Drawn Vehicles table.
// Includes names what the entry says comes with the item; those parts have no
// record of their own.
type ItemTack struct {
	Weight      ItemQuantity `json:"weight"`
	Includes    []string     `json:"includes"`
	SourcePages []int        `json:"source_pages"`
}

// ItemLargeVehicle is one row of the Airborne and Waterborne Vehicles table.
// CarriedWeight is the p. 100 weight of a carried Rowboat; no other row has
// one. Wind, current and cargo conversion are not table values.
type ItemLargeVehicle struct {
	Speed           ItemQuantity `json:"speed"`
	Crew            ItemQuantity `json:"crew"`
	Passengers      ItemQuantity `json:"passengers"`
	Cargo           ItemQuantity `json:"cargo"`
	ArmorClass      int          `json:"armor_class"`
	HitPoints       int          `json:"hit_points"`
	DamageThreshold ItemQuantity `json:"damage_threshold"`
	CarriedWeight   ItemQuantity `json:"carried_weight"`
	SourcePages     []int        `json:"source_pages"`
}

// MountVehicleDetails holds exactly one table row payload.
type MountVehicleDetails struct {
	Mount        *ItemMount        `json:"mount,omitempty"`
	Tack         *ItemTack         `json:"tack,omitempty"`
	LargeVehicle *ItemLargeVehicle `json:"large_vehicle,omitempty"`
}

// VehicleFareNote is a p. 101 passenger price. The source calls it usual and
// says prices vary, so it is a note and never a listed cost or a fixed fare.
type VehicleFareNote struct {
	ID            string `json:"id"`
	Accommodation string `json:"accommodation"`
	UsualAmount   int    `json:"usual_amount"`
	Currency      string `json:"currency"`
	Per           string `json:"per"`
	Qualifier     string `json:"qualifier"`
	SourcePages   []int  `json:"source_pages"`
}

// MountVehicleCatalogue is the item record contract for the three tables, with
// the two passenger price notes beside them.
type MountVehicleCatalogue struct {
	SchemaVersion  int                                     `json:"schema_version"`
	RulesVersion   string                                  `json:"rules_version"`
	Batch          string                                  `json:"batch"`
	CatalogueIssue int                                     `json:"catalogue_issue"`
	Source         Source                                  `json:"source"`
	Families       []ItemSourceFamily[MountVehicleDetails] `json:"families"`
	FareNotes      []VehicleFareNote                       `json:"passenger_fare_notes"`
}

// SourceIdentities lists the catalogue's identities for composition with the
// other item catalogues.
func (c MountVehicleCatalogue) SourceIdentities() []ItemSourceIdentity {
	return ItemSourceBatch[MountVehicleDetails]{Families: c.Families}.SourceIdentities()
}

// LoadMountVehicleCatalogue returns a fresh validated copy of the committed
// records. It has no state, inventory, action registry or resolver side effects.
func LoadMountVehicleCatalogue() (MountVehicleCatalogue, error) {
	return DecodeMountVehicleCatalogue(mountVehicleJSON)
}

// DecodeMountVehicleCatalogue validates supplied JSON without network or
// database access. Unknown fields, units and mechanic keys fail closed.
// Validation is source validation, never gameplay support.
func DecodeMountVehicleCatalogue(data []byte) (MountVehicleCatalogue, error) {
	c, err := strictItemDocument[MountVehicleCatalogue](data)
	if err != nil {
		return MountVehicleCatalogue{}, err
	}
	if err := c.validate(); err != nil {
		return MountVehicleCatalogue{}, err
	}
	return c, nil
}

// validate compares every record with the reviewed rows below, which live in
// code independently of the JSON.
func (c MountVehicleCatalogue) validate() error {
	if c.SchemaVersion != 1 || c.RulesVersion != "srd-5.2.1" || c.Batch != mountVehicleBatch || c.CatalogueIssue != mountVehicleIssue {
		return fmt.Errorf("unsupported mount and vehicle catalogue version or batch")
	}
	if err := validateSource(c.Source); err != nil {
		return err
	}
	want := reviewedMountVehicleFamilies()
	if len(c.Families) != len(want) {
		return fmt.Errorf("the three tables hold %d families, not %d", len(want), len(c.Families))
	}
	for i, family := range c.Families {
		expected := want[i]
		if family.ID != expected.ID || family.Name != expected.Name {
			return fmt.Errorf("unreviewed, missing or reordered family %q", family.ID)
		}
		if len(family.Variants) != len(expected.Variants) {
			return fmt.Errorf("%s: missing or unreviewed variant", expected.Name)
		}
		for j, variant := range family.Variants {
			reviewed := expected.Variants[j]
			if !slices.Equal(variant.RequiredMechanicKeys, reviewed.RequiredMechanicKeys) {
				return fmt.Errorf("%s: missing, unknown or reordered mechanic key", reviewed.Name)
			}
			if !reflect.DeepEqual(variant.Cost, reviewed.Cost) {
				return fmt.Errorf("%s: listed price disagrees with source", reviewed.Name)
			}
			if !reflect.DeepEqual(variant.Details, reviewed.Details) {
				return fmt.Errorf("%s: table values disagree with source", reviewed.Name)
			}
		}
		if !reflect.DeepEqual(family, expected) {
			return fmt.Errorf("%s: identity, page or requirement disagrees with source", expected.Name)
		}
	}
	if !reflect.DeepEqual(c.FareNotes, reviewedVehicleFareNotes()) {
		return fmt.Errorf("passenger price notes disagree with source: both are usual and variable")
	}
	return nil
}

func reviewedVehicleFareNotes() []VehicleFareNote {
	note := func(accommodation string, amount int, currency string) VehicleFareNote {
		return VehicleFareNote{ID: "srd-5.2.1:content/large-vehicle-notes/passenger-" + accommodation, Accommodation: accommodation, UsualAmount: amount, Currency: currency, Per: "day", Qualifier: "usual-and-variable", SourcePages: []int{101, 101}}
	}
	return []VehicleFareNote{note("hammock", 5, "sp"), note("small-private-cabin", 2, "gp")}
}

// mountVehicleRow is one reviewed variant of a table family.
type mountVehicleRow struct {
	slug, name string
	cost       int
	currency   string
	keys       string
	details    MountVehicleDetails
}

func mountVehicleFamily(category, section, slug, name string, page int, rows ...mountVehicleRow) ItemSourceFamily[MountVehicleDetails] {
	id := "srd-5.2.1:content/items/" + slug
	family := ItemSourceFamily[MountVehicleDetails]{ID: id, Name: name, Kind: "mundane", Category: category,
		Base:          &ItemBase{Options: []string{}, Excluded: []string{}},
		Presentations: []ItemReference{{ID: "srd-5.2.1:content/" + section + "/" + slug, Pages: []int{page, page}}}}
	for _, row := range rows {
		details := row.details
		family.Variants = append(family.Variants, ItemSourceVariant[MountVehicleDetails]{
			ID: id + "/variant/" + row.slug, Name: row.name, Rarity: "none",
			Attunement:           &ItemAttunement{Mode: "none", Restrictions: []string{}},
			Charges:              &ItemCharges{Mode: "none", Recharge: "none"},
			Equip:                &ItemRestriction{Mode: "none", Restrictions: []string{}},
			Use:                  &ItemRestriction{Mode: "none", Restrictions: []string{}},
			Cost:                 &ItemCost{Kind: "listed", Amount: row.cost, Currency: row.currency, SourcePages: []int{page, page}},
			RequiredMechanicKeys: append([]string{}, strings.Fields(row.keys)...),
			Details:              &details,
		})
	}
	return family
}

// tableQuantity is a printed value; a zero numerator stands for the dash.
func tableQuantity(numerator, denominator int, unit string) ItemQuantity {
	return ItemQuantity{Listed: numerator > 0, Numerator: numerator, Denominator: denominator, Unit: unit}
}

func reviewedMountVehicleFamilies() []ItemSourceFamily[MountVehicleDetails] {
	families := []ItemSourceFamily[MountVehicleDetails]{}

	// Mounts and Other Animals, p. 100: carrying capacity in pounds and cost.
	for _, m := range []struct {
		slug, name   string
		capacity, gp int
		animal       string
	}{
		{"camel", "Camel", 450, 50, "camel"},
		{"elephant", "Elephant", 1320, 200, "elephant"},
		{"horse-draft", "Horse, Draft", 540, 50, "draft-horse"},
		{"horse-riding", "Horse, Riding", 480, 75, "riding-horse"},
		{"mastiff", "Mastiff", 195, 25, "mastiff"},
		{"mule", "Mule", 420, 8, "mule"},
		{"pony", "Pony", 225, 30, "pony"},
		{"warhorse", "Warhorse", 540, 400, "warhorse"},
	} {
		families = append(families, mountVehicleFamily(categoryMount, "mounts-and-other-animals", m.slug, m.name, 100, mountVehicleRow{
			slug: "standard", name: m.name, cost: m.gp, currency: "gp",
			keys: strings.Join([]string{keyTableCarryingCapacity, keyDrawnVehiclePull, keyBardingDerivation}, " "),
			details: MountVehicleDetails{Mount: &ItemMount{CarryingCapacity: tableQuantity(m.capacity, 1, "pound"),
				StatBlockSourceKey: "srd-5.2.1:content/animals/" + m.animal, SourcePages: []int{100, 100}}},
		}))
	}

	// Tack, Harness, and Drawn Vehicles, p. 100: weight and cost.
	tack := func(slug, name string, pounds, cost int, currency, keys string, includes ...string) mountVehicleRow {
		return mountVehicleRow{slug: slug, name: name, cost: cost, currency: currency, keys: keys,
			details: MountVehicleDetails{Tack: &ItemTack{Weight: tableQuantity(pounds, 1, "pound"), Includes: append([]string{}, includes...), SourcePages: []int{100, 100}}}}
	}
	drawn := func(slug, name string, rows ...mountVehicleRow) {
		families = append(families, mountVehicleFamily(categoryDrawnTack, "tack-harness-and-drawn-vehicles", slug, name, 100, rows...))
	}
	saddle := []string{"bit", "bridle", "reins", "other-equipment-needed-to-use-the-saddle"}
	drawn("carriage", "Carriage", tack("standard", "Carriage", 600, 100, "gp", keyDrawnVehiclePull))
	drawn("cart", "Cart", tack("standard", "Cart", 200, 15, "gp", keyDrawnVehiclePull))
	drawn("chariot", "Chariot", tack("standard", "Chariot", 100, 250, "gp", keyDrawnVehiclePull))
	drawn("feed-per-day", "Feed per day", tack("standard", "Feed per day", 10, 5, "cp", ""))
	drawn("saddle", "Saddle",
		tack("exotic", "Saddle, Exotic", 40, 60, "gp", keySaddleExotic, saddle...),
		tack("military", "Saddle, Military", 30, 20, "gp", keySaddleMilitary, saddle...),
		tack("riding", "Saddle, Riding", 25, 10, "gp", "", saddle...))
	drawn("sled", "Sled", tack("standard", "Sled", 300, 20, "gp", keyDrawnVehiclePull))
	drawn("stabling-per-day", "Stabling per day", tack("standard", "Stabling per day", 0, 5, "sp", ""))
	drawn("wagon", "Wagon", tack("standard", "Wagon", 400, 35, "gp", keyDrawnVehiclePull))

	// Airborne and Waterborne Vehicles, p. 101. Zero stands for a dash. Speed
	// and cargo are fractions of miles per hour and tons.
	for _, s := range []struct {
		slug, name                   string
		speed, speedDen              int
		crew, passengers             int
		cargo, cargoDen              int
		ac, hp, threshold, gp, carry int
	}{
		{"airship", "Airship", 8, 1, 10, 20, 1, 1, 13, 300, 0, 40000, 0},
		{"galley", "Galley", 4, 1, 80, 0, 150, 1, 15, 500, 20, 30000, 0},
		{"keelboat", "Keelboat", 1, 1, 1, 6, 1, 2, 15, 100, 10, 3000, 0},
		{"longship", "Longship", 3, 1, 40, 150, 10, 1, 15, 300, 15, 10000, 0},
		{"rowboat", "Rowboat", 3, 2, 1, 3, 0, 1, 11, 50, 0, 50, 100},
		{"sailing-ship", "Sailing Ship", 2, 1, 20, 20, 100, 1, 15, 300, 15, 10000, 0},
		{"warship", "Warship", 5, 2, 60, 60, 200, 1, 15, 500, 20, 25000, 0},
	} {
		vehicle := &ItemLargeVehicle{
			Speed: tableQuantity(s.speed, s.speedDen, "mile-per-hour"), Crew: tableQuantity(s.crew, 1, "crew-member"),
			Passengers: tableQuantity(s.passengers, 1, "passenger"), Cargo: tableQuantity(s.cargo, s.cargoDen, "ton"),
			ArmorClass: s.ac, HitPoints: s.hp, DamageThreshold: tableQuantity(s.threshold, 1, "damage"),
			CarriedWeight: tableQuantity(s.carry, 1, "pound"), SourcePages: []int{101, 101},
		}
		if s.carry > 0 {
			vehicle.SourcePages = []int{100, 101}
		}
		keys := []string{keyVesselSpeed, keyVesselCrew}
		for _, cell := range []struct {
			quantity ItemQuantity
			key      string
		}{{vehicle.Passengers, keyVesselPassengers}, {vehicle.Cargo, keyVesselCargo}, {vehicle.DamageThreshold, keyVesselDamageThreshold}} {
			if cell.quantity.Listed {
				keys = append(keys, cell.key)
			}
		}
		keys = append(keys, keyVesselShipRepair)
		families = append(families, mountVehicleFamily(categoryLargeVehicle, "airborne-and-waterborne-vehicles", s.slug, s.name, 101, mountVehicleRow{
			slug: "standard", name: s.name, cost: s.gp, currency: "gp", keys: strings.Join(keys, " "),
			details: MountVehicleDetails{LargeVehicle: vehicle},
		}))
	}
	return families
}
