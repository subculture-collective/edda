package combat

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// barrierFight is a fight with a barrier that stops the foe.
func barrierFight(t *testing.T, feet int, b Barrier) (*Encounter, uuid.UUID, uuid.UUID) {
	t.Helper()
	e, p, n := apart(t, feet)
	b.CastID, b.Label = uuid.New(), "barrier"
	b.Stops = []uuid.UUID{n}
	e.SetBarriers([]Barrier{b})
	return e, p, n
}

// apart is a melee encounter whose creatures are feet apart.
func apart(t *testing.T, feet int) (*Encounter, uuid.UUID, uuid.UUID) {
	t.Helper()
	e, p, n := meleeEncounter(t, 30)
	e.npc().Speed = 30
	e.Space.DistanceFeet = &feet
	return e, p, n
}

// gap is a space whose creatures are feet apart.
func gap(feet int) *Space { return &Space{DistanceFeet: &feet} }

func TestBarriersFindTheirMiddle(t *testing.T) {
	for name, tc := range map[string]struct {
		spell           string
		feet            int
		caster, foe     bool
		middle          *int
		casterIn, foeIn bool
	}{
		"the foe is far away":          {srd521.MagicCircleSpell, 30, true, false, new(int), true, false},
		"the foe is beside the caster": {srd521.MagicCircleSpell, 5, true, false, ptr(-10), true, false},
		"both are inside":              {srd521.MagicCircleSpell, 15, true, true, ptr(5), true, true},
		"the foe is inside":            {srd521.MagicCircleSpell, 5, false, true, ptr(15), false, true},
		"nobody is inside":             {srd521.MagicCircleSpell, 5, false, false, nil, false, false},
		"a globe takes in who is near": {srd521.GlobeSpell, 10, true, false, new(int), true, true},
		"and nobody else":              {srd521.AntilifeShellSpell, 15, true, false, new(int), true, false},
	} {
		t.Run(name, func(t *testing.T) {
			e, p, n := apart(t, tc.feet)
			b := Barrier{CastID: uuid.New(), Spell: tc.spell, Slot: 6, Stops: []uuid.UUID{n}}
			if tc.caster {
				b.Inside = append(b.Inside, p)
			}
			if tc.foe {
				b.Inside = append(b.Inside, n)
			}
			e.SetBarriers([]Barrier{b})
			got := e.Barriers[0]
			if (got.Middle == nil) != (tc.middle == nil) || got.Middle != nil && *got.Middle != *tc.middle {
				t.Fatalf("middle=%v", got.Middle)
			}
			if got.has(p) != tc.casterIn || got.has(n) != tc.foeIn {
				t.Fatalf("inside=%v", got.Inside)
			}
		})
	}
}

func TestMagicCircleStopsWhoItNames(t *testing.T) {
	e, p, n := barrierFight(t, 25, Barrier{Spell: srd521.MagicCircleSpell})
	e.Barriers[0].Inside, e.Barriers[0].Middle = []uuid.UUID{p}, new(int)
	e.Advance()
	if e.Active().ID != n {
		e.Advance()
	}
	closed, near, err := e.Approach(5)
	if err != nil || near || closed != 10 || *e.Space.DistanceFeet != 15 {
		t.Fatalf("closed=%d near=%v err=%v at %d", closed, near, err, *e.Space.DistanceFeet)
	}
	if got := e.TakeBarred(); got != "barrier" || e.TakeBarred() != "" {
		t.Fatalf("barred=%q", got)
	}
	if !e.CircleAgainst(n, p) || e.CircleAgainst(p, n) {
		t.Fatal("the circle guards who is inside from the creatures it names")
	}
	// Something else can move the creature through it.
	space := *e.Space
	if err := e.step(n, n, ptr(15), gap(10), true); err != nil || !e.Barriers[0].has(n) {
		t.Fatalf("a pull: %v %+v", err, e.Barriers)
	}
	e.Space = &space
	// The caster steps out of it, away from the creature.
	for _, to := range []int{20, 25} {
		if err := e.step(p, n, ptr(to-5), gap(to), false); err != nil || !e.Barriers[0].has(p) {
			t.Fatalf("still inside: %v %+v", err, e.Barriers)
		}
	}
	if err := e.step(p, n, ptr(25), gap(30), false); err != nil || e.Barriers[0].has(p) || e.CircleAgainst(n, p) {
		t.Fatalf("outside: %v %+v", err, e.Barriers)
	}
}

