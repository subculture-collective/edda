package combat

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// layered is a fight whose creatures are feet apart with a Prismatic Wall in it. The
// player cast it.
func layered(t *testing.T, feet int, choice string, shut func(p, n uuid.UUID) []uuid.UUID) (*Encounter, uuid.UUID, uuid.UUID) {
	t.Helper()
	e, p, n := apart(t, feet)
	wall := wallOf(srd521.PrismaticWallSpell, choice, choice == srd521.WallGlobe, shut(p, n)...)
	wall.Free = []uuid.UUID{p}
	e.SetWalls([]Wall{wall})
	return e, p, n
}

func foeBehind(_, n uuid.UUID) []uuid.UUID { return []uuid.UUID{n} }
func casterIn(p, _ uuid.UUID) []uuid.UUID  { return []uuid.UUID{p} }

func turnOf(e *Encounter, id uuid.UUID) {
	for e.Active().ID != id {
		e.Advance()
	}
}

// The light hides who is behind it, and shuts nobody in.
func TestPrismaticWallStandsBeforeTheFoe(t *testing.T) {
	e, p, n := layered(t, 20, srd521.WallFlat, foeBehind)
	if m := e.Walls[0].Middle; m == nil || *m != 15 {
		t.Fatalf("middle=%v", m)
	}
	if e.Space.Cover != "total" || *e.Space.LineOfSight || e.Space.Behind == nil || !e.Space.Behind.Layers || !e.Parted(p, n) {
		t.Fatalf("the wall is between them: %+v", e.Space)
	}
	for _, x := range []struct{ at, from int }{{20, 5}, {15, 0}, {10, 0}, {0, 10}, {35, 20}, {40, 25}} {
		if got := e.Walls[0].from(x.at); got != x.from {
			t.Errorf("at %d: %d feet from the wall, want %d", x.at, got, x.from)
		}
	}
	if e.Glaring(n) == nil || e.Glaring(p) != nil {
		t.Fatal("it blinds the foe beside it and not its caster")
	}
	// It stands where it stood when the fight reads it again.
	at(e, 60)
	again := e.Walls[0]
	again.Middle = nil
	if e.SetWalls([]Wall{again}); *e.Walls[0].Middle != 15 || e.Glaring(n) != nil {
		t.Fatalf("middle=%v", *e.Walls[0].Middle)
	}
	if e.LayersFrom(n) != 45 || e.LayersFrom(p) != 10 {
		t.Fatalf("from it: %d and %d", e.LayersFrom(n), e.LayersFrom(p))
	}
}

func TestPrismaticWallLetsItsCasterThrough(t *testing.T) {
	e, p, n := layered(t, 20, srd521.WallFlat, foeBehind)
	turnOf(e, p)
	for range 3 {
		if err := e.Spend(p, EncounterApproach); err != nil {
			t.Fatal(err)
		}
	}
	if e.Space.Behind != nil || !slices.Contains(e.Walls[0].Shut, p) || *e.Space.DistanceFeet != 5 {
		t.Fatalf("middle=%d distance=%d shut=%v", *e.Walls[0].Middle, *e.Space.DistanceFeet, e.Walls[0].Shut)
	}
	if got := e.TakeCrossings(); e.Parted(p, n) || len(got) != 1 || got[0].Creature != p || got[0].Near {
		t.Fatalf("crossings=%+v parted=%v", got, e.Parted(p, n))
	}
	if err := e.Spend(p, EncounterRetreat); err != nil || !e.Parted(p, n) || e.Space.Cover != "total" {
		t.Fatalf("and back: %v %+v", err, e.Space)
	}
}

func TestPrismaticWallStopsWhoKnowsBetter(t *testing.T) {
	e, _, n := layered(t, 20, srd521.WallFlat, foeBehind)
	turnOf(e, n)
	if e.WalksThrough() {
		t.Fatal("the foe knows better")
	}
	if closed, _, err := e.Approach(5); err != nil || closed != 5 || len(e.TakeCrossings()) != 0 {
		t.Fatalf("closed=%d err=%v", closed, err)
	}
	if err := e.Spend(n, EncounterApproach); err == nil || !strings.Contains(err.Error(), "Prismatic Wall stands in the way") {
		t.Fatalf("err=%v", err)
	}
	// One that the wall never harms walks through.
	e.Walls[0].Free = append(e.Walls[0].Free, n)
	if !e.WalksThrough() {
		t.Fatal("the wall doesn't harm it")
	}
	if closed, _, err := e.Approach(5); err != nil || closed != 10 || e.Space.Behind != nil {
		t.Fatalf("closed=%d err=%v", closed, err)
	}
}

