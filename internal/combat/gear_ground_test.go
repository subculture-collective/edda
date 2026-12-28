package combat

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// treadTo follows a creature along the line and returns what it came into.
func treadTo(e *Encounter, mover uuid.UUID, from, to int, forced bool) []Tread {
	e.treads(mover, mover, from, to, forced)
	return e.TakeTreads()
}

func TestLaidGearLiesInTheWay(t *testing.T) {
	e, hound, foes := closingFight(t, 30, 30)
	e.LayGear("trap", "hunting-trap")
	e.LayGear("bearings", "ball-bearings")
	// The nearest square is in front of the player, and Ball Bearings cover two.
	if g := e.LaidGearOf("bearings"); !g.covers(5) || !g.covers(10) || g.covers(15) || g.covers(0) {
		t.Fatalf("covers: %+v", g)
	}
	if got := treadTo(e, foes[0], 30, 15, false); len(got) != 0 {
		t.Fatalf("still on the way: %+v", got)
	}
	if got := treadTo(e, foes[0], 15, 5, false); !slices.Equal(got, []Tread{{foes[0], "trap"}, {foes[0], "bearings"}}) {
		t.Fatalf("a foe comes through: %+v", got)
	}
	// Companions know where it lies, unless something moves them, and the air is free.
	if got := treadTo(e, hound, 15, 5, false); len(got) != 0 {
		t.Fatalf("the companion steps around it: %+v", got)
	}
	if got := treadTo(e, hound, 15, 5, true); len(got) != 2 {
		t.Fatalf("the companion is pushed: %+v", got)
	}
	e.actor(foes[1]).Height = 10
	if got := treadTo(e, foes[1], 15, 5, false); len(got) != 0 {
		t.Fatalf("a flyer: %+v", got)
	}

	// It strikes a creature once a turn, and a trap that snapped shut does nothing.
	trap := e.LaidGearOf("trap")
	if !e.Strikes(trap, foes[0]) || e.Strikes(trap, foes[0]) || !e.Strikes(trap, foes[1]) {
		t.Fatal("once a turn for each creature")
	}
	e.Advance()
	if !e.Strikes(trap, foes[0]) {
		t.Fatal("another turn")
	}
	trap.Spent = true
	if got := treadTo(e, foes[0], 15, 5, false); !slices.Equal(got, []Tread{{foes[0], "bearings"}}) {
		t.Fatalf("a spent trap: %+v", got)
	}
	e.TakeGear("trap")
	if e.LaidGearOf("trap") != nil || len(e.Laid) != 1 {
		t.Fatalf("taken: %+v", e.Laid)
	}
}

func TestLaidGearStaysWhereItIs(t *testing.T) {
	e, _, foes := closingFight(t, 30)
	e.LayGear("caltrops", "caltrops")
	player := e.player().ID
	// The player goes 10 feet back, so its gear is 15 feet away now.
	e.treads(player, foes[0], 30, 40, false)
	if g := e.LaidGearOf("caltrops"); g.At != 15 || len(e.TakeTreads()) != 0 {
		t.Fatalf("after a retreat: %+v", g)
	}
	e.treads(player, foes[0], 40, 20, true)
	if got := e.TakeTreads(); !slices.Equal(got, []Tread{{player, "caltrops"}}) {
		t.Fatalf("pushed through its own Caltrops: %+v", got)
	}
	e.shiftGear(-10)
	if g := e.LaidGearOf("caltrops"); g.At != -15 {
		t.Fatalf("after a teleport: %+v", g)
	}
}

func TestPouredOilBurnsForTwoRounds(t *testing.T) {
	e, _, foes := closingFight(t, 30)
	e.LayGear("oil", "oil")
	oil := e.LaidGearOf("oil")
	if oil.live() || oil.Burns() || len(treadTo(e, foes[0], 15, 5, false)) != 0 {
		t.Fatal("unlit Oil hurts nobody")
	}
	playersTurn(t, e)
	oil = e.LaidGearOf("oil")
	oil.LitRound, oil.LitBy = e.Round, e.player().ID
	if !oil.live() || len(treadTo(e, foes[0], 15, 5, false)) != 1 {
		t.Fatal("it burns")
	}
	for round := range srd521.BurningOilRounds + 1 {
		if e.BurnedOut(*oil) != (round == srd521.BurningOilRounds) {
			t.Fatalf("%d rounds later: %t", round, e.BurnedOut(*oil))
		}
		e.Advance()
		playersTurn(t, e)
	}
}

func TestAnchorAndChain(t *testing.T) {
	e, _, foes := closingFight(t, 30)
	player := e.player().ID
	if a, err := e.tethered(player, 30, 60); a != nil || err != nil {
		t.Fatalf("no anchor: %+v, %v", a, err)
	}
	e.Anchor = &Anchor{Feet: 20}
	if a, err := e.tethered(player, 30, 35); err != nil || a.Feet != 25 {
		t.Fatalf("within reach of the anchor: %+v, %v", a, err)
	}
	if _, err := e.tethered(player, 30, 40); err == nil {
		t.Fatal("beyond the anchor")
	}
	if a, err := e.tethered(foes[0], 30, 60); err != nil || a.Feet != 20 {
		t.Fatalf("the anchor holds only the player: %+v, %v", a, err)
	}

	hold, _ := srd521.GearHoldOf("hunting-trap")
	foe := e.actor(foes[0])
	next, err := foe.WithInstance(hold.Instance("trap"))
	if err != nil {
		t.Fatal(err)
	}
	foe.Conditions = next
	if e.chained(foes[0]) == nil || e.chained(player) != nil {
		t.Fatal("the chain holds the foe only")
	}
	e.FreeOfGear(foes[0], "trap")
	if e.chained(foes[0]) != nil {
		t.Fatal("free again")
	}
}
