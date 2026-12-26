package combat

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// windy puts the foe of a duel feet away from the player, in the Line of a Gust of Wind.
func windy(t *testing.T, feet int) (*Encounter, uuid.UUID, uuid.UUID) {
	t.Helper()
	e, p, n := apart(t, feet)
	e.Zone = &SpellZone{Spell: srd521.GustOfWindSpell, CasterID: p, CastID: uuid.NewString(), Members: []uuid.UUID{n}}
	return e, p, n
}

// Each creature is pushed by its own distance, whoever the player is after.
func TestBlastPushesEachFoe(t *testing.T) {
	e, p, ids := newPack(t)
	copied := *e
	if e.Blast(ids[1], 15) != 15 || e.Blast(ids[0], 10) != 10 || e.Blast(p, 10) != 0 || e.Blast(uuid.New(), 10) != 0 {
		t.Fatal("pushed by another distance")
	}
	if e.DistanceTo(ids[0]) != 15 || e.DistanceTo(ids[1]) != 35 || e.DistanceTo(ids[2]) != 30 || copied.DistanceTo(ids[0]) != 5 {
		t.Fatalf("%d, %d and %d feet away", e.DistanceTo(ids[0]), e.DistanceTo(ids[1]), e.DistanceTo(ids[2]))
	}
}

// Cover stands between the two of them. A dome around both leaves room up to its edge, and
// a cage around the foe alone holds it.
func TestWhatStopsABlast(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(e *Encounter, p, n uuid.UUID)
		feet   int
	}{
		"nothing": {func(*Encounter, uuid.UUID, uuid.UUID) {}, 15},
		"cover":   {func(e *Encounter, _, _ uuid.UUID) { e.Space.Cover = "half" }, 15},
		"a wall between them": {func(e *Encounter, _, n uuid.UUID) {
			e.SetWalls([]Wall{wallOf(srd521.WallOfForceSpell, srd521.WallFlat, false, n)})
		}, 15},
		"a dome around them": {func(e *Encounter, p, n uuid.UUID) {
			e.SetWalls([]Wall{wallOf(srd521.WallOfForceSpell, srd521.WallDome, true, p, n)})
		}, 5},
		"a dome around the foe": {func(e *Encounter, _, n uuid.UUID) {
			e.SetWalls([]Wall{wallOf(srd521.WallOfForceSpell, srd521.WallDome, true, n)})
		}, 0},
	} {
		e, p, n := apart(t, 15)
		tc.change(e, p, n)
		if got := e.Blast(n, 15); got != tc.feet || e.DistanceTo(n) != 15+tc.feet {
			t.Errorf("%s: pushed %d feet to %d", name, got, e.DistanceTo(n))
		}
	}
}

func TestBlastEndsAGrappleAndAnAllysPlaceBesideAFoe(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	addInstance(t, npcActor(e), grapple(p, "g", "main"))
	if e.Blast(n, 10) != 10 || len(npcActor(e).Instances) != 0 {
		t.Fatalf("held from %d feet: %+v", e.DistanceTo(n), npcActor(e).Instances)
	}
	e, ally, foes := closingFight(t, 25, 45)
	if e.CloseIn(false); e.EngagedFoe(ally) == nil {
		t.Fatal("the ally doesn't stand beside a foe")
	}
	if e.Blast(foes[0], 15); e.EngagedFoe(ally) != nil || e.DistanceTo(foes[0]) != 40 {
		t.Fatalf("the ally is still beside the foe %d feet away", e.DistanceTo(foes[0]))
	}
}