func TestMagicCircleKeepsCreaturesIn(t *testing.T) {
	e, p, n := barrierFight(t, 15, Barrier{Spell: srd521.MagicCircleSpell, Keeps: true})
	e.Barriers = nil
	e.SetBarriers([]Barrier{{CastID: uuid.New(), Label: "circle", Spell: srd521.MagicCircleSpell, Keeps: true, Stops: []uuid.UUID{n}, Inside: []uuid.UUID{n}}})
	if m := e.Barriers[0].Middle; m == nil || *m != 15 {
		t.Fatalf("middle=%v", m)
	}
	if err := e.step(n, n, ptr(15), gap(10), false); err != nil {
		t.Fatalf("it moves about inside: %v", err)
	}
	if err := e.step(n, n, ptr(5), gap(0), false); err == nil {
		t.Fatal("it can't leave")
	}
	if !e.CircleAgainst(n, p) {
		t.Fatal("the circle guards who is outside")
	}
	if err := e.step(n, n, ptr(5), gap(0), true); err != nil || e.Barriers[0].has(n) {
		t.Fatalf("a push takes it out: %v", err)
	}
}

func TestAntilifeShellMovesWithItsCaster(t *testing.T) {
	e, p, n := barrierFight(t, 20, Barrier{Spell: srd521.AntilifeShellSpell, Inside: nil})
	e.Barriers = nil
	shell := Barrier{CastID: uuid.New(), Label: "Antilife Shell", Spell: srd521.AntilifeShellSpell, Stops: []uuid.UUID{n}, Inside: []uuid.UUID{p}}
	e.SetBarriers([]Barrier{shell})
	if err := e.step(n, n, ptr(15), gap(10), false); err == nil {
		t.Fatal("the creature passed the shell")
	}
	if err := e.step(n, n, ptr(15), gap(10), true); err == nil {
		t.Fatal("a pull took it through the shell")
	}
	if !e.shelled(p, n) {
		t.Fatal("the shell is between them")
	}
	if err := e.step(p, n, ptr(20), gap(15), false); err != nil || e.Barriers[0].Broken {
		t.Fatalf("the shell moves with its caster: %v %+v", err, e.Barriers)
	}
	if err := e.step(p, n, ptr(15), gap(10), false); err != nil || !e.Barriers[0].Broken {
		t.Fatalf("the caster forced the creature through: %v %+v", err, e.Barriers)
	}
	// One that it doesn't stop walks through.
	e.Barriers = nil
	shell.Stops = nil
	e.SetBarriers([]Barrier{shell})
	if err := e.step(n, n, ptr(15), gap(10), false); err != nil || !e.Barriers[0].has(n) {
		t.Fatalf("an Undead passes: %v %+v", err, e.Barriers)
	}
}

func TestGlobeStopsSpellsFromOutside(t *testing.T) {
	e, p, n := apart(t, 20)
	e.SetBarriers([]Barrier{{CastID: uuid.New(), Spell: srd521.GlobeSpell, Slot: 7, Inside: []uuid.UUID{p}}})
	if !e.Globed(n, p, 6) || e.Globed(n, p, 7) || e.Globed(p, n, 1) {
		t.Fatalf("globe=%+v", e.Barriers)
	}
	// The caster teleports away from it, and the creature goes in.
	if err := e.TeleportTo(map[uuid.UUID]int{n: 45}); err != nil {
		t.Fatal(err)
	}
	if b := e.Barriers[0]; b.has(p) || *b.Middle != 25 || e.Globed(n, p, 1) {
		t.Fatalf("after the teleport: %+v", b)
	}
	if err := e.step(n, n, ptr(40), gap(35), false); err != nil || !slices.Contains(e.Barriers[0].Inside, n) || !e.Globed(p, n, 1) {
		t.Fatalf("%v %+v", err, e.Barriers)
	}
}
