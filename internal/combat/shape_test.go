package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func beast(t *testing.T, form string) ShapeFacts {
	t.Helper()
	f, err := srd521.BeastFormRecord(form)
	if err != nil {
		t.Fatal(err)
	}
	own, _, err := srd521.FoeRecord(srd521.FoeSkeleton)
	if err != nil {
		t.Fatal(err)
	}
	block, err := (&srd521.Polymorphed{Form: f.Slug, Revision: f.Revision}).Block(own)
	if err != nil {
		t.Fatal(err)
	}
	return ShapeFacts{Cast: "cast", Foe: block, Speed: f.Monster.Speeds["walk"], Size: f.Monster.Sizes[0]}
}

func TestShapeTakesTheStatBlockAndGivesItBack(t *testing.T) {
	e, n := skeletonFight(t, 5)
	own := e.Foe
	e.TakeShape(n, beast(t, "dire-wolf"))
	a := e.actor(n)
	if e.Foe.Slug != "dire-wolf" || a.Speed != 50 || a.Size != "large" || e.Budget.Movement != 50 || a.Shape.Own.Foe != own || e.FoeAttackNow() != "bite" {
		t.Fatalf("%+v with %+v, attack %q", a, e.Budget, e.FoeAttackNow())
	}
	if facts, _ := e.OwnBlocks(n); facts.Foe != own || facts.Space == nil {
		t.Error("its own stat block isn't kept")
	}
	// Another shape replaces the first; what comes back is still its own.
	e.TakeShape(n, beast(t, "frog"))
	if e.Foe.Slug != "frog" || a.Shape.Own.Foe != own || a.Shape.Own.Speed != 30 {
		t.Errorf("%+v", a.Shape)
	}
	e.LoseShape(n)
	if a.Shape != nil || e.Foe != own || a.Speed != 30 || e.Budget.Movement != 30 {
		t.Errorf("%+v with %d feet left", a, e.Budget.Movement)
	}
	e.LoseShape(n)
	if e.Foe != own {
		t.Error("a second end takes the stat block")
	}
}

// A creature that is an object takes no part: nobody can target it, and a fight in which
// every foe is one can end.
func TestObjectTakesNoPart(t *testing.T) {
	e, _, ids := newPack(t)
	own := e.RosterOf(ids[1])
	e.TakeShape(ids[1], beast(t, "wolf"))
	e.TakeShape(ids[1], ShapeFacts{Cast: "cast", Object: true})
	if !e.ShapeOf(ids[1]).IsObject() || !e.Away(ids[1]) || e.Living(ids[1]) || e.RosterOf(ids[1]) != own || e.AtPeace() {
		t.Fatalf("%+v", e.actor(ids[1]))
	}
	if e.Refocus(); e.npc().ID == ids[1] {
		t.Error("an object keeps the focus while others fight")
	}
	for _, id := range ids {
		e.TakeShape(id, ShapeFacts{Cast: "cast", Object: true})
	}
	if !e.AtPeace() {
		t.Error("objects still fight")
	}
	e.LoseShape(ids[1])
	if e.ShapeOf(ids[1]) != nil || e.Away(ids[1]) || e.AtPeace() || e.RosterOf(ids[1]) != own {
		t.Errorf("%+v", e.actor(ids[1]))
	}
}

// A foe that isn't the focus keeps its facts in its actor.
func TestShapeOfAFoeOutOfFocus(t *testing.T) {
	e, _, ids := newPack(t)
	was := *e.actor(ids[1]).Foe
	saved := e.actor(ids[1]).Foe
	e.TakeShape(ids[1], beast(t, "wolf"))
	if e.Foe != nil || e.RosterOf(ids[1]).Slug != "wolf" || e.DistanceTo(ids[1]) != 20 || saved.Foe != was.Foe {
		t.Fatalf("focus %+v, foe %+v", e.Foe, e.RosterOf(ids[1]))
	}
	if err := e.FocusOn(ids[1]); err != nil || e.Foe.Slug != "wolf" {
		t.Fatalf("%v, %+v", err, e.Foe)
	}
	e.LoseShape(ids[1])
	if e.Foe != nil || e.actor(ids[1]).Shape != nil {
		t.Error("the shape stays")
	}
}

