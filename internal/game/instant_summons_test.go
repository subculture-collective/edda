package game

import (
	"reflect"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestArrangementWithoutAnItem(t *testing.T) {
	chain, rope, pack, mule := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	pounds := srd521.WholePounds
	load := &Arrangement{Animals: []uuid.UUID{mule}, Total: pounds(225), LimitPounds: 500, Cargo: []CargoEntry{
		{ItemID: rope, Weight: pounds(5)},
		{ItemID: pack, Weight: pounds(20), Contents: []uuid.UUID{chain}},
	}}
	got := load.without(chain, pounds(10))
	want := &Arrangement{Animals: []uuid.UUID{mule}, Total: pounds(215), LimitPounds: 500, Cargo: []CargoEntry{
		{ItemID: rope, Weight: pounds(5)},
		{ItemID: pack, Weight: pounds(10), Contents: []uuid.UUID{}},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("from a pack: %+v", got)
	}
	if len(load.Cargo[1].Contents) != 1 || load.Total != pounds(225) {
		t.Fatalf("the saved load changed: %+v", load)
	}
	if got = load.without(rope, pounds(5)); len(got.Cargo) != 1 || got.Cargo[0].ItemID != pack || got.Total != pounds(220) {
		t.Fatalf("a loose item: %+v", got)
	}
	if got = (&Arrangement{Cargo: load.Cargo[:1], Total: pounds(5)}).without(rope, pounds(5)); got != nil {
		t.Fatalf("an empty vehicle: %+v", got)
	}
}

// The storyteller's word on a missing object counts for an hour, at the place where it was
// given, and for the casting that it was asked for.
func TestSummonsWhereHolds(t *testing.T) {
	here, there := uuid.New(), uuid.New()
	mark := srd521.InstantSummonsMark{CastID: uuid.New()}
	word := summonsWhere{Profile: summonsWhereProfile, Location: here, Cast: mark.CastID, At: 100}
	with := func(change func(*summonsWhere)) summonsWhere {
		w := word
		change(&w)
		return w
	}
	for name, tc := range map[string]struct {
		w     summonsWhere
		at    *uuid.UUID
		now   int
		holds bool
	}{
		"nobody has it":       {word, &here, 100, true},
		"somebody has it":     {with(func(w *summonsWhere) { w.Who, w.Where = "Vess", "The market" }), &here, 3699, true},
		"an hour later":       {word, &here, 3700, false},
		"before it was given": {word, &here, 99, false},
		"elsewhere":           {word, &there, 100, false},
		"nowhere":             {word, nil, 100, false},
		"another casting":     {with(func(w *summonsWhere) { w.Cast = uuid.New() }), &here, 100, false},
		"no place":            {with(func(w *summonsWhere) { w.Who = "Vess" }), &here, 100, false},
		"another profile":     {with(func(w *summonsWhere) { w.Profile = "" }), &here, 100, false},
	} {
		if got := tc.w.holds(mark, tc.at, tc.now); got != tc.holds {
			t.Errorf("%s: %v", name, got)
		}
	}
}
