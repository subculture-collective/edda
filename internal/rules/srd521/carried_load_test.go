package srd521

import (
	"errors"
	"testing"
)

func variantID(slug, variant string) string {
	return "srd-5.2.1:content/items/" + slug + "/variant/" + variant
}

func TestTransportRows(t *testing.T) {
	rows, err := loadTransportRows()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows.animals) != 8 || len(rows.drawn) != 5 || len(rows.vessels) != 7 {
		t.Fatalf("rows: %d animals, %d drawn vehicles, %d vessels", len(rows.animals), len(rows.drawn), len(rows.vessels))
	}
	for _, c := range []struct {
		kind, name string
		ok         bool
	}{
		{TransportAnimal, "mule", true}, {TransportAnimal, variantID("mule", "standard"), true}, {TransportAnimal, "ox", false}, {TransportAnimal, "", false},
		{TransportDrawnVehicle, "sled", true}, {TransportDrawnVehicle, "rowboat", false}, {TransportDrawnVehicle, "saddle", false}, {TransportDrawnVehicle, "stabling-per-day", false},
		{TransportVessel, "airship", true}, {TransportVessel, "wagon", false}, {"mount", "mule", false},
	} {
		if _, _, err := TransportRow(c.kind, c.name); (err == nil) != c.ok {
			t.Errorf("TransportRow(%q,%q): %v", c.kind, c.name, err)
		}
	}
}

func TestPackAndPullLimits(t *testing.T) {
	row := func(slug string) AnimalRow {
		r, ok := AnimalRowNamed(slug)
		if !ok {
			t.Fatal(slug)
		}
		return r
	}
	mule, draft, pony := row("mule"), row("horse-draft"), row("pony")
	// The Mule's 420 lb. is the table value, not a Strength calculation.
	if total, err := PackLoad(mule, []Pounds{WholePounds(400), WholePounds(20)}); err != nil || total != WholePounds(420) {
		t.Fatalf("420 lb.: %v %v", total, err)
	}
	if _, err := PackLoad(mule, []Pounds{WholePounds(420), {1, 4}}); err == nil {
		t.Fatal("a quarter pound over capacity was accepted")
	}
	wagon, _ := DrawnVehicleRowNamed("wagon")
	cart, _ := DrawnVehicleRowNamed("cart")
	for _, c := range []struct {
		vehicle      DrawnVehicleRow
		team         []AnimalRow
		limit, cargo int64
	}{
		{wagon, []AnimalRow{draft}, 2700, 2300},
		{wagon, []AnimalRow{draft, draft}, 5400, 5000},
		{cart, []AnimalRow{mule, pony}, 3225, 3025},
	} {
		total, limit, err := HitchLoad(c.vehicle, c.team, []Pounds{WholePounds(c.cargo)})
		if err != nil || limit != c.limit || total != WholePounds(c.limit) {
			t.Fatalf("%s with %d lb.: total %v limit %d %v", c.vehicle.Name, c.cargo, total, limit, err)
		}
		if _, _, err := HitchLoad(c.vehicle, c.team, []Pounds{WholePounds(c.cargo + 1)}); err == nil {
			t.Fatalf("%s accepted %d lb. of cargo", c.vehicle.Name, c.cargo+1)
		}
	}
	if _, _, err := HitchLoad(wagon, nil, nil); err == nil {
		t.Fatal("a vehicle with no team was accepted")
	}
}

func TestBardingDerivation(t *testing.T) {
	for _, c := range []struct {
		slug   string
		price  int64
		pounds int64
	}{{"chain-mail", 30000, 110}, {"leather-armor", 4000, 20}, {"studded-leather-armor", 18000, 26}, {"plate-armor", 600000, 130}} {
		got, err := BardingFor(variantID(c.slug, "standard"))
		if err != nil || got.PriceCP != c.price || got.Weight != WholePounds(c.pounds) {
			t.Errorf("%s barding: %+v %v", c.slug, got, err)
		}
	}
	for _, identity := range []string{variantID("shield", "standard"), variantID("longsword", "standard"), variantID("backpack", "standard"), variantID("adamantine-armor", "standard"), "chain-mail", ""} {
		if _, err := BardingFor(identity); !errors.Is(err, ErrNoBarding) {
			t.Errorf("barding of %q: %v", identity, err)
		}
	}
}

func TestPoundsLess(t *testing.T) {
	half := Pounds{1, 2}
	for _, c := range []struct{ all, part, want Pounds }{
		{WholePounds(10), WholePounds(4), WholePounds(6)},
		{WholePounds(3), half, Pounds{5, 2}},
		{half, half, WholePounds(0)},
		{WholePounds(1), WholePounds(2), WholePounds(0)},
		{WholePounds(2), Pounds{}, WholePounds(2)},
	} {
		if got := c.all.Less(c.part); got != c.want {
			t.Errorf("%v less %v: %v", c.all, c.part, got)
		}
	}
}

func TestCargoWeight(t *testing.T) {
	known := []struct {
		record CargoRecord
		want   Pounds
	}{
		{CargoRecord{Identity: variantID("chain-mail", "standard"), Quantity: 1}, WholePounds(55)},
		{CargoRecord{Identity: variantID("dart", "standard"), Quantity: 3}, Pounds{3, 4}},
		{CargoRecord{Identity: variantID("ammunition", "arrows"), ListedUnit: true, Quantity: 2}, WholePounds(2)},
		{CargoRecord{Identity: variantID("rowboat", "standard"), ListedUnit: true, Quantity: 1}, WholePounds(100)},
		{CargoRecord{Identity: variantID("saddle", "riding"), Quantity: 1}, WholePounds(25)},
		{CargoRecord{Identity: variantID("potion-of-healing", "basic"), Quantity: 3}, Pounds{3, 2}},
		{CargoRecord{Barding: variantID("chain-mail", "standard"), Quantity: 1}, WholePounds(110)},
	}
	for _, c := range known {
		if got, err := CargoWeight(c.record); err != nil || got != c.want {
			t.Errorf("%+v: %v %v, want %v", c.record, got, err, c.want)
		}
	}
	for _, record := range []CargoRecord{
		{Quantity: 1},
		{Identity: variantID("sling", "standard"), Quantity: 1},
		{Identity: variantID("waterskin", "standard"), Quantity: 1},
		// A bundle row weighs its bundle, so loose pieces have no weight.
		{Identity: variantID("ammunition", "arrows"), Quantity: 20},
		{Identity: variantID("sailing-ship", "standard"), Quantity: 1},
		{Identity: variantID("mule", "standard"), Quantity: 1},
		{Identity: variantID("potion-of-healing", "greater"), Quantity: 1},
		{Identity: variantID("bag-of-holding", "standard"), Quantity: 1},
		{Identity: variantID("chain-mail", "standard"), Quantity: 0},
		{Identity: variantID("chain-mail", "standard"), Barding: variantID("chain-mail", "standard"), Quantity: 1},
		{Identity: "rowboat", Quantity: 1},
	} {
		if got, err := CargoWeight(record); !errors.Is(err, ErrUnknownWeight) {
			t.Errorf("%+v weighed %v (%v)", record, got, err)
		}
	}
	if got := (Pounds{117, 2}).String(); got != "58 1/2 lb." {
		t.Errorf("format: %s", got)
	}
}
