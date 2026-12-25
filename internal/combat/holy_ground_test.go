package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// groundFight is a fight with the ground of a spell that stops and affects the foe.
func groundFight(t *testing.T, feet int, b Barrier, caster, foe bool) (*Encounter, uuid.UUID, uuid.UUID) {
	t.Helper()
	e, p, n := apart(t, feet)
	b.CastID, b.Label = uuid.New(), b.Spell
	inside := []uuid.UUID{}
	if caster {
		inside = append(inside, p)
	}
	if foe {
		inside = append(inside, n)
	}
	e.PutGround(b, inside, nil)
	known := e.Grounds()
	known[0].Affects = []uuid.UUID{n}
	if b.Spell == srd521.HallowSpell {
		known[0].Stops = known[0].Affects
	}
	e.SetBarriers(known)
	return e, p, n
}

func TestGroundFindsItsMiddle(t *testing.T) {
	for name, tc := range map[string]struct {
		feet, reach int
		caster, foe bool
		middle      *int
	}{
		"both are on it":              {30, 60, true, true, new(int)},
		"the foe is outside":          {30, 60, true, false, ptr(-35)},
		"the caster is outside":       {30, 60, false, true, ptr(65)},
		"nobody is on it":             {30, 60, false, false, ptr(-65)},
		"it is too small for the two": {30, 5, true, true, nil},
	} {
		t.Run(name, func(t *testing.T) {
			e, p, n := groundFight(t, tc.feet, Barrier{Spell: srd521.ForbiddanceSpell, Reach: tc.reach}, tc.caster, tc.foe)
			got := e.Grounds()[0]
			if (got.Middle == nil) != (tc.middle == nil) || got.Middle != nil && *got.Middle != *tc.middle {
				t.Fatalf("middle=%v", got.Middle)
			}
			if got.has(p) != tc.caster || got.has(n) != tc.foe || len(got.Entered) != 0 {
				t.Fatalf("inside=%v entered=%v", got.Inside, got.Entered)
			}
		})
	}
}

func TestForbiddanceHurtsWhoComesIn(t *testing.T) {
	e, _, n := groundFight(t, 30, Barrier{Spell: srd521.ForbiddanceSpell, Reach: 60}, true, false)
	ground := e.Grounds()[0]
	if err := e.step(n, n, 30, gap(25), false); err != nil {
		t.Fatal(err)
	}
	if got := e.TakeEntered(ground.CastID); len(got) != 1 || got[0] != n || !e.Grounds()[0].Hurts(n) {
		t.Fatalf("entered=%v", got)
	}
	if len(e.TakeEntered(ground.CastID)) != 0 {
		t.Fatal("it came in once")
	}
	if e.StruckEntering(ground.CastID, n) || !e.StruckEntering(ground.CastID, n) {
		t.Fatal("entering hurts once on a turn")
	}
	e.Advance()
	if e.StruckEntering(ground.CastID, n) {
		t.Fatal("entering hurts again on the next turn")
	}
	// The storyteller says that it said the password, and then that it has left.
	e.PutGround(ground, []uuid.UUID{n}, []uuid.UUID{n})
	if e.Grounds()[0].Hurts(n) || len(e.TakeEntered(ground.CastID)) != 0 {
		t.Fatal("the password keeps it safe")
	}
	e.PutGround(ground, nil, nil)
	if e.Grounds()[0].has(n) {
		t.Fatal("it has left")
	}
	e.PutGround(ground, []uuid.UUID{n}, nil)
	if got := e.TakeEntered(ground.CastID); len(got) != 1 {
		t.Fatalf("whom the storyteller adds has come in: %v", got)
	}
}

func TestHallowKeepsCreaturesOut(t *testing.T) {
	e, p, n := groundFight(t, 30, Barrier{Spell: srd521.HallowSpell, Effect: srd521.HallowCourage, Reach: 60}, true, false)
	if err := e.step(n, n, 30, gap(25), false); err == nil {
		t.Fatal("it can't willingly enter")
	}
	if !e.HallowAgainst(n, p) || e.HallowAgainst(p, n) || e.HallowOn(n, srd521.HallowCourage) != nil {
		t.Fatal("the ground guards who is on it")
	}
	if err := e.step(n, n, 30, gap(25), true); err != nil || e.HallowOn(n, srd521.HallowCourage) == nil || e.HallowOn(n, srd521.HallowFear) != nil {
		t.Fatalf("a push takes it in: %v %+v", err, e.Barriers)
	}
	if err := e.step(n, n, 25, gap(30), false); err != nil || e.HallowOn(n, srd521.HallowCourage) != nil {
		t.Fatalf("it leaves as it likes: %v", err)
	}
	// The caster walks 25 feet off the ground, and the foe can follow over it no more.
	for to := 25; to >= 5; to -= 5 {
		if err := e.step(p, n, to+5, gap(to), false); err != nil {
			t.Fatal(err)
		}
	}
	if e.Grounds()[0].has(p) != (*e.Grounds()[0].Middle >= -60) {
		t.Fatalf("ground=%+v", e.Grounds()[0])
	}
}

func TestGroundStopsTeleports(t *testing.T) {
	e, _, n := groundFight(t, 30, Barrier{Spell: srd521.ForbiddanceSpell, Reach: 10}, false, true)
	if err := e.TeleportTo(map[uuid.UUID]int{n: 10}); err == nil {
		t.Fatal("nobody can teleport into a Forbiddance")
	}
	if err := e.TeleportTo(map[uuid.UUID]int{n: 40}); err != nil || *e.Space.DistanceFeet != 40 {
		t.Fatalf("away from it: %v", err)
	}

	out, p, n := groundFight(t, 30, Barrier{Spell: srd521.ForbiddanceSpell, Reach: 10}, true, false)
	if err := out.TeleportTo(map[uuid.UUID]int{n: 60}); err != nil || out.Grounds()[0].has(p) {
		t.Fatalf("a Forbiddance lets creatures teleport out: %v %+v", err, out.Barriers)
	}

	for _, affected := range []bool{true, false} {
		e, p, n := groundFight(t, 30, Barrier{Spell: srd521.HallowSpell, Effect: srd521.HallowInterference, Reach: 10}, true, false)
		if affected {
			e.Barriers[0].Affects = []uuid.UUID{p}
		}
		if err := e.TeleportTo(map[uuid.UUID]int{n: 35}); err != nil {
			t.Fatalf("within the ground: %v", err)
		}
		if err := e.TeleportTo(map[uuid.UUID]int{n: 60}); (err != nil) != affected {
			t.Fatalf("affected=%v: %v", affected, err)
		}
	}
}

func TestHallowDaylightOutshinesDarkness(t *testing.T) {
	e, p, n := groundFight(t, 20, Barrier{Spell: srd521.HallowSpell, Effect: srd521.HallowDaylight, Reach: 60, Slot: 5}, true, true)
	e.Zone = &SpellZone{Spell: srd521.DarknessSpell, Slot: 2, Members: []uuid.UUID{n}}
	if got := e.obscurementSeenBy(n, p); got != "" {
		t.Fatalf("a level 2 Darkness hides it: %q", got)
	}
	e.Zone.Slot = 5
	if got := e.obscurementSeenBy(n, p); got != ObscurementHeavy {
		t.Fatalf("a level 5 Darkness is as strong: %q", got)
	}
}
