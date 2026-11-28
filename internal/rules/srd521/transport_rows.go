package srd521

import (
	"fmt"
	"slices"
	"strings"
	"sync"
)

// The rows of the three #2074 tables that one campaign instance can name. A row
// grants nothing: an owned animal, drawn vehicle or vessel exists only as a GM
// declaration, and none of them is an encounter participant.

// The kinds of an owned transport instance.
const (
	TransportAnimal       = "animal"
	TransportDrawnVehicle = "drawn-vehicle"
	TransportVessel       = "vessel"
)

// AnimalRow is one Mounts and Other Animals row and its table capacity.
type AnimalRow struct {
	Identity      string
	Name          string
	CapacityPound int64
}

// DrawnVehicleRow is one of the carriage, cart, chariot, sled and wagon rows.
type DrawnVehicleRow struct {
	Identity    string
	Name        string
	WeightPound int64
}

// VesselRow is one Airborne and Waterborne Vehicles row. A zero
// DamageThreshold stands for the table's dash: the row has none.
type VesselRow struct {
	Identity        string
	Name            string
	HitPoints       int
	DamageThreshold int
	// CarriedPound is the weight of a carried Rowboat; no other row has one.
	CarriedPound int64
}

type transportRows struct {
	animals []AnimalRow
	drawn   []DrawnVehicleRow
	vessels []VesselRow
	// tack holds the table weight of the other tack rows, which can be carried.
	tack map[string]int64
}

var loadTransportRows = sync.OnceValues(func() (transportRows, error) {
	out := transportRows{tack: map[string]int64{}}
	catalogue, err := LoadMountVehicleCatalogue()
	if err != nil {
		return out, err
	}
	for _, family := range catalogue.Families {
		for _, v := range family.Variants {
			switch d := v.Details; {
			case d.Mount != nil:
				out.animals = append(out.animals, AnimalRow{Identity: v.ID, Name: v.Name, CapacityPound: int64(d.Mount.CarryingCapacity.Numerator)})
			case d.Tack != nil && slices.Contains(v.RequiredMechanicKeys, keyDrawnVehiclePull):
				out.drawn = append(out.drawn, DrawnVehicleRow{Identity: v.ID, Name: v.Name, WeightPound: int64(d.Tack.Weight.Numerator)})
			case d.Tack != nil && d.Tack.Weight.Listed:
				out.tack[v.ID] = int64(d.Tack.Weight.Numerator)
			case d.LargeVehicle != nil:
				row := VesselRow{Identity: v.ID, Name: v.Name, HitPoints: d.LargeVehicle.HitPoints}
				if d.LargeVehicle.DamageThreshold.Listed {
					row.DamageThreshold = d.LargeVehicle.DamageThreshold.Numerator
				}
				if d.LargeVehicle.CarriedWeight.Listed {
					row.CarriedPound = int64(d.LargeVehicle.CarriedWeight.Numerator)
				}
				out.vessels = append(out.vessels, row)
			}
		}
	}
	return out, nil
})

// rowSlug is the family slug of a variant ID: "mule" for the Mule row.
func rowSlug(identity string) string {
	slug, _, _ := strings.Cut(strings.TrimPrefix(identity, "srd-5.2.1:content/items/"), "/")
	return slug
}

// findRow matches a row by its variant ID or its family slug.
func findRow[R any](rows []R, identity func(R) string, name string) (R, bool) {
	for _, row := range rows {
		if id := identity(row); name != "" && (name == id || name == rowSlug(id)) {
			return row, true
		}
	}
	var none R
	return none, false
}

// AnimalRowNamed returns one of the eight table animals.
func AnimalRowNamed(name string) (AnimalRow, bool) {
	rows, err := loadTransportRows()
	if err != nil {
		return AnimalRow{}, false
	}
	return findRow(rows.animals, func(r AnimalRow) string { return r.Identity }, name)
}

// DrawnVehicleRowNamed returns one of the five drawn vehicles.
func DrawnVehicleRowNamed(name string) (DrawnVehicleRow, bool) {
	rows, err := loadTransportRows()
	if err != nil {
		return DrawnVehicleRow{}, false
	}
	return findRow(rows.drawn, func(r DrawnVehicleRow) string { return r.Identity }, name)
}

// VesselRowNamed returns one of the seven large vehicles.
func VesselRowNamed(name string) (VesselRow, bool) {
	rows, err := loadTransportRows()
	if err != nil {
		return VesselRow{}, false
	}
	return findRow(rows.vessels, func(r VesselRow) string { return r.Identity }, name)
}

// tackWeight returns the table weight of a saddle or feed row.
func tackWeight(identity string) (int64, bool) {
	rows, err := loadTransportRows()
	if err != nil {
		return 0, false
	}
	pounds, ok := rows.tack[identity]
	return pounds, ok
}

// TransportRow names an instance's row for its kind: the canonical variant ID
// and the table name.
func TransportRow(kind, name string) (identity, label string, err error) {
	if _, err := loadTransportRows(); err != nil {
		return "", "", err
	}
	switch kind {
	case TransportAnimal:
		if r, ok := AnimalRowNamed(name); ok {
			return r.Identity, r.Name, nil
		}
		return "", "", fmt.Errorf("row must be one of the eight Mounts and Other Animals rows")
	case TransportDrawnVehicle:
		if r, ok := DrawnVehicleRowNamed(name); ok {
			return r.Identity, r.Name, nil
		}
		return "", "", fmt.Errorf("row must be a carriage, cart, chariot, sled or wagon")
	case TransportVessel:
		if r, ok := VesselRowNamed(name); ok {
			return r.Identity, r.Name, nil
		}
		return "", "", fmt.Errorf("row must be one of the seven large vehicles")
	}
	return "", "", fmt.Errorf("unknown transport kind")
}
