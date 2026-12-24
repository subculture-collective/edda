package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestHandGoesWhereItCan(t *testing.T) {
	e, _, n := apart(t, 100)
	if e.HandReaches(n, srd521.HandFist, false) {
		t.Fatal("a hand that isn't there reaches nobody")
	}
	cast := uuid.New()
	if !e.MoveHand(cast, n, srd521.HandFist, false) || e.Hand.At != 90 || e.Hand.gap(100) != 5 {
		t.Fatalf("beside the foe: %+v", e.Hand)
	}
	if e.MoveHand(uuid.New(), n, srd521.HandFist, true) {
		t.Fatal("another spell moves its hand")
	}
	for _, tc := range []struct {
		does     string
		feet, at int
		cast, ok bool
		want     int
	}{
		{srd521.HandFist, 180, 0, true, true, 170},
		{srd521.HandFist, 195, 0, true, false, 0},
		{srd521.HandFist, 70, 5, false, true, 60},
		{srd521.HandFist, 80, 5, false, false, 0},
		{srd521.HandFist, 5, 5, false, true, 5},
		{srd521.HandForce, 30, 80, false, true, 20},
		{srd521.HandForce, 25, 80, false, false, 0},
		{srd521.HandInterpose, 60, 0, true, true, 5},
		{srd521.HandInterpose, 90, 80, false, true, 20},
		{srd521.HandInterpose, 15, 80, false, false, 0},
	} {
		e.Space.DistanceFeet, e.Hand = &tc.feet, &Hand{CastID: cast, By: n, At: tc.at}
		if got := e.HandReaches(n, tc.does, tc.cast); got != tc.ok {
			t.Errorf("%+v: %t", tc, got)
		}
		if tc.ok && (!e.MoveHand(cast, n, tc.does, !tc.cast) || e.Hand.At != tc.want || e.Hand.Round != e.Round) {
			t.Errorf("%+v: %+v", tc, e.Hand)
		}
	}
}

func TestInterposingHandCoversOneLine(t *testing.T) {
	e, p, ids := newPack(t)
	e.to(p)
	far := ids[2]
	if !e.MoveHand(uuid.New(), far, srd521.HandInterpose, false) {
		t.Fatal("the hand can't go there")
	}
	for name, tc := range map[string]struct {
		from, to  uuid.UUID
		has, want string
	}{
		"the foe beyond the hand": {far, p, "none", "half"},
		"another foe":             {ids[1], p, "none", "none"},
		"the foe itself":          {p, far, "none", "none"},
		"better cover stays":      {far, p, "three-quarters", "three-quarters"},
	} {
		if got := e.CoverFrom(tc.from, tc.to, tc.has); got != tc.want {
			t.Errorf("%s: %s", name, got)
		}
	}
	e.Hand.Does = srd521.HandFist
	if e.CoverFrom(far, p, "none") != "none" {
		t.Fatal("a fist gives cover")
	}
	e.Hand.Does, e.Hand.At = srd521.HandInterpose, -5
	if e.CoverFrom(far, p, "none") != "none" {
		t.Fatal("a hand behind the player gives cover")
	}
	var none *Encounter
	if none.CoverFrom(far, p, "half") != "half" {
		t.Fatal("no fight changes the cover")
	}
}

func TestInterposingHandIsDifficultTerrainForAFoe(t *testing.T) {
	for name, tc := range map[string]struct {
		does string
		free bool
		want int
	}{
		"interposing":         {srd521.HandInterpose, false, 15},
		"a fist":              {srd521.HandFist, false, 5},
		"freedom of movement": {srd521.HandInterpose, true, 5},
	} {
		e, _, n := apart(t, 35)
		e.Hand = &Hand{CastID: uuid.New(), By: n, At: 20, Does: tc.does}
		e.npc().FreeMovement = tc.free
		e.Advance()
		// Its space is 20 and 25 feet away: each step into it costs 5 feet more.
		if moved, _, err := e.Approach(5); err != nil || *e.Space.DistanceFeet != tc.want {
			t.Errorf("%s: %d feet to %d, %v", name, moved, *e.Space.DistanceFeet, err)
		}
	}
}

