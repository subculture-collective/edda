package srd521

import (
	"slices"
	"strings"
	"testing"
)

// #2357 I46: a failed check with an Amulet of the Planes rolls on its printed table.
func TestRollStray(t *testing.T) {
	b, err := LoadItems225()
	if err != nil {
		t.Fatal(err)
	}
	var table *ItemAmuletPlanes
	for _, f := range b.Families {
		if d := f.Variants[0].Details.Planes; d != nil {
			table = d
		}
	}
	for _, row := range table.Destinations {
		for _, d100 := range []int{row.Min, row.Max} {
			if row.SubDieSides == 0 {
				want := AstralPlane
				if row.Min == 1 {
					want = "Hades" // The plane that the wearer named.
				}
				if got, err := RollStray("the Hades", &seqDice{faces: []int{d100}}); err != nil || got.Plane != want || got.Die != 0 || got.D100 != d100 {
					t.Errorf("d100 %d: %+v %v, printed %+v", d100, got, err, row)
				}
				continue
			}
			if len(row.Planes) != row.SubDieSides {
				t.Fatalf("%+v", row)
			}
			for i, p := range row.Planes {
				got, err := RollStray("Hades", &seqDice{faces: []int{d100, i + 1}})
				if err != nil || !strings.EqualFold(strings.ReplaceAll(got.Plane, " ", "-"), p.Plane) || got.Die != i+1 {
					t.Errorf("d100 %d, %d: %+v %v, printed %+v", d100, i+1, got, err, p)
				}
			}
		}
	}
}

// A new Cubic Gate leads to the Material Plane and five others, all different.
func TestRollSides(t *testing.T) {
	sides, err := RollSides(&seqDice{faces: []int{1, 1, 4, 20, 19}})
	if want := []string{MaterialPlane, "Plane of Air", "Plane of Earth", "Shadowfell", AstralPlane, "Pandemonium"}; err != nil || !slices.Equal(sides, want) {
		t.Fatalf("%q %v", sides, err)
	}
	if got := SidesText(sides); got != "the Material Plane, the Plane of Air, the Plane of Earth, the Shadowfell, the Astral Plane and Pandemonium" {
		t.Error(got)
	}
	for plane, want := range map[string]string{"Plane of Fire": "on the Plane of Fire", "the Feywild": "in the Feywild", "Limbo": "in Limbo", "Mount Celestia": "in Mount Celestia", "Nine Hells": "in the Nine Hells", AstralPlane: "on the Astral Plane"} {
		if got := InPlane(plane); got != want {
			t.Errorf("%s: %q", plane, got)
		}
	}
	for raw, want := range map[string]int{
		`{"srd521_planes":["a","b","c","d","e","f"]}`: 6, `{"srd521_planes":["a","b"]}`: 0, `{"srd521_planes":["a","b","c","d","e",""]}`: 0, `{}`: 0, `[`: 0,
	} {
		if got := readSides([]byte(raw)); len(got) != want {
			t.Errorf("%s: %q", raw, got)
		}
	}
}

// The items' trips need no forked rod. A Cubic Gate goes only where a side leads.
func TestPlanarItemTrips(t *testing.T) {
	shift, ok := LastingSpellByID(PlaneShiftSpell)
	if !ok {
		t.Fatal("Plane Shift")
	}
	trip, ok := shift.Trip("", 7)
	if !ok || !trip.Rod {
		t.Fatalf("%+v", trip)
	}
	sides := []string{MaterialPlane, "Plane of Air", Feywild, "Shadowfell", AstralPlane, "Hades"}
	gate, amulet := trip.From(ItemFacts{ID: CubicGateID}, sides), trip.From(ItemFacts{ID: AmuletOfThePlanesID}, nil)
	if gate.Rod || amulet.Rod || amulet.Strays != AmuletFeet || gate.Strays != 0 || trip.Strays != 0 || len(trip.Keyed) != 0 {
		t.Errorf("%+v %+v", gate, amulet)
	}
	for plane, want := range map[string]string{"": "", "the Feywild": "", "hades": "", "Limbo": "No side of the Cubic Gate is keyed to that plane. They are keyed to the Material Plane, the Plane of Air, the Feywild, the Shadowfell, the Astral Plane and Hades."} {
		if got := gate.Unkeyed(plane); got != want {
			t.Errorf("%q: %q", plane, got)
		}
		if got := amulet.Unkeyed(plane); got != "" {
			t.Errorf("the amulet, %q: %q", plane, got)
		}
	}
	well, ok := LastingSpellByID(WellOfManyWorldsID)
	if opens, goes := well.Trip("", 0); !ok || !well.Endless() || !goes || !opens.Fated {
		t.Errorf("the well: %+v", well)
	}
	var uses []string
	for _, use := range well.Uses(false) {
		uses = append(uses, use.ID)
	}
	if !slices.Equal(uses, []string{StoryStep, StorySend, StoryFold}) {
		t.Errorf("the well's uses: %q", uses)
	}
}

// What the items say they give, which the storyteller reads as well.
func TestPlanarItemWords(t *testing.T) {
	for id, want := range map[string]string{
		AmuletOfThePlanesID: "while you wear it, casts Plane Shift, with no spell slot or component, if you succeed on a DC 15 Intelligence (Arcana) check; a failure takes you and everything within 15 feet of you to a random place; you must be attuned to it",
		CubeOfForceID:       "Wall of Force for 5 charges (save DC 17), with no spell slot or component; it holds 10 charges and regains 1d6 each dawn; you must be attuned to it",
		CubicGateID:         "its sides are keyed to",
		WellOfManyWorldsID:  "you can take a Magic action to unfold it on a solid surface, where it is a portal, 6 feet across",
	} {
		m, ok := ReadMagicItem(magicProperties(t, id, "", "", map[string]any{ItemPlanesKey: []string{MaterialPlane, "b", "c", "d", "e", "f"}}))
		if !ok || !m.Playable() || !strings.Contains(m.Gives(), want) {
			t.Errorf("%s: %v %q", id, ok, m.Gives())
		}
	}
}

// The well rests 1d8 hours from when it opens, and the amulet's check is part of what it costs.
func TestPlanarItemUse(t *testing.T) {
	well, _ := CohortSpellByID(WellOfManyWorldsID)
	item := ItemFacts{ID: WellOfManyWorldsID, Owned: true, Held: true}
	casting, reason := SpellItemCasting(item, well, 0)
	if casting == nil {
		t.Fatal(reason)
	}
	use, err := UseSpellItem(rogueBuild(t, 13).sheet(), item, casting, &seqDice{faces: []int{5}})
	if err != nil || use.RestHours != 5 || use.Line() != " The Well of Many Worlds can't open another portal for 5 hours." {
		t.Errorf("%+v %v %q", use, err, use.Line())
	}
	shift, _ := CohortSpellByID(PlaneShiftSpell)
	amulet, reason := SpellItemCasting(ItemFacts{ID: AmuletOfThePlanesID, Owned: true, Worn: true, Attuned: true}, shift, 0)
	if amulet == nil || amulet.CheckDC != AmuletDC || amulet.Charges != 0 {
		t.Fatalf("%+v %s", amulet, reason)
	}
	use.Check, use.CheckDC, use.Failed, use.RestHours = &CheckReceipt{Total: 9}, AmuletDC, true, 0
	use.portal = false
	if got := use.Line(); got != " Intelligence (Arcana) check 9 vs DC 15 fails." {
		t.Error(got)
	}
}
