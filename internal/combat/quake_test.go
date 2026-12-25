package combat

import (
	"encoding/json"
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// swallowed has a pack's first foe, whose Speed is 30, on its turn at the bottom of a
// fissure of this depth.
func swallowed(t *testing.T, depth int) (*Encounter, uuid.UUID, [3]uuid.UUID) {
	t.Helper()
	e, p, ids := newPack(t)
	for i := range e.Actors {
		e.Actors[i].Speed = 30
	}
	e.Swallow(ids[0], depth)
	e.to(ids[0])
	return e, p, ids
}

func TestAFissureTakesACreatureOutOfReach(t *testing.T) {
	e, p, ids := newPack(t)
	e.to(p)
	if err := e.FocusOn(ids[0]); err != nil {
		t.Fatal(err)
	}
	addInstance(t, e.actor(p), grapple(ids[0], "g", "main"))
	e.Swallow(ids[0], 40)
	if !e.Swallowed(ids[0]) || !e.Away(ids[0]) || e.Swallowed(ids[1]) || e.actor(p).Has(srd521.ConditionGrappled) {
		t.Fatalf("%+v", e.actor(ids[0]))
	}
	raw, err := json.Marshal(e)
	var back Encounter
	if err != nil || json.Unmarshal(raw, &back) != nil || !back.Swallowed(ids[0]) || back.actor(ids[0]).Depth != 40 {
		t.Fatalf("stored: %s", raw)
	}
	// Nothing happens to one that no fissure opens under.
	e.Swallow(ids[1], 0)
	e.Swallow(uuid.New(), 40)
	if e.Swallowed(ids[1]) {
		t.Fatal("a fissure of no depth took it")
	}
}

func TestClimbingOutOfAFissure(t *testing.T) {
	for name, tc := range map[string]struct {
		depth, feet, left, movement int
		change                      func(*Encounter, *EncounterActor)
		spent, action               bool
	}{
		// Each foot of a climb costs 2.
		"a shallow one":     {depth: 10, feet: 10, movement: 10, action: true},
		"with its action":   {depth: 30, feet: 30, movement: 0, spent: true},
		"a deep one":        {depth: 100, feet: 30, left: 70, spent: true},
		"after standing up": {depth: 20, feet: 20, movement: 5, spent: true, change: func(_ *Encounter, a *EncounterActor) { a.FallProne() }},
		"one that is held":  {depth: 10, left: 10, spent: true, action: true, change: func(_ *Encounter, a *EncounterActor) { a.Instances = append(a.Instances, srd521.Rubble("cast")) }},
	} {
		t.Run(name, func(t *testing.T) {
			e, _, ids := swallowed(t, tc.depth)
			a := e.actor(ids[0])
			if tc.change != nil {
				tc.change(e, a)
			}
			feet, spent := e.ClimbOut()
			if a = e.actor(ids[0]); feet != tc.feet || spent != tc.spent || a.Depth != tc.left || e.Budget.Action != tc.action || tc.left == 0 && e.Budget.Movement != tc.movement {
				t.Fatalf("climbed %d, spent %t, %d left, budget %+v", feet, spent, a.Depth, e.Budget)
			}
			if e.Away(ids[0]) != (tc.left > 0) || e.DistanceTo(ids[0]) != 5 {
				t.Fatalf("away %t, %d feet from the player", e.Away(ids[0]), e.DistanceTo(ids[0]))
			}
		})
	}
	e, _, ids := swallowed(t, 10)
	e.Advance()
	if feet, spent := e.ClimbOut(); feet != 0 || spent || e.actor(ids[0]).Depth != 10 {
		t.Fatal("a creature that isn't in it climbs")
	}
}

func TestAFlierLeavesAFissureFaster(t *testing.T) {
	e, _, foe := rosterStart(t, srd521.FoeImp, 5)
	e.actor(foe).Speed = 20
	e.Budget.Movement = 20
	e.Swallow(foe, 20)
	if feet, spent := e.ClimbOut(); feet != 20 || spent || !e.Budget.Action || e.Budget.Movement != 0 {
		t.Fatalf("%d feet, spent %t, %+v", feet, spent, e.Budget)
	}
}

func TestWhoStandsOnShakingGround(t *testing.T) {
	e, p, ids := newPack(t)
	for name, tc := range map[string]struct {
		change func(*EncounterActor)
		want   bool
	}{
		"it stands there":           {func(*EncounterActor) {}, true},
		"it is up in the air":       {func(a *EncounterActor) { a.Height = 10 }, false},
		"it is down in a fissure":   {func(a *EncounterActor) { a.Depth = 10 }, true},
		"it is in a demiplane":      {func(a *EncounterActor) { a.Banished = "maze" }, false},
		"it is dead in the fissure": {func(a *EncounterActor) { a.Depth, a.HP = 10, 0 }, false},
		"it is dead where it stood": {func(a *EncounterActor) { a.HP = 0 }, false},
	} {
		before := *e.actor(ids[1])
		tc.change(e.actor(ids[1]))
		if got := e.Shaken(ids[1]); got != tc.want {
			t.Errorf("%s: shaken %t", name, got)
		}
		*e.actor(ids[1]) = before
	}
	e.actor(p).HP = 0
	if !e.Shaken(p) || e.Shaken(uuid.New()) {
		t.Error("a character at 0 Hit Points still lies on the ground")
	}
}

// A foe that a fall or a tremor threw down stands up as its turn starts, like one that an
// attack knocked down.
func TestAFoeStandsUpAfterAFall(t *testing.T) {
	e, _, ids := newPack(t)
	for i := range e.Actors {
		e.Actors[i].Speed = 30
	}
	addInstance(t, e.actor(ids[2]), srd521.ConditionInstance{ID: "fall:x", Condition: srd521.ConditionProne, Source: srd521.SourceID(srd521.EarthquakeSpell)})
	for e.Active().ID != ids[2] {
		e.Advance()
	}
	if e.Active().IsProne() || e.Budget.Movement != 15 || !slices.Equal(e.NPCStood(), []string{"C"}) {
		t.Fatalf("%+v with %+v", e.Active().Conditions, e.Budget)
	}
}

func TestBuriedInRubble(t *testing.T) {
	e, _, ids := swallowed(t, 0)
	if e.Trapped() != nil {
		t.Fatal("nothing fell on it")
	}
	a := e.actor(ids[0])
	addInstance(t, a, srd521.ConditionInstance{ID: "web:x", Condition: srd521.ConditionRestrained, Source: srd521.WebSource})
	if e.Trapped() != nil {
		t.Fatal("webs aren't rubble")
	}
	addInstance(t, a, srd521.Rubble("cast"))
	if held := e.Trapped(); held == nil || held.ID != "rubble:cast" {
		t.Fatalf("%+v", held)
	}
	e.Escape("rubble:cast")
	if e.Trapped() != nil || !e.Active().Has(srd521.ConditionRestrained) {
		t.Fatal("only the rubble lets go")
	}
	addInstance(t, a, srd521.Rubble("cast"))
	e.EndSpellConditions()
	if a.Has(srd521.ConditionRestrained) {
		t.Fatal("the rubble holds it after the fight")
	}
}
