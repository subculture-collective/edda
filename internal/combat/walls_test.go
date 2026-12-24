package combat

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func wallLabel(spell string) string {
	s, _ := srd521.LastingSpellByID(spell)
	return s.Label
}

func wallOf(spell, choice string, around bool, shut ...uuid.UUID) Wall {
	return Wall{CastID: uuid.New(), Spell: spell, Label: wallLabel(spell), Choice: choice, Around: around, Shut: shut, DC: 15, Slot: 6}
}

// at puts the foe of a duel at a distance.
func at(e *Encounter, feet int) { e.Space.DistanceFeet = &feet }

// A wall gives those behind it what it leaves of them, and takes it back when it is
// gone or broken.
func TestWallsPartTheFight(t *testing.T) {
	for _, tc := range []struct {
		spell, choice string
		around        bool
		cover         string
		sight, sees   bool
	}{
		{srd521.WallOfForceSpell, srd521.WallFlat, false, "total", true, true},
		{srd521.ForcecageSpell, srd521.CageBars, true, "half", true, true},
		{srd521.ForcecageSpell, srd521.CageBox, true, "total", true, true},
		{srd521.WallOfStoneSpell, srd521.StoneThick, false, "total", false, false},
		{srd521.WallOfIceSpell, srd521.WallDome, true, "total", false, false},
		{srd521.ResilientSphereSpell, "", true, "total", true, true},
	} {
		e, p, n := meleeEncounter(t, 30)
		wall := wallOf(tc.spell, tc.choice, tc.around, n)
		e.SetWalls([]Wall{wall})
		if e.Space.Cover != tc.cover || *e.Space.LineOfSight != tc.sight || !e.Parted(p, n) {
			t.Errorf("%s %s: cover=%s sight=%v", tc.spell, tc.choice, e.Space.Cover, *e.Space.LineOfSight)
		}
		if sees, known := e.Sees(p.String(), n.String()); !known || sees != tc.sees {
			t.Errorf("%s %s: sees=%v known=%v", tc.spell, tc.choice, sees, known)
		}
		if err := e.Space.Melee(); err == nil || !strings.Contains(err.Error(), wall.Label+" stands in the way") {
			t.Errorf("%s %s: melee through it: %v", tc.spell, tc.choice, err)
		}
		// The same again changes nothing, and without the wall all is as before.
		e.SetWalls([]Wall{wall})
		e.SetWalls(nil)
		if e.Space.Cover != "none" || !*e.Space.LineOfSight || e.Space.Behind != nil || e.Space.Melee() != nil {
			t.Errorf("%s %s: something is left of it: %+v", tc.spell, tc.choice, e.Space)
		}
		wall.Open = true
		if e.SetWalls([]Wall{wall}); e.Space.Behind != nil || e.Parted(p, n) || e.Enclosing(n) != nil {
			t.Errorf("%s %s: a broken wall still parts them", tc.spell, tc.choice)
		}
	}
}

// Everybody on one side of a wall has nothing between them.
func TestWallsLeaveOneSideAlone(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	e.SetWalls([]Wall{wallOf(srd521.WallOfForceSpell, srd521.WallDome, true, p, n)})
	if e.Parted(p, n) || e.Space.Behind != nil || e.Space.Melee() != nil || e.Enclosing(p) == nil {
		t.Fatalf("shut in together: %+v", e.Space)
	}
	// Inside, they have 20 feet to move across.
	at(e, 15)
	if err := e.Spend(p, EncounterRetreat); err != nil || *e.Space.DistanceFeet != 20 {
		t.Fatalf("retreat to 20 feet: %v", err)
	}
	if err := e.Spend(p, EncounterRetreat); err == nil || !strings.Contains(err.Error(), "leaves you no more room") {
		t.Fatalf("retreat through the dome: %v", err)
	}
	if err := e.Spend(p, EncounterApproach); err != nil {
		t.Fatalf("approach inside: %v", err)
	}
}

