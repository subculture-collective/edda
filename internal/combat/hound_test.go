package combat

import (
	"slices"
	"testing"

	"github.com/google/uuid"
)

// posted is a fight with a hound that its caster sent beside someone.
func posted(t *testing.T, feet int, beside func(p, n uuid.UUID) uuid.UUID) (e *Encounter, p, n, cast uuid.UUID) {
	t.Helper()
	e, p, n = apart(t, feet)
	cast = uuid.New()
	if err := e.PostHound(cast, beside(p, n)); err != nil {
		t.Fatal(err)
	}
	return e, p, n, cast
}

func besideFoe(_, n uuid.UUID) uuid.UUID    { return n }
func besideCaster(p, _ uuid.UUID) uuid.UUID { return p }

// A hound goes up to 30 feet, and can then bite 5 feet further on.
func TestHoundPosts(t *testing.T) {
	for _, tc := range []struct {
		feet int
		foe  bool
	}{{5, true}, {35, true}, {40, false}} {
		e, p, n := apart(t, tc.feet)
		got := e.HoundPosts(uuid.Nil)
		if !slices.Contains(got, p) || slices.Contains(got, n) != tc.foe {
			t.Errorf("a new hound %d feet from the foe can stand beside %v", tc.feet, got)
		}
	}
	// One that stands beside a foe 35 feet away can still come back, and no further.
	e, p, n, cast := posted(t, 35, besideFoe)
	if got := e.HoundPosts(cast); !slices.Contains(got, p) || !slices.Contains(got, n) {
		t.Errorf("it goes to %v", got)
	}
	far := 70
	e.Space.DistanceFeet = &far
	if got := e.HoundPosts(cast); slices.Contains(got, n) || !slices.Contains(got, p) {
		t.Errorf("it goes to %v after the foe ran", got)
	}
	if err := e.PostHound(cast, n); err == nil {
		t.Error("it went too far")
	}
	if err := e.PostHound(cast, uuid.New()); err == nil {
		t.Error("it stands beside a stranger")
	}
}

// The hound bites who is within 5 feet of it, wherever the caster is.
func TestHoundBites(t *testing.T) {
	e, _, n, cast := posted(t, 30, besideFoe)
	if got := e.HoundBites(); !slices.Equal(got, []HoundBite{{Cast: cast, Foe: n}}) {
		t.Fatalf("beside the foe it bites %v", got)
	}
	// Another post moves the same hound.
	if err := e.PostHound(cast, e.player().ID); err != nil || len(e.Barriers) != 1 || len(e.HoundBites()) != 0 {
		t.Fatalf("beside the caster: %v, %v, %+v", err, e.HoundBites(), e.Barriers)
	}
	if e.npc().HP = 0; len(e.HoundBites()) != 0 {
		t.Fatal("it bites the dead")
	}
}

// The hound keeps its place while the others walk.
func TestHoundStaysWhereItIs(t *testing.T) {
	e, p, n, _ := posted(t, 30, besideCaster)
	for _, step := range []struct {
		name  string
		mover uuid.UUID
		to    int
		bites int
	}{
		{"the foe comes to the caster", n, 5, 1},
		{"the caster runs off", p, 35, 1},
		{"the foe follows", n, 20, 0},
		{"the foe goes back to it", n, 35, 1},
	} {
		if err := e.step(step.mover, n, ptr(*e.Space.DistanceFeet), gap(step.to), false); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		at(e, step.to)
		if got := len(e.HoundBites()); got != step.bites {
			t.Errorf("%s: %d bites, %+v", step.name, got, e.Barriers)
		}
	}
}