// Against the wind every foot costs one more. Away from it and past its end nothing does.
func TestMovingAgainstTheWind(t *testing.T) {
	for name, tc := range map[string]struct {
		feet   int
		kind   string
		change func(*Encounter)
		want   int
	}{
		"closer":                      {30, EncounterApproach, nil, 10},
		"at the end of the Line":      {60, EncounterApproach, nil, 10},
		"away":                        {30, EncounterRetreat, nil, 5},
		"past the end of the Line":    {65, EncounterApproach, nil, 5},
		"outside the Line":            {30, EncounterApproach, func(e *Encounter) { e.Zone.Members = nil }, 5},
		"once the spell has ended":    {30, EncounterApproach, func(e *Encounter) { e.Zone = nil }, 5},
		"in another spell's area":     {30, EncounterApproach, func(e *Encounter) { e.Zone.Spell = srd521.SleetStormSpell }, 10},
		"over Difficult Terrain":      {30, EncounterApproach, func(e *Encounter) { e.ruledStepExtra = 5 }, 15},
		"away over Difficult Terrain": {30, EncounterRetreat, func(e *Encounter) { e.ruledStepExtra = 5 }, 10},
	} {
		e, _, n := windy(t, tc.feet)
		e.Advance()
		if e.Active().ID != n {
			t.Fatal("another creature acts")
		}
		if tc.change != nil {
			tc.change(e)
		}
		if got, err := e.moveCostFor(tc.kind); err != nil || got != tc.want {
			t.Errorf("%s: %d feet, not %d (%v)", name, got, tc.want, err)
		}
	}
}

// An ally that goes to a foe nearer to the player pays for the wind. It doesn't when the
// foe is farther out.
func TestAllyWalksAgainstTheWind(t *testing.T) {
	for _, tc := range []struct{ from, foe, left int }{{35, 25, 20}, {15, 25, 25}} {
		e, ally, _ := closingFight(t, tc.foe)
		e.Place(ally, tc.from)
		e.Zone = &SpellZone{Spell: srd521.GustOfWindSpell, CasterID: e.player().ID, CastID: uuid.NewString(), Members: []uuid.UUID{ally}}
		if went := e.CloseIn(false); !went.Beside || e.Budget.Movement != tc.left {
			t.Errorf("from %d to %d: %+v with %d feet left", tc.from, tc.foe, went, e.Budget.Movement)
		}
	}
}

// A Wind Wall stops a flying creature that is Small or smaller, whoever moves, and one in
// gaseous form.
func TestWindWallStopsSmallFlyers(t *testing.T) {
	stopped := func(err error) bool {
		return err != nil && strings.Contains(err.Error(), "The Wind Wall stands in the way.")
	}
	e, _, sprite := rosterStart(t, srd521.FoeSprite, 30)
	e.actor(sprite).Speed, e.Budget.Movement, e.Walled = 30, 30, []uuid.UUID{sprite}
	if moved, near, err := e.Approach(5); err != nil || moved != 0 || near || e.TakeBarred() != "Wind Wall" {
		t.Fatalf("a sprite flew %d feet through the wall: %v", moved, err)
	}
	if err := e.Spend(sprite, EncounterRetreat); err != nil {
		t.Fatalf("away from the wall: %v", err)
	}
	// Enlarge makes it Small, which changes nothing; on the ground the wind lets it by.
	if e.actor(sprite).Resized = srd521.EnlargeChoice; !stopped(e.Spend(sprite, EncounterApproach)) {
		t.Fatal("a Small sprite flew through the wall")
	}
	e.actor(sprite).Resized = ""
	if e.Walled = nil; e.Spend(sprite, EncounterApproach) != nil {
		t.Fatal("no wall stands there")
	}

	e, p, foe := apart(t, 30)
	e.Walled = []uuid.UUID{foe}
	caster := e.actor(p)
	for name, tc := range map[string]struct {
		change func()
		stops  bool
	}{
		"on foot":           {func() { e.SmallCaster = true }, false},
		"a Small one flies": {func() { e.SmallCaster, caster.WalkBeforeFlight = true, 30 }, true},
		"a Medium one":      {func() { caster.WalkBeforeFlight = 30 }, false},
		"a mist":            {func() { caster.Wards.Mist = "cast" }, true},
		"a cloud":           {func() { caster.Wards.Cloud = "cast" }, true},
	} {
		e.SmallCaster, caster.WalkBeforeFlight, caster.Wards = false, 0, srd521.Wards{}
		tc.change()
		if got := e.windBars(p, p, foe); got != tc.stops {
			t.Errorf("%s: %v", name, got)
		}
	}
	if e.windBars(p, p, p) {
		t.Error("the wall stands between a creature and itself")
	}
}