// Nobody gets out of a wall that closes around them on foot, and nobody outside
// gets nearer than it reaches.
func TestWallsStopWhoMoves(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	at(e, 25)
	e.SetWalls([]Wall{wallOf(srd521.ForcecageSpell, srd521.CageBars, true, n)})
	for want := 20; want >= 10; want -= 5 {
		if err := e.Spend(p, EncounterApproach); err != nil || *e.Space.DistanceFeet != want {
			t.Fatalf("approach to %d feet: %v", want, err)
		}
	}
	if err := e.Spend(p, EncounterApproach); err == nil || !strings.Contains(err.Error(), "Forcecage stands in the way") {
		t.Fatalf("approach through the bars: %v", err)
	}
	e, p, _ = meleeEncounter(t, 30)
	at(e, 25)
	e.SetWalls([]Wall{wallOf(srd521.ForcecageSpell, srd521.CageBars, true, p)})
	for _, kind := range []string{EncounterApproach, EncounterRetreat} {
		if err := e.Spend(p, kind); err == nil || !strings.Contains(err.Error(), "Forcecage holds you") {
			t.Fatalf("%s out of the cage: %v", kind, err)
		}
	}
	if e.CageAround() == nil || e.Spend(p, EncounterMove) != nil {
		t.Fatal("the cage has no room to move in")
	}
	e, p, n = meleeEncounter(t, 30)
	at(e, 25)
	e.SetWalls([]Wall{wallOf(srd521.WallOfStoneSpell, srd521.StoneThick, false, n)})
	if err := e.Spend(p, EncounterApproach); err == nil || !strings.Contains(err.Error(), "Wall of Stone stands in the way") {
		t.Fatalf("approach through a flat wall: %v", err)
	}
	if err := e.Spend(p, EncounterRetreat); err != nil {
		t.Fatalf("retreat from a flat wall: %v", err)
	}
}

// A creature in a Resilient Sphere stays where it is until it takes an action to
// roll it, and then goes half as far.
func TestRollSphere(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	if err := e.RollSphere(p); err == nil {
		t.Fatal("rolled a sphere that isn't there")
	}
	e.SetWalls([]Wall{wallOf(srd521.ResilientSphereSpell, "", true, p)})
	if err := e.Spend(p, EncounterMove); err == nil || !strings.Contains(err.Error(), "Take an action to roll it") {
		t.Fatalf("walked in a sphere: %v", err)
	}
	if err := e.TeleportTo(map[uuid.UUID]int{n: 30}); err == nil || !strings.Contains(err.Error(), "no teleport either") {
		t.Fatalf("teleported out of a sphere: %v", err)
	}
	if err := e.RollSphere(p); err != nil || e.Budget.Action || e.Budget.Movement != 15 || !e.Budget.Rolled {
		t.Fatalf("roll: %+v %v", e.Budget, err)
	}
	if err := e.RollSphere(p); err == nil {
		t.Fatal("rolled it without an action")
	}
	if err := e.Spend(p, EncounterRetreat); err != nil || *e.Space.DistanceFeet != 10 {
		t.Fatalf("roll away: %v", err)
	}
	e.Advance()
	e.Advance()
	if e.Active().ID != p || e.Budget.Rolled || e.Budget.Movement != 30 {
		t.Fatalf("the next turn: %+v", e.Budget)
	}
}

// Who goes through the place where a Wall of Ice broke is on its other side, and
// the engine hears of it once.
func TestCrossABrokenWall(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	at(e, 20)
	wall := wallOf(srd521.WallOfIceSpell, srd521.WallFlat, false, n)
	wall.Open = true
	e.SetWalls([]Wall{wall})
	if err := e.Spend(p, EncounterApproach); err != nil {
		t.Fatal(err)
	}
	if got := e.TakeCrossings(); !slices.Equal(got, []Crossing{{Creature: p, Wall: wall.CastID}}) || !slices.Contains(e.Walls[0].Shut, p) {
		t.Fatalf("crossings=%v walls=%+v", got, e.Walls)
	}
	if err := e.Spend(p, EncounterApproach); err != nil || len(e.TakeCrossings()) != 0 {
		t.Fatalf("crossed it again: %v", err)
	}
}

// A creature gets out of the way of a wall with its Reaction.
func TestStepAside(t *testing.T) {
	if e, p, _ := meleeEncounter(t, 30); !e.StepAside(p) || !player(e).ReactionSpent || e.StepAside(p) {
		t.Fatal("a Reaction is good for one step aside")
	}
	e, p, n := meleeEncounter(t, 30)
	addInstance(t, npcActor(e), grapple(p, "g", "main"))
	if e.StepAside(n) {
		t.Fatal("a creature that is held stepped aside")
	}
}

// A grapple doesn't hold through a wall.
func TestWallEndsAGrapple(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	addInstance(t, npcActor(e), grapple(p, "g", "main"))
	e.SetWalls([]Wall{wallOf(srd521.WallOfForceSpell, srd521.WallFlat, false, n)})
	if len(npcActor(e).Instances) != 0 {
		t.Fatalf("held through the wall: %+v", npcActor(e).Instances)
	}
}
