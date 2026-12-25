package game

import (
	"reflect"
	"testing"

	"github.com/google/uuid"
)

func TestSureLinks(t *testing.T) {
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	got := sureLinks([]CohortTarget{{ID: a, Distance: 10}, {ID: b, Distance: 20}, {ID: c, Distance: 25}})
	if want := map[uuid.UUID][]uuid.UUID{a: {b}, b: {a}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("links %v, want %v", got, want)
	}
	if got := sureLinks([]CohortTarget{{ID: a, Distance: 15}, {ID: b, Distance: 20}}); got != nil {
		t.Fatalf("links %v, want none", got)
	}
}

// Only a leap reaches this target, so it can't come first.
func TestALeapTargetCannotComeFirst(t *testing.T) {
	near, far := uuid.New(), uuid.New()
	p := CohortPlan{MaxTargets: 2, Linked: true, Chain: map[uuid.UUID][]uuid.UUID{near: {far}, far: {near}}, Targets: []CohortTarget{{ID: near}, {ID: far, Leap: true}}}
	if _, ok := p.Select(uuid.Nil, []uuid.UUID{near, far}); !ok {
		t.Fatal("the leap is refused")
	}
	for _, ids := range [][]uuid.UUID{{far}, {far, near}} {
		if _, ok := p.Select(uuid.Nil, ids); ok {
			t.Fatalf("%v is accepted", ids)
		}
	}
}