func TestShapeAtTheStart(t *testing.T) {
	b := beast(t, "giant-ape")
	b.Initiative = 5
	start := FoeStart{Actor: EncounterActor{ID: uuid.New(), HP: 9, Speed: 30, Size: "medium", Initiative: 1}, Facts: FoeFacts{Space: foeSpace(30), Bandit: &srd521.BanditProfile{}}}
	start.StartShape(b)
	e, err := NewEncounterWith(EncounterActor{ID: uuid.New(), HP: 12}, []FoeStart{start}, 0, &queueEncounterDice{3, 14})
	if err != nil {
		t.Fatal(err)
	}
	a := e.actor(start.Actor.ID)
	if e.Bandit != nil || e.Foe.Slug != "giant-ape" || a.Initiative != 20 || a.Speed != 40 || a.Size != "huge" {
		t.Fatalf("%+v", a)
	}
	e.LoseShape(a.ID)
	if e.Bandit == nil || e.Foe != nil || a.Speed != 30 || a.Size != "medium" {
		t.Errorf("%+v", a)
	}
}

func TestRefitReplacesTheSheet(t *testing.T) {
	e, p, _ := meleeEncounter(t, 30)
	a := e.actor(p)
	a.Rage, a.Elusive, a.Courage, a.PoisonImmune, a.AttacksPerAction = &srd521.RageState{}, true, true, true, 2
	if err := e.Spend(p, srd521.MartialAttack); err != nil || e.Budget.Attacks != 1 {
		t.Fatalf("%v, %+v", err, e.Budget)
	}
	e.Refit(EncounterActor{ID: p, Speed: 40, Size: "medium", Shape: &Shape{Cast: "cast", Form: "wolf"}})
	if a.Elusive || a.Courage || a.PoisonImmune || a.Rage != nil || a.Shape == nil || e.Budget.Attacks != 0 || e.Budget.Movement != 40 || e.RageEnded == "" {
		t.Errorf("%+v with %+v", a, e.Budget)
	}
	e.Refit(EncounterActor{ID: p, Speed: 30, Elusive: true})
	if !a.Elusive || a.Shape != nil || e.Budget.Movement != 30 {
		t.Errorf("%+v with %+v", a, e.Budget)
	}
}

func TestRunCountsStepsStraightToward(t *testing.T) {
	e, p, n := apart(t, 30)
	step := func(kind string, want int) {
		t.Helper()
		if err := e.Spend(p, kind); err != nil {
			t.Fatal(err)
		}
		if got := e.RunAgainst(n); got != want {
			t.Fatalf("after %s: %d feet, not %d", kind, got, want)
		}
	}
	step(EncounterApproach, 5)
	step(EncounterApproach, 10)
	step(EncounterDash, 10)
	step(EncounterApproach, 15)
	if e.RunAgainst(uuid.New()) != 0 {
		t.Error("the run counts against another creature")
	}
	step(EncounterMove, 0)
	step(EncounterApproach, 5)
	step(EncounterRetreat, 0)
	step(EncounterApproach, 5)
	e.EndRun()
	if e.RunAgainst(n) != 0 {
		t.Error("the run outlasts its attack")
	}
}

