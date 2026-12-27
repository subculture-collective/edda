package srd521

import (
	"strings"
	"testing"
)

// The tables of Breaking Objects (p. 178).
func TestObjectsHaveThePrintedArmorAndHitPoints(t *testing.T) {
	for material, want := range map[string]int{"cloth": 11, "paper": 11, "rope": 11, "crystal": 13, "glass": 13, "ice": 13, "wood": 15, "stone": 17, "iron": 19, "steel": 19, "mithral": 21, "adamantine": 23, "cheese": 0} {
		if got := ObjectArmorClass(material); got != want {
			t.Fatalf("%s: AC %d, want %d", material, got, want)
		}
	}
	for _, c := range []struct {
		size               string
		fragile, resilient ObjectHP
	}{
		{"tiny", ObjectHP{2, 1, 4}, ObjectHP{5, 2, 4}},
		{"small", ObjectHP{3, 1, 6}, ObjectHP{10, 3, 6}},
		{"medium", ObjectHP{4, 1, 8}, ObjectHP{18, 4, 8}},
		{"large", ObjectHP{5, 1, 10}, ObjectHP{27, 5, 10}},
	} {
		fragile, _ := ObjectHitPoints(c.size, true)
		resilient, ok := ObjectHitPoints(c.size, false)
		if !ok || fragile != c.fragile || resilient != c.resilient {
			t.Fatalf("%s: %+v, %+v", c.size, fragile, resilient)
		}
	}
	if _, ok := ObjectHitPoints("huge", false); ok {
		t.Fatal("a huge object has Hit Points of its own")
	}
	if len(ObjectMaterials()) != 12 || len(ObjectSizes()) != 4 {
		t.Fatalf("%v, %v", ObjectMaterials(), ObjectSizes())
	}
}

func TestObjectBodyIsAgreedRolledAndDamaged(t *testing.T) {
	bottle, err := NewObjectBody("glass", "tiny", true, nil)
	if err != nil || bottle.HP != 2 || bottle.MaxHP != 2 || !bottle.Valid() {
		t.Fatalf("%+v, %v", bottle, err)
	}
	rolled, err := NewObjectBody("glass", "tiny", true, &faceDice{faces: []int{4}})
	if err != nil || rolled.HP != 4 || rolled.MaxHP != 4 || !rolled.Valid() {
		t.Fatalf("%+v, %v", rolled, err)
	}
	for _, c := range [][2]string{{"cheese", "tiny"}, {"glass", "huge"}, {"", ""}} {
		if _, err := NewObjectBody(c[0], c[1], true, nil); err == nil {
			t.Fatalf("%v was accepted", c)
		}
	}
	if took := bottle.Takes([]DamagePart{{Type: "poison", Amount: 9}, {Type: "psychic", Amount: 9}}); took != 0 || bottle.HP != 2 {
		t.Fatalf("Poison and Psychic damage did %d: %+v", took, bottle)
	}
	if took := bottle.Takes([]DamagePart{{Type: "thunder", Amount: 1}, {Type: "poison", Amount: 9}}); took != 1 || bottle.HP != 1 {
		t.Fatalf("1 Thunder damage did %d: %+v", took, bottle)
	}
	if took := bottle.Takes([]DamagePart{{Type: "fire", Amount: 7}}); took != 7 || bottle.HP != 0 || !bottle.Valid() {
		t.Fatalf("7 Fire damage did %d: %+v", took, bottle)
	}
	// Resistance halves each type by itself.
	orb := ObjectBody{MadeOf: "crystal", Size: "tiny", HP: 5, MaxHP: 5}
	if took := orb.Takes([]DamagePart{{Type: "fire", Amount: 3}, {Type: "fire", Amount: 2}, {Type: "thunder", Amount: 3}}, AllDamage); took != 3 || orb.HP != 2 {
		t.Fatalf("a magic item took %d: %+v", took, orb)
	}
	orb.HP = 5
	if took := orb.Takes([]DamagePart{{Type: "fire", Amount: 3}, {Type: "cold", Amount: 3}}, "fire"); took != 4 || orb.HP != 1 {
		t.Fatalf("underwater it took %d: %+v", took, orb)
	}
	for _, bad := range []ObjectBody{
		{MadeOf: "glass", Size: "tiny", Fragile: true, HP: 3, MaxHP: 2},
		{MadeOf: "glass", Size: "tiny", Fragile: true, HP: 5, MaxHP: 5},
		{MadeOf: "glass", Size: "tiny", Fragile: true, HP: 2, MaxHP: 2, Holds: "sack"},
		{MadeOf: "glass", Size: "tiny", Fragile: true, HP: 2, MaxHP: 2, Holds: "bottle-glass", Pints: 1.6},
		{MadeOf: "glass", Size: "tiny", Fragile: true, HP: 2, MaxHP: 2, Pints: 1},
		{},
	} {
		if bad.Valid() {
			t.Fatalf("%+v is valid", bad)
		}
	}
}

// The capacities come from the equipment records: a Glass Bottle holds 1½ pints (p. 96).
func TestContainersHoldThePrintedLiquid(t *testing.T) {
	for slug, want := range map[string]float64{"barrel": 320, "bottle-glass": 1.5, "flask": 1, "jug": 8, "pot-iron": 8, "vial": 0.25, "waterskin": 4, "sack": 0, "perfume": 0} {
		if got := LiquidPints(slug); got != want {
			t.Fatalf("%s holds %v pints, want %v", slug, got, want)
		}
	}
	for _, c := range []struct {
		slug  string
		pints float64
		want  string
	}{
		{"bottle-glass", 1.5, ""},
		{"bottle-glass", 0, ""},
		{"bottle-glass", 1.6, "at most 1.5 pints of liquid, not 1.6 pints of liquid"},
		{"flask", 2, "at most 1 pint of liquid"},
		{"vial", -1, "less than 0"},
		{"sack", 1, "container must be one of barrel, bottle-glass"},
	} {
		if got := FillContainer(c.slug, c.pints); (got == "") != (c.want == "") || !strings.Contains(got, c.want) {
			t.Fatalf("%v pints in a %s: %q, want %q", c.pints, c.slug, got, c.want)
		}
	}
}

func TestObjectBodyTellsWhatIsLeft(t *testing.T) {
	b := ObjectBody{MadeOf: "glass", Size: "tiny", Fragile: true, HP: 1, MaxHP: 2, Holds: "bottle-glass", Pints: 1.5}
	if got, want := b.Left(), "glass, tiny, fragile, AC 13, 1 of 2 Hit Points, with 1.5 pints of liquid in it"; got != want {
		t.Fatalf("%q, want %q", got, want)
	}
}
