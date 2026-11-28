package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func loadMountVehicles(t *testing.T) MountVehicleCatalogue {
	t.Helper()
	c, err := LoadMountVehicleCatalogue()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func quantityText(q ItemQuantity) string {
	if !q.Listed {
		return "-"
	}
	if q.Denominator != 1 {
		return fmt.Sprintf("%d/%d %s", q.Numerator, q.Denominator, q.Unit)
	}
	return fmt.Sprintf("%d %s", q.Numerator, q.Unit)
}

// Every value of the three tables, transcribed from pinned PDF pp. 100-101.
func TestMountVehicleCatalogueSourceValues(t *testing.T) {
	c := loadMountVehicles(t)
	if c.Batch != "data-mounts-vehicles" || c.CatalogueIssue != 2074 || c.Source.SHA256 != artifactSHA256 || c.Source.Attribution != Attribution || c.Source.License != "CC-BY-4.0" || !strings.Contains(c.Source.Changes, "pp. 100-101") {
		t.Fatal("batch, pin, license, attribution or adaptation notice changed")
	}
	got, rows, families := []string{}, map[string]int{}, map[string]int{}
	for _, f := range c.Families {
		families[f.Category]++
		for _, v := range f.Variants {
			rows[f.Category]++
			if v.MechanicsAvailable() {
				t.Fatalf("%s: a catalogue record makes nothing playable", v.Name)
			}
			if len(f.Presentations) != 1 || !slices.Equal(f.Presentations[0].Pages, v.Cost.SourcePages) || v.Cost.Kind != "listed" {
				t.Fatalf("%s: every record needs its table page and a listed price", v.Name)
			}
			line := fmt.Sprintf("%s|p%d|%d %s", v.Name, v.Cost.SourcePages[0], v.Cost.Amount, v.Cost.Currency)
			switch d := v.Details; {
			case d.Mount != nil && d.Tack == nil && d.LargeVehicle == nil:
				line += "|" + quantityText(d.Mount.CarryingCapacity) + "|" + strings.TrimPrefix(d.Mount.StatBlockSourceKey, "srd-5.2.1:content/animals/")
			case d.Tack != nil && d.Mount == nil && d.LargeVehicle == nil:
				line += "|" + quantityText(d.Tack.Weight) + "|" + strings.Join(d.Tack.Includes, " ")
			case d.LargeVehicle != nil && d.Mount == nil && d.Tack == nil:
				s := d.LargeVehicle
				line += fmt.Sprintf("|%s|%s|%s|%s|%d|%d|%s|%s", quantityText(s.Speed), quantityText(s.Crew), quantityText(s.Passengers), quantityText(s.Cargo), s.ArmorClass, s.HitPoints, quantityText(s.DamageThreshold), quantityText(s.CarriedWeight))
			default:
				t.Fatalf("%s: exactly one table payload", v.Name)
			}
			got = append(got, line+"|"+strings.Join(v.RequiredMechanicKeys, " "))
		}
	}
	const mountKeys = "animal.table-carrying-capacity vehicle.drawn-pull barding.armor-derivation"
	const parts = "bit bridle reins other-equipment-needed-to-use-the-saddle"
	const allKeys = "vessel.speed vessel.crew vessel.passengers vessel.cargo vessel.damage-threshold vessel.ship-repair"
	want := []string{
		"Camel|p100|50 gp|450 pound|camel|" + mountKeys,
		"Elephant|p100|200 gp|1320 pound|elephant|" + mountKeys,
		"Horse, Draft|p100|50 gp|540 pound|draft-horse|" + mountKeys,
		"Horse, Riding|p100|75 gp|480 pound|riding-horse|" + mountKeys,
		"Mastiff|p100|25 gp|195 pound|mastiff|" + mountKeys,
		"Mule|p100|8 gp|420 pound|mule|" + mountKeys,
		"Pony|p100|30 gp|225 pound|pony|" + mountKeys,
		"Warhorse|p100|400 gp|540 pound|warhorse|" + mountKeys,
		"Carriage|p100|100 gp|600 pound||vehicle.drawn-pull",
		"Cart|p100|15 gp|200 pound||vehicle.drawn-pull",
		"Chariot|p100|250 gp|100 pound||vehicle.drawn-pull",
		"Feed per day|p100|5 cp|10 pound||",
		"Saddle, Exotic|p100|60 gp|40 pound|" + parts + "|saddle.exotic-mount-requirement",
		"Saddle, Military|p100|20 gp|30 pound|" + parts + "|saddle.military-remain-mounted-benefit",
		"Saddle, Riding|p100|10 gp|25 pound|" + parts + "|",
		"Sled|p100|20 gp|300 pound||vehicle.drawn-pull",
		"Stabling per day|p100|5 sp|-||",
		"Wagon|p100|35 gp|400 pound||vehicle.drawn-pull",
		"Airship|p101|40000 gp|8 mile-per-hour|10 crew-member|20 passenger|1 ton|13|300|-|-|vessel.speed vessel.crew vessel.passengers vessel.cargo vessel.ship-repair",
		"Galley|p101|30000 gp|4 mile-per-hour|80 crew-member|-|150 ton|15|500|20 damage|-|vessel.speed vessel.crew vessel.cargo vessel.damage-threshold vessel.ship-repair",
		"Keelboat|p101|3000 gp|1 mile-per-hour|1 crew-member|6 passenger|1/2 ton|15|100|10 damage|-|" + allKeys,
		"Longship|p101|10000 gp|3 mile-per-hour|40 crew-member|150 passenger|10 ton|15|300|15 damage|-|" + allKeys,
		"Rowboat|p101|50 gp|3/2 mile-per-hour|1 crew-member|3 passenger|-|11|50|-|100 pound|vessel.speed vessel.crew vessel.passengers vessel.ship-repair",
		"Sailing Ship|p101|10000 gp|2 mile-per-hour|20 crew-member|20 passenger|100 ton|15|300|15 damage|-|" + allKeys,
		"Warship|p101|25000 gp|5/2 mile-per-hour|60 crew-member|60 passenger|200 ton|15|500|20 damage|-|" + allKeys,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("table rows differ:\n%s", strings.Join(got, "\n"))
	}
	if rows[categoryMount] != 8 || rows[categoryDrawnTack] != 10 || families[categoryDrawnTack] != 8 || rows[categoryLargeVehicle] != 7 {
		t.Fatalf("row counts: %v families %v", rows, families)
	}
	if rowboat := c.Families[len(c.Families)-3].Variants[0].Details.LargeVehicle; !slices.Equal(rowboat.SourcePages, []int{100, 101}) {
		t.Fatal("the Rowboat row cites both of its pages")
	}
	notes := []string{}
	for _, n := range c.FareNotes {
		notes = append(notes, fmt.Sprintf("%s %d %s per %s %s p%d", n.Accommodation, n.UsualAmount, n.Currency, n.Per, n.Qualifier, n.SourcePages[0]))
	}
	if !slices.Equal(notes, []string{"hammock 5 sp per day usual-and-variable p101", "small-private-cabin 2 gp per day usual-and-variable p101"}) {
		t.Fatalf("passenger notes: %v", notes)
	}
	c.Families[0].Variants[0].Details.Mount.CarryingCapacity.Numerator = 1
	if fresh := loadMountVehicles(t); fresh.Families[0].Variants[0].Details.Mount.CarryingCapacity.Numerator != 450 {
		t.Fatal("load must return independent data")
	}
}

// IDs are unique against the whole item catalogue, so a later consumer can name
// any record. The planning inventory composition itself is unchanged.
func TestMountVehicleCatalogueComposesWithTheItemCatalogue(t *testing.T) {
	c := loadMountVehicles(t)
	composed, err := ComposeItemSourceIdentities(append(itemIdentitiesThrough(t, 262), c.SourceIdentities())...)
	if err != nil {
		t.Fatal(err)
	}
	if len(composed) != 413+23 {
		t.Fatalf("composed families: %d", len(composed))
	}
	for _, f := range c.SourceIdentities() {
		for _, r := range itemInventory(t) {
			if slices.Contains(f.PresentationIDs, r.ID) {
				t.Fatalf("%s is already an inventory record", r.ID)
			}
		}
	}
}

// Each rejected change is made on its own to the committed JSON tree.
func TestMountVehicleCatalogueRejectsChangedData(t *testing.T) {
	type tree = map[string]any
	families := func(d tree) []any { return d["families"].([]any) }
	family := func(d tree, name string) tree {
		for _, f := range families(d) {
			if f.(tree)["name"] == name {
				return f.(tree)
			}
		}
		t.Fatalf("no family %s", name)
		return nil
	}
	variant := func(d tree, name string) tree { return family(d, name)["variants"].([]any)[0].(tree) }
	payload := func(d tree, name, kind string) tree { return variant(d, name)["details"].(tree)[kind].(tree) }
	set := func(name, kind, cell string, numerator, denominator int, unit string) func(tree) {
		return func(d tree) {
			payload(d, name, kind)[cell] = tree{"listed": true, "numerator": numerator, "denominator": denominator, "unit": unit}
		}
	}
	zero := func(name, kind, cell, unit string) func(tree) {
		return func(d tree) {
			payload(d, name, kind)[cell] = tree{"listed": true, "numerator": 0, "denominator": 1, "unit": unit}
		}
	}
	cost := func(name string, amount int, coin string) func(tree) {
		return func(d tree) {
			c := variant(d, name)["cost"].(tree)
			c["amount"], c["currency"] = amount, coin
		}
	}
	cases := map[string]func(tree){
		"missing row": func(d tree) { d["families"] = families(d)[1:] },
		"extra row":   func(d tree) { d["families"] = append(families(d), families(d)[0]) },
		"fourth saddle variant": func(d tree) {
			s := family(d, "Saddle")
			s["variants"] = append(s["variants"].([]any), s["variants"].([]any)[2])
		},
		"transposed Draft Horse capacity":  set("Horse, Draft", "mount", "carrying_capacity", 480, 1, "pound"),
		"transposed Riding Horse capacity": set("Horse, Riding", "mount", "carrying_capacity", 540, 1, "pound"),
		"capacity derived from Strength":   set("Mule", "mount", "carrying_capacity", 420, 1, "strength"),
		"Feed priced as Stabling":          cost("Feed per day", 5, "sp"),
		"Stabling priced as Feed":          cost("Stabling per day", 5, "cp"),
		"price converted between coins":    cost("Cart", 1500, "cp"),
		"Stabling dash as zero":            zero("Stabling per day", "tack", "weight", "pound"),
		"Stabling weight":                  set("Stabling per day", "tack", "weight", 1, 1, "pound"),
		"damage threshold dash as zero":    zero("Airship", "large_vehicle", "damage_threshold", "damage"),
		"Airship damage threshold":         set("Airship", "large_vehicle", "damage_threshold", 10, 1, "damage"),
		"Rowboat damage threshold":         set("Rowboat", "large_vehicle", "damage_threshold", 10, 1, "damage"),
		"Rowboat speed 1":                  set("Rowboat", "large_vehicle", "speed", 1, 1, "mile-per-hour"),
		"Rowboat speed 2":                  set("Rowboat", "large_vehicle", "speed", 2, 1, "mile-per-hour"),
		"Keelboat cargo 0":                 zero("Keelboat", "large_vehicle", "cargo", "ton"),
		"Keelboat cargo 1":                 set("Keelboat", "large_vehicle", "cargo", 1, 1, "ton"),
		"Galley passengers 0":              zero("Galley", "large_vehicle", "passengers", "passenger"),
		"ton converted to pounds":          set("Longship", "large_vehicle", "cargo", 20000, 1, "pound"),
		"carried weight on another ship":   set("Keelboat", "large_vehicle", "carried_weight", 100, 1, "pound"),
		"default wind":                     func(d tree) { payload(d, "Sailing Ship", "large_vehicle")["wind"] = "calm" },
		"default current":                  func(d tree) { payload(d, "Keelboat", "large_vehicle")["current_miles_per_hour"] = 3 },
		"fixed passenger fare":             func(d tree) { d["passenger_fare_notes"].([]any)[0].(tree)["qualifier"] = "fixed" },
		"passenger fare as a listed cost":  func(d tree) { d["passenger_fare_notes"].([]any)[0].(tree)["kind"] = "listed" },
		"passenger note missing":           func(d tree) { d["passenger_fare_notes"] = d["passenger_fare_notes"].([]any)[1:] },
		"stat block copied":                func(d tree) { payload(d, "Camel", "mount")["speed_feet"] = 50 },
		"wrong stat block key":             func(d tree) { payload(d, "Camel", "mount")["stat_block_source_key"] = "srd-5.2.1:content/animals/mule" },
		"separate bridle part removed":     func(d tree) { payload(d, "Saddle", "tack")["includes"] = []any{"bit"} },
		"unknown mechanic key":             func(d tree) { variant(d, "Cart")["required_mechanic_keys"] = []any{"vehicle.teleport"} },
		"missing mechanic keys":            func(d tree) { delete(variant(d, "Cart"), "required_mechanic_keys") },
		"record without a page":            func(d tree) { family(d, "Cart")["presentations"].([]any)[0].(tree)["pages"] = []any{} },
		"record without a price page":      func(d tree) { delete(variant(d, "Cart")["cost"].(tree), "source_pages") },
		"missing pin":                      func(d tree) { delete(d["source"].(tree), "sha256") },
		"missing attribution":              func(d tree) { d["source"].(tree)["attribution"] = "" },
		"duplicate family ID":              func(d tree) { family(d, "Cart")["id"] = family(d, "Carriage")["id"] },
		"duplicate variant ID": func(d tree) {
			s := family(d, "Saddle")["variants"].([]any)
			s[1].(tree)["id"] = s[0].(tree)["id"]
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			var d tree
			if err := json.Unmarshal(mountVehicleJSON, &d); err != nil {
				t.Fatal(err)
			}
			change(d)
			data, err := json.Marshal(d)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := DecodeMountVehicleCatalogue(data); err == nil {
				t.Fatal("changed data accepted")
			}
		})
	}
	// The unchanged tree round-trips, so each rejection above is its change's.
	var d tree
	if err := json.Unmarshal(mountVehicleJSON, &d); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeMountVehicleCatalogue(data); err != nil {
		t.Fatal(err)
	}
}
