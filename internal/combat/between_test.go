package combat

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

// halflingFight is a Small player's turn with creature A 5 feet away in front
// of foe B, who is at distance feet behind Half Cover.
func halflingFight(t *testing.T, distance int, size string) (*Encounter, [3]uuid.UUID) {
	t.Helper()
	e, p, ids := newPack(t)
	for e.Active().ID != p {
		e.Advance()
	}
	e.Budget.Movement = 30
	space := foeSpace(distance)
	space.Cover = "half"
	e.SetFoeSpace(ids[1], *space)
	if err := e.Aim(ids[1]); err != nil {
		t.Fatal(err)
	}
	e.SetBetween(&Between{Creature: ids[0], Foes: []uuid.UUID{ids[1]}, OwnSize: "small", Size: size, Nimble: true, Stealthy: true})
	return e, ids
}

func TestHalflingNimblenessStepsThroughALargerCreature(t *testing.T) {
	for _, tc := range []struct {
		size                 string
		ally, free           bool
		distance, end, spend int
	}{
		// 5 feet of a foe's space at double cost and 5 feet beyond it.
		{"medium", false, false, 25, 15, 15},
		{"large", false, false, 25, 10, 25},
		{"medium", true, false, 25, 15, 10},
		{"medium", false, true, 25, 15, 10},
		{"medium", false, false, 15, 5, 15},
	} {
		e, ids := halflingFight(t, tc.distance, tc.size)
		e.actor(ids[0]).Ally = tc.ally
		e.Active().FreeMovement = tc.free
		cost, err := e.PassageCost()
		if err != nil || cost != tc.spend {
			t.Fatalf("%+v: cost %d %v", tc, cost, err)
		}
		if err := e.Spend(e.Active().ID, EncounterApproach); err != nil {
			t.Fatalf("%+v: %v", tc, err)
		}
		if e.DistanceTo(ids[1]) != tc.end || e.Space.Cover != "none" || e.Budget.Movement != 30-tc.spend || e.Budget.Moved != tc.distance-tc.end {
			t.Fatalf("%+v: at %d, cover %s, budget %+v", tc, e.DistanceTo(ids[1]), e.Space.Cover, e.Budget)
		}
	}
}

func TestHalflingNimblenessRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(e *Encounter, ids [3]uuid.UUID)
		size   string
		feet   int
		reason string
	}{
		"a Small creature":        {nil, "small", 25, "one size larger"},
		"an unknown size":         {nil, "", 25, "size is unknown"},
		"ending inside the space": {nil, "large", 15, "no room beyond"},
		"too far from it":         {func(e *Encounter, ids [3]uuid.UUID) { e.SetFoeSpace(ids[0], *foeSpace(10)) }, "medium", 25, "within 5 feet"},
		"too little movement":     {func(e *Encounter, _ [3]uuid.UUID) { e.Budget.Movement = 10 }, "medium", 25, "movement"},
		"more in the way":         {func(e *Encounter, _ [3]uuid.UUID) { e.Space.Cover = "three-quarters" }, "medium", 25, "More than A"},
		"without the trait":       {func(e *Encounter, _ [3]uuid.UUID) { e.between.Nimble = false }, "medium", 25, "unobstructed"},
		"the creature fell":       {func(e *Encounter, ids [3]uuid.UUID) { e.actor(ids[0]).HP = 0 }, "medium", 25, "unobstructed"},
		"a foe it doesn't cover":  {func(e *Encounter, ids [3]uuid.UUID) { e.between.Foes = []uuid.UUID{ids[2]} }, "medium", 25, "unobstructed"},
	} {
		e, ids := halflingFight(t, tc.feet, tc.size)
		if tc.change != nil {
			tc.change(e, ids)
		}
		before, budget := *e.Space.DistanceFeet, e.Budget
		if err := e.Spend(e.Active().ID, EncounterApproach); err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("%s: %v", name, err)
		}
		if *e.Space.DistanceFeet != before || e.Budget.Movement != budget.Movement || e.Budget.Moved != budget.Moved {
			t.Errorf("%s: a refusal moved the Halfling", name)
		}
	}
}

// A step toward the adjacent creature itself goes on to the foe behind it.
func TestAimPastTheCreatureInTheWay(t *testing.T) {
	e, ids := halflingFight(t, 25, "medium")
	if err := e.Aim(ids[0]); err != nil {
		t.Fatal(err)
	}
	e.AimPast()
	if e.FocusFoe().ID != ids[1] {
		t.Fatal("did not aim past the creature")
	}
	_ = e.Aim(ids[2])
	e.AimPast()
	if e.FocusFoe().ID != ids[2] {
		t.Fatal("aimed away from another foe")
	}
}

func TestNaturallyStealthyHidesBehindALargerCreature(t *testing.T) {
	all := func(ids [3]uuid.UUID) []uuid.UUID { return ids[1:] }
	for name, tc := range map[string]struct {
		change func(e *Encounter, ids [3]uuid.UUID)
		size   string
		reason string
	}{
		"behind a Medium ally":    {nil, "medium", ""},
		"behind a Small creature": {nil, "small", "one size larger"},
		"behind an unknown size":  {nil, "", "size is unknown"},
		"another foe sees it":     {func(e *Encounter, ids [3]uuid.UUID) { e.between.Foes = ids[1:2] }, "medium", "C can still see you"},
		"a wall hides it from the other foe": {func(e *Encounter, ids [3]uuid.UUID) {
			e.between.Foes = ids[1:2]
			space := foeSpace(30)
			space.Cover = "total"
			e.SetFoeSpace(ids[2], *space)
		}, "medium", ""},
		"without the trait": {func(e *Encounter, _ [3]uuid.UUID) { e.between.Stealthy = false }, "medium", "Hide"},
		"no ruling":         {func(e *Encounter, _ [3]uuid.UUID) { e.SetBetween(nil) }, "medium", "Hide"},
	} {
		e, ids := halflingFight(t, 25, tc.size)
		e.actor(ids[0]).Ally = true
		e.between.Foes = all(ids)
		if tc.change != nil {
			tc.change(e, ids)
		}
		reason := e.HideReason()
		if (reason == "") != (tc.reason == "") || !strings.Contains(strings.ToLower(reason), strings.ToLower(tc.reason)) {
			t.Errorf("%s: %q", name, reason)
		}
	}
}
