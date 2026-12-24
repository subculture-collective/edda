package combat

import (
	"encoding/json"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// held has Telekinesis hold creature id, Restrained, at a height.
func held(t *testing.T, e *Encounter, id uuid.UUID, height int) {
	t.Helper()
	cast := uuid.New()
	e.TakeHold(Lift{CastID: cast, On: id}, height)
	a := e.actor(id)
	after, err := a.Conditions.WithInstance(srd521.TelekinesisHold(cast.String(), id.String()))
	if err != nil {
		t.Fatal(err)
	}
	a.Conditions = after
}

func TestACreatureInTheAirIsFartherAway(t *testing.T) {
	for name, tc := range map[string]struct{ ground, height, feet int }{
		"above the player":            {5, 30, 30},
		"as far along the ground":     {30, 30, 30},
		"farther along than it is up": {45, 20, 45},
	} {
		t.Run(name, func(t *testing.T) {
			e, p, n := apart(t, tc.ground)
			e.TakeHold(Lift{On: n, Floats: true}, tc.height)
			if e.DistanceTo(n) != tc.feet || e.GroundTo(n) != tc.ground || e.HeightOf(n) != tc.height || e.HeightOf(p) != 0 {
				t.Fatalf("%d feet away, %d along the ground, %d up", e.DistanceTo(n), e.GroundTo(n), e.HeightOf(n))
			}
			if (e.Space.Melee() == nil) != (tc.feet == 5) {
				t.Fatalf("reach at %d feet: %v", tc.feet, e.Space.Melee())
			}
			// It can't walk there, and neither can the player get at it.
			e.Advance()
			if e.Spend(n, EncounterApproach) == nil || e.Spend(n, EncounterRetreat) == nil {
				t.Fatal("it walked on air")
			}
			raw, err := json.Marshal(e)
			var back Encounter
			if err != nil || json.Unmarshal(raw, &back) != nil || back.DistanceTo(n) != tc.feet || back.HeightOf(n) != tc.height || back.Lift == nil {
				t.Fatalf("stored: %s", raw)
			}
		})
	}
}

func TestWalkingUnderACreatureInTheAir(t *testing.T) {
	e, p, n := apart(t, 15)
	e.TakeHold(Lift{On: n, Floats: true}, 20)
	for i := range 2 {
		if err := e.Spend(p, EncounterApproach); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}
	if e.GroundTo(n) != 5 || e.DistanceTo(n) != 20 || e.Budget.Movement != 20 {
		t.Fatalf("%d along the ground, %d away, %+v", e.GroundTo(n), e.DistanceTo(n), e.Budget)
	}
	if e.Spend(p, EncounterApproach) == nil {
		t.Fatal("the player walked up into the air")
	}
	// Coming down puts it beside the player.
	e.Raise(n, 0)
	if e.DistanceTo(n) != 5 || e.Space.Ground != nil || e.Space.Rise != 0 {
		t.Fatalf("%+v", e.Space)
	}
}

func TestLettingGoOfACreature(t *testing.T) {
	e, _, n := apart(t, 30)
	e.LetGo()
	held(t, e, n, 30)
	if len(e.Falling()) != 0 || !e.actor(n).Has(srd521.ConditionRestrained) {
		t.Fatal("it falls while it is held")
	}
	e.LetGo()
	if got := e.Falling(); len(got) != 1 || got[0] != n || e.actor(n).Has(srd521.ConditionRestrained) || e.HeightOf(n) != 30 || e.Lift != nil {
		t.Fatalf("falling %v, %+v", got, e.actor(n))
	}
	// Levitate sets its creature down.
	e, _, n = apart(t, 30)
	e.TakeHold(Lift{On: n, Floats: true}, 20)
	e.LetGo()
	if len(e.Falling()) != 0 || e.HeightOf(n) != 0 || e.DistanceTo(n) != 30 {
		t.Fatalf("height %d, %d away", e.HeightOf(n), e.DistanceTo(n))
	}
}

func TestLiftingEndsAGrapple(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	a := e.actor(n)
	after, err := a.Conditions.WithInstance(srd521.ConditionInstance{ID: "grapple", Condition: srd521.ConditionGrappled, Source: testSource, Creator: p.String(), Hand: srd521.GrappleHandMain, ReachFeet: 5, EscapeDC: 12})
	if err != nil {
		t.Fatal(err)
	}
	a.Conditions = after
	e.TakeHold(Lift{On: n, Floats: true}, 5)
	if !e.actor(n).Has(srd521.ConditionGrappled) {
		t.Fatal("5 feet up is still in reach")
	}
	e.TakeHold(Lift{On: n, Floats: true}, 10)
	if e.actor(n).Has(srd521.ConditionGrappled) {
		t.Fatal("the player holds on to it 10 feet up")
	}
}

func TestShoveStopsAtTheCreature(t *testing.T) {
	e, _, n := apart(t, 20)
	if got := e.Shove(EncounterApproach, 30); got != 15 || e.DistanceTo(n) != 5 {
		t.Fatalf("pulled %d to %d", got, e.DistanceTo(n))
	}
	if got := e.Shove(EncounterRetreat, 30); got != 30 || e.DistanceTo(n) != 35 {
		t.Fatalf("pushed %d to %d", got, e.DistanceTo(n))
	}
	// A creature that hangs in the air stays as high.
	held(t, e, n, 20)
	if got := e.Shove(EncounterApproach, 30); got != 30 || e.GroundTo(n) != 5 || e.DistanceTo(n) != 20 || e.HeightOf(n) != 20 {
		t.Fatalf("pulled %d to %d along the ground, %d away", got, e.GroundTo(n), e.DistanceTo(n))
	}
	*e.Space.LineOfSight = false
	if got := e.Shove(EncounterRetreat, 30); got != 0 {
		t.Fatalf("pushed %d past something in the way", got)
	}
}

func TestFloatingUpAndDown(t *testing.T) {
	e, p, n := apart(t, 5)
	if e.FloatLeft() != 0 || e.Float(5) == nil {
		t.Fatal("the player rose without Levitate")
	}
	e.TakeHold(Lift{On: p, Floats: true}, 10)
	if e.FloatLeft() != 20 || e.Float(35) == nil || e.Float(10) == nil || e.Float(-5) == nil {
		t.Fatalf("%d feet left", e.FloatLeft())
	}
	if err := e.Float(25); err != nil || e.HeightOf(p) != 25 || e.DistanceTo(n) != 25 || e.Budget.Movement != 15 || e.FloatLeft() != 5 {
		t.Fatalf("%v: %d up, %d away, %+v", err, e.HeightOf(p), e.DistanceTo(n), e.Budget)
	}
	if e.Spend(p, EncounterRetreat) == nil || e.FreeMove(EncounterRetreat, 5, "") == nil {
		t.Fatal("the player walked on air")
	}
	if err := e.Float(20); err != nil || e.FloatLeft() != 0 {
		t.Fatalf("%v with %d left", err, e.FloatLeft())
	}
	e.Advance()
	if e.FloatLeft() != 0 {
		t.Fatal("the player moves on the foe's turn")
	}
	// A foe on the ground can't get at the player.
	if feet, within, err := e.Approach(5); err != nil || within || feet != 0 {
		t.Fatalf("it came %d feet nearer, %t, %v", feet, within, err)
	}
	e.Advance()
	if e.FloatLeft() != 20 {
		t.Fatalf("%d feet left on the next turn", e.FloatLeft())
	}
	after, err := e.Active().Conditions.WithInstance(srd521.ConditionInstance{ID: "web:x", Condition: srd521.ConditionRestrained, Source: srd521.WebSource})
	if err != nil {
		t.Fatal(err)
	}
	if e.Active().Conditions = after; e.FloatLeft() != 0 {
		t.Fatal("a Restrained player has no move to go up with")
	}
}

func TestAlliesCantReachACreatureInTheAir(t *testing.T) {
	e, ally, foes := closingFight(t, 30, 45)
	e.TakeHold(Lift{On: foes[0], Floats: true}, 20)
	if foe, feet := e.Quarry(ally); foe == nil || foe.ID != foes[1] || feet != 35 {
		t.Fatalf("quarry %+v at %d", foe, feet)
	}
	if went := e.CloseIn(true); went.Foe.ID != foes[1] || !went.Beside {
		t.Fatalf("%+v", went)
	}
	// Lifted off the ground, the foe is no longer beside the ally.
	e.LetGo()
	e.TakeHold(Lift{On: foes[1], Floats: true}, 20)
	if e.EngagedFoe(ally) != nil {
		t.Fatalf("still engaged with %+v", e.EngagedFoe(ally))
	}
}

func TestAPreviewsCopyKeepsItsOwnHeights(t *testing.T) {
	e, _, ids := newPack(t)
	copy, err := e.Focused(ids[2])
	if err != nil {
		t.Fatal(err)
	}
	copy.TakeHold(Lift{On: ids[1], Floats: true}, 20)
	copy.Shove(EncounterRetreat, 10)
	if e.DistanceTo(ids[1]) != 20 || e.HeightOf(ids[1]) != 0 || e.Lift != nil || e.DistanceTo(ids[2]) != 30 {
		t.Fatalf("a preview moved the creatures: %d up", e.HeightOf(ids[1]))
	}
}

// skeletonFight has a Skeleton feet away, whose turn it is.
func skeletonFight(t *testing.T, feet int) (*Encounter, uuid.UUID) {
	t.Helper()
	e, _, n := apart(t, feet)
	_, version, err := srd521.FoeRecord(srd521.FoeSkeleton)
	if err != nil {
		t.Fatal(err)
	}
	e.Foe = &srd521.FoeStatBlock{Slug: srd521.FoeSkeleton, Version: version}
	e.Advance()
	return e, n
}

func TestAFoeFetchesItsWeapon(t *testing.T) {
	e, n := skeletonFight(t, 5)
	weapon := e.Wields(n)
	if weapon == nil || weapon.Weapon != "shortsword" || weapon.Label != "Shortsword" || !weapon.Melee || e.Disarmed(n) {
		t.Fatalf("it wields %+v", weapon)
	}
	weapon.Feet = 20
	e.Wrest(n, *weapon)
	if e.Wields(n) != nil || !e.Disarmed(n) || e.FoeAttackNow() != "" {
		t.Fatalf("it still attacks with its %q", e.FoeAttackNow())
	}
	for i := range 4 {
		if !e.Fetches() {
			t.Fatalf("step %d", i)
		}
	}
	if e.Fetches() || e.actor(n).Wrested != nil || e.DistanceTo(n) != 25 || e.Budget.Movement != 10 {
		t.Fatalf("%+v at %d feet", e.actor(n).Wrested, e.DistanceTo(n))
	}
	// From afar it shoots, so that is the weapon to take.
	if weapon := e.Wields(n); weapon == nil || weapon.Weapon != "shortbow" || weapon.Melee {
		t.Fatalf("it wields %+v", weapon)
	}
	e, n = skeletonFight(t, 5)
	e.Wrest(n, Wrested{Weapon: "shortsword", Label: "Shortsword", Melee: true, Feet: 30})
	e.Budget.Movement = 15
	for e.Fetches() {
	}
	if left := e.actor(n).Wrested; left == nil || left.Feet != 15 {
		t.Fatalf("with too little Speed: %+v", left)
	}
	// Claws and teeth are nothing that anybody could take.
	e, n = skeletonFight(t, 5)
	_, version, err := srd521.FoeRecord(srd521.FoeGhoul)
	if err != nil {
		t.Fatal(err)
	}
	if e.Foe = (&srd521.FoeStatBlock{Slug: srd521.FoeGhoul, Version: version}); e.Wields(n) != nil {
		t.Fatalf("a Ghoul wields %+v", e.Wields(n))
	}
}