func TestHandStaysWhereItIsWhenThePlayerMoves(t *testing.T) {
	e, p, n := apart(t, 40)
	e.MoveHand(uuid.New(), n, srd521.HandGrasp, false)
	if err := e.Spend(p, EncounterRetreat); err != nil || e.Hand.At != 35 || *e.Space.DistanceFeet != 45 {
		t.Fatalf("away: %+v, %v", e.Hand, err)
	}
	if err := e.Spend(p, EncounterApproach); err != nil || e.Hand.At != 30 {
		t.Fatalf("back: %+v, %v", e.Hand, err)
	}
}

func TestHandHoldsAndLetsGo(t *testing.T) {
	e, p, n := apart(t, 40)
	cast := uuid.New()
	hold := func() {
		t.Helper()
		if !e.MoveHand(cast, n, srd521.HandGrasp, false) {
			t.Fatal("the hand can't go there")
		}
		var err error
		if e.npc().Conditions, err = e.npc().WithInstance(srd521.HandGrapple(cast.String(), n.String(), 15)); err != nil {
			t.Fatal(err)
		}
	}
	other := srd521.ConditionInstance{ID: "vine", Condition: srd521.ConditionGrappled, Source: srd521.SourceID(srd521.EntangleSpell), Creator: p.String(), Hand: srd521.GrappleHandMain, ReachFeet: 5, EscapeDC: 12}
	hold()
	if ended := e.EndGrapples(); len(ended) != 0 || e.HandHolds() != n || actorSpeed(*e.npc()) != 0 {
		t.Fatalf("ended %+v, holds %v", ended, e.HandHolds())
	}
	var err error
	if e.npc().Conditions, err = e.npc().WithInstance(other); err != nil {
		t.Fatal(err)
	}
	e.SetHand(cast)
	if e.HandHolds() != n {
		t.Fatal("the same spell keeps its hold")
	}
	e.SetHand(uuid.Nil)
	if e.Hand != nil || e.HandHolds() != uuid.Nil || !e.npc().HasFrom(srd521.ConditionGrappled, p.String()) {
		t.Fatalf("the spell's end: %+v", e.npc().Instances)
	}
	hold()
	e.MoveHand(cast, n, srd521.HandInterpose, true)
	if e.HandHolds() != uuid.Nil || e.Hand.At != 5 {
		t.Fatalf("another effect: %+v", e.Hand)
	}
	hold()
	if moved := e.MasteryPush(10); moved != 10 || e.HandHolds() != uuid.Nil {
		t.Fatalf("pushed %d feet out of its reach", moved)
	}
}

func TestHandPushesAndGoesAlong(t *testing.T) {
	e, _, n := apart(t, 30)
	e.MoveHand(uuid.New(), n, srd521.HandForce, false)
	if moved := e.HandPushes(20); moved != 20 || *e.Space.DistanceFeet != 50 || e.Hand.At != 40 || e.Hand.gap(50) != 5 {
		t.Fatalf("%d feet, %+v", moved, e.Hand)
	}
}

func TestHandStopsOnlyAFoeWithNobodyInReach(t *testing.T) {
	for feet, want := range map[int]bool{5: false, 40: true} {
		e, _, n := apart(t, feet)
		cast := uuid.New()
		e.MoveHand(cast, n, srd521.HandGrasp, false)
		e.Advance()
		if e.HandStops() {
			t.Fatal("it holds nobody")
		}
		var err error
		if e.npc().Conditions, err = e.npc().WithInstance(srd521.HandGrapple(cast.String(), n.String(), 15)); err != nil {
			t.Fatal(err)
		}
		if got := e.HandStops(); got != want {
			t.Errorf("%d feet: %t", feet, got)
		}
	}
}