func TestOpportunityReachIsTheStatBlocks(t *testing.T) {
	for _, x := range []struct {
		form     string
		feet     int
		provokes bool
	}{{"wolf", 5, true}, {"wolf", 10, false}, {"tyrannosaurus-rex", 5, false}, {"tyrannosaurus-rex", 15, true}, {"giraffe", 10, true}} {
		if _, err := srd521.BeastFormRecord(x.form); err != nil {
			continue
		}
		e, _, n := apart(t, x.feet)
		e.TakeShape(n, beast(t, x.form))
		if got := e.Provoker() != nil; got != x.provokes {
			t.Errorf("%s at %d feet: %v", x.form, x.feet, got)
		}
	}
	// Flyby and Agile provoke nothing.
	for form, flying := range map[string]int{"owl": 5, "deer": 0} {
		e, p, _ := apart(t, 5)
		if e.Provoker() == nil {
			t.Fatal("nobody provokes")
		}
		e.Refit(EncounterActor{ID: p, Speed: 60, WalkBeforeFlight: flying, Shape: &Shape{Form: form}})
		if e.Provoker() != nil {
			t.Errorf("a %s provokes an Opportunity Attack", form)
		}
	}
	e, p, _ := apart(t, 5)
	e.Refit(EncounterActor{ID: p, Speed: 5, Shape: &Shape{Form: "owl"}})
	if e.Provoker() == nil {
		t.Error("an owl on the ground provokes nothing")
	}
}

func TestBesetIsPackTactics(t *testing.T) {
	e, ally, foes := closingFight(t, 5, 5, 30)
	p := e.player().ID
	if !e.Beset(foes[0], p) || e.Beset(p, foes[0]) {
		t.Fatal("two foes beside the player, and no ally beside a foe")
	}
	if went := e.CloseIn(true); !went.Beside {
		t.Fatalf("%+v", went)
	}
	if !e.Beset(p, e.EngagedFoe(ally).ID) {
		t.Error("the ally beside the foe doesn't count for the player")
	}
	// The player beside a foe is what an allied Wolf's Pack Tactics needs.
	if e.Place(foes[0], 5); !e.Beset(ally, foes[0]) {
		t.Error("the player beside the foe doesn't count for the ally")
	}
	e.Place(foes[0], 10)
	if e.Beset(ally, foes[0]) {
		t.Error("the player 10 feet from the foe counts")
	}
	e.Place(foes[0], 5)
	if e.player().Conditions.Incapacitated = true; e.Beset(ally, foes[0]) {
		t.Error("an Incapacitated player counts")
	}
}

// A Beast's hold is one condition for the grapple and one for what it restrains, and the
// second goes with the first.
func TestAFormsGripRestrainsUntilItSlips(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	hold := srd521.ConditionInstance{ID: "form-hold:a", Condition: srd521.ConditionGrappled, Source: "srd-5.2.1:monster/animal/crocodile", Creator: n.String(), Hand: srd521.GrappleHandMain, ReachFeet: 5, EscapeDC: 12}
	if err := e.Grip(p, hold, true); err != nil {
		t.Fatal(err)
	}
	a := e.actor(p)
	if !e.Grips(n, p) || e.Grips(p, n) || !a.Has(srd521.ConditionRestrained) || e.Budget.Movement != 0 {
		t.Fatalf("%+v with %+v", a.Conditions, e.Budget)
	}
	e.Slips(n)
	if e.Grips(n, p) || a.Has(srd521.ConditionRestrained) {
		t.Errorf("the hold stays: %+v", a.Conditions)
	}
	if e.Grip(p, srd521.ConditionInstance{ID: "x", Condition: srd521.ConditionProne}, false) == nil {
		t.Error("a grip that grapples nobody")
	}
}

// The body that took an action is gone, and what was left of the action with it.
func TestReshapedMidTurnLeavesNoAttack(t *testing.T) {
	e, n := skeletonFight(t, 5)
	e.TakeShape(n, beast(t, "wolf"))
	if e.Budget.Reshaped {
		t.Fatal("it has not acted yet")
	}
	e.Budget.Action, e.Budget.Follow = false, "bite"
	if got := e.WithFollow([]string{"claw"}); len(got) != 2 || got[1] != "bite" {
		t.Fatalf("%v", got)
	}
	e.LoseShape(n)
	if !e.Budget.Reshaped || e.Budget.Follow != "" || len(e.WithFollow([]string{"claw"})) != 1 {
		t.Errorf("%+v", e.Budget)
	}
}