func TestMindlessCreaturesWalkIntoTheLight(t *testing.T) {
	e, p, n := layered(t, 30, srd521.WallFlat, foeBehind)
	e.Beast = beastProfile(t, "wolf-v1", "bite", "medium")
	turnOf(e, n)
	if !e.WalksThrough() {
		t.Fatal("a wolf doesn't know better")
	}
	for range 2 {
		if err := e.Spend(n, EncounterApproach); err != nil {
			t.Fatal(err)
		}
	}
	if e.Parted(p, n) || e.Space.Behind != nil {
		t.Fatalf("%+v", e.Space)
	}
	if got := e.TakeCrossings(); len(got) != 1 || got[0].Creature != n || got[0].Near {
		t.Fatalf("crossings=%+v", got)
	}
}

// A creature that is pushed into the light goes through it, whatever it knows.
func TestPrismaticWallTakesWhoIsPushed(t *testing.T) {
	e, p, n := apart(t, 5)
	wall := wallOf(srd521.PrismaticWallSpell, srd521.WallFlat, false)
	ten := 10
	wall.Free, wall.Middle = []uuid.UUID{p}, &ten
	e.Walls = []Wall{wall}
	turnOf(e, p)
	if err := e.ForcefulPush(10); err != nil || !e.Parted(p, n) || e.Space.Behind == nil {
		t.Fatalf("err=%v %+v", err, e.Space)
	}
	if got := e.TakeCrossings(); len(got) != 1 || got[0].Creature != n {
		t.Fatalf("crossings=%+v", got)
	}
}

func TestPrismaticGlobeAroundItsCaster(t *testing.T) {
	e, p, n := layered(t, 45, srd521.WallGlobe, casterIn)
	wall := e.Walls[0]
	if *wall.Middle != 0 || e.Enclosing(p) != nil || !e.Parted(p, n) || e.Glaring(n) != nil {
		t.Fatalf("%+v", wall)
	}
	for _, x := range []struct{ at, from int }{{0, 15}, {15, 0}, {20, 0}, {45, 25}} {
		if got := wall.from(x.at); got != x.from {
			t.Errorf("at %d: %d feet from the globe, want %d", x.at, got, x.from)
		}
	}
	turnOf(e, n)
	// It stops at the light, and its way there takes it near.
	closed, near, err := e.Approach(5)
	if err != nil || near || closed != 25 {
		t.Fatalf("closed=%d err=%v", closed, err)
	}
	if got := e.TakeCrossings(); len(got) != 1 || !got[0].Near || e.Glaring(n) == nil {
		t.Fatalf("crossings=%+v", got)
	}
	// Its caster walks out of the globe on the other side.
	turnOf(e, p)
	for range 4 {
		if err := e.Spend(p, EncounterRetreat); err != nil {
			t.Fatal(err)
		}
	}
	if slices.Contains(e.Walls[0].Shut, p) || *e.Walls[0].Middle != 20 {
		t.Fatalf("%+v", e.Walls[0])
	}
}

// Nobody can say where a wall is that has everybody on one side.
func TestPrismaticWallWithNobodyBehindIt(t *testing.T) {
	e, p, n := layered(t, 20, srd521.WallFlat, func(_, _ uuid.UUID) []uuid.UUID { return nil })
	if e.Walls[0].Middle != nil || e.Glaring(n) != nil || e.Parted(p, n) || e.LayersFrom(n) != 80 {
		t.Fatalf("%+v", e.Walls[0])
	}
}

func TestTeleportPastThePrismaticWall(t *testing.T) {
	e, p, n := layered(t, 40, srd521.WallFlat, foeBehind)
	turnOf(e, p)
	if err := e.Teleport(5); err != nil || e.Parted(p, n) || e.Space.Behind != nil {
		t.Fatalf("err=%v %+v", err, e.Space)
	}
	if got := e.TakeCrossings(); len(got) != 1 || got[0].Creature != p {
		t.Fatalf("crossings=%+v", got)
	}
}
