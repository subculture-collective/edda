package srd521

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func travelSpell(t *testing.T, id string) StorySpell {
	t.Helper()
	s, ok := StorySpellByID(id)
	if !ok {
		t.Fatalf("%s isn't a story spell", id)
	}
	return s
}

func TestTripsOfTheTravelSpells(t *testing.T) {
	for _, c := range []struct {
		spell, choice string
		want          Trip
		goes          bool
	}{
		{TeleportSpell, TeleportCreatures, Trip{Company: 8, Feet: 10, Chosen: true, Familiar: true}, true},
		{TeleportSpell, TeleportObject, Trip{Object: true, Feet: 10, Chosen: true, Familiar: true}, true},
		{TeleportSpell, "", Trip{}, false},
		{PlaneShiftSpell, "", Trip{Company: 8, Feet: 5, Chosen: true, Planes: true, Rod: true}, true},
		{TransportPlantsSpell, "", Trip{Link: true, Feet: 10, Chosen: true}, true},
		{TransportPlantsSpell, StoryStep, Trip{}, true},
		{TransportPlantsSpell, StorySend, Trip{Others: true}, true},
		{GateSpell, GateOpen, Trip{Link: true, Feet: 60, Chosen: true, Planes: true, Portal: true}, true},
		{GateSpell, GateName, Trip{Link: true, Feet: 60, Chosen: true, Planes: true, Portal: true, Named: true}, true},
		{GateSpell, "", Trip{}, false},
		{GateSpell, StoryStep, Trip{Planes: true, Portal: true}, true},
		{GateSpell, StorySend, Trip{Planes: true, Portal: true, Others: true}, true},
		{TransportPlantsSpell, StoryEnd, Trip{}, false},
		{WordOfRecallSpell, RecallReturn, Trip{Company: 5, Feet: 5}, true},
		{WordOfRecallSpell, RecallPrepare, Trip{}, false},
		{DimensionDoorSpell, "", Trip{Company: 1, Feet: 5, Chosen: true, Exact: true}, true},
		{TreeStrideSpell, "", Trip{}, false},
		{TreeStrideSpell, StoryStride, Trip{}, false},
	} {
		if got, goes := travelSpell(t, c.spell).Trip(c.choice, 9); !reflect.DeepEqual(got, c.want) || goes != c.goes {
			t.Errorf("%s %q: %+v %v", c.spell, c.choice, got, goes)
		}
	}
	if s := travelSpell(t, TreeStrideSpell); s.StoryAsks("") || !s.StoryAsks(StoryStride) || !StoryUse(StoryStride) || !StoryUse(StoryStep) {
		t.Error("Tree Stride asks about the trees when the caster uses it, not when they cast it")
	}
}

// The Teleportation Outcome table (SRD 5.2.1 p. 169).
func TestTeleportationOutcomeTable(t *testing.T) {
	for id, bounds := range map[string][4]int{
		// The highest number of a mishap, a similar area, off target and on target.
		FamiliarCircle: {0, 0, 0, 100},
		FamiliarObject: {0, 0, 0, 100},
		FamiliarVery:   {5, 13, 24, 100},
		FamiliarCasual: {33, 43, 53, 100},
		FamiliarOnce:   {43, 53, 73, 100},
		FamiliarFalse:  {50, 100, 100, 100},
	} {
		row, ok := FamiliarityByID(id)
		if !ok {
			t.Fatalf("no row %s", id)
		}
		for d100 := 1; d100 <= 100; d100++ {
			want := ArrivalOn
			switch {
			case d100 <= bounds[0]:
				want = ArrivalMishap
			case d100 <= bounds[1]:
				want = ArrivalSimilar
			case d100 <= bounds[2]:
				want = ArrivalOff
			}
			if got := row.Outcome(d100); got != want {
				t.Errorf("%s at %d: %s, want %s", id, d100, got, want)
			}
		}
	}
	if len(Familiarities()) != 6 {
		t.Errorf("%d rows", len(Familiarities()))
	}
}

// The player never reads that a destination is false.
func TestTeleportOddsHideAFalseDestination(t *testing.T) {
	fake, _ := FamiliarityByID(FamiliarFalse)
	once, _ := FamiliarityByID(FamiliarOnce)
	circle, _ := FamiliarityByID(FamiliarCircle)
	if fake.Odds() != once.Odds() || strings.Contains(strings.ToLower(fake.Odds()), "false") {
		t.Errorf("a false destination reads %q", fake.Odds())
	}
	if want := "Viewed once or described: a mishap on 1–43, a similar place on 44–53, off target on 54–73 and there on 74–100."; once.Odds() != want {
		t.Errorf("odds %q", once.Odds())
	}
	if circle.Odds() != "Permanent circle: you arrive there." {
		t.Errorf("odds %q", circle.Odds())
	}
}

func TestTeleportDice(t *testing.T) {
	once, _ := FamiliarityByID(FamiliarOnce)
	if r, err := once.RollArrival(&faceDice{faces: []int{54}}); err != nil || r != (ArrivalRoll{D100: 54, Outcome: ArrivalOff}) {
		t.Errorf("arrival %+v %v", r, err)
	}
	if dice, total, err := RollMishap(&faceDice{faces: []int{2, 7, 10}}); err != nil || total != 19 || !slices.Equal(dice, []int{2, 7, 10}) {
		t.Errorf("mishap %v %d %v", dice, total, err)
	}
	if dice, total, err := RollCollision(&faceDice{faces: []int{1, 6, 3, 2}}); err != nil || total != 12 || !slices.Equal(dice, []int{1, 6, 3, 2}) {
		t.Errorf("a taken spot %v %d %v", dice, total, err)
	}
	for d8, want := range []string{"east", "southeast", "south", "southwest", "west", "northwest", "north", "northeast"} {
		if miles, direction, err := RollOffTarget(&faceDice{faces: []int{3, 12, d8 + 1}}); err != nil || miles != 15 || direction != want {
			t.Errorf("off target %d %s %v, want %s", miles, direction, err, want)
		}
	}
}

func TestPlanes(t *testing.T) {
	for plane, want := range map[string]string{"": "Material Plane", "  ": "Material Plane", "material": "Material Plane", "the Feywild": "Feywild", " The  Astral   Plane ": "Astral Plane", "the": "the"} {
		if got := PlaneName(plane); got != want {
			t.Errorf("%q: %q", plane, got)
		}
	}
	if !SamePlane("", "the material plane") || SamePlane("Feywild", "Shadowfell") {
		t.Error("planes compare by name")
	}
	for raw, want := range map[string]string{"": "", "{}": "", `{"srd521_plane":"the Material Plane"}`: "", `{"srd521_plane":"the Feywild"}`: "Feywild", `{"srd521_plane":7}`: ""} {
		if got := PlaneOf([]byte(raw)); got != want {
			t.Errorf("%s: %q", raw, got)
		}
	}
}
