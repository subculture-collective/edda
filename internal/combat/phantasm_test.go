package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestPhantasm(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	start := func(harm string) *Affliction {
		t.Helper()
		e.StartAffliction(Affliction{CastID: "cast-1", Spell: srd521.PhantasmalForceSpell, CasterID: p, TargetID: n, Concentration: true, Choice: harm, Order: srd521.PhantasmStudied}, srd521.EncounterRoundsPerMinute)
		return e.Phantasm(n)
	}
	if e.Phantasm(n) != nil || e.LeavesPhantasm(n, 30) {
		t.Fatal("there is no phantasm")
	}
	a := start(srd521.PhantasmStands)
	if a == nil || e.Phantasm(p) != nil {
		t.Fatalf("%+v", e.Afflictions)
	}
	// Its order is no command, and it doesn't keep the creature from fighting.
	if order, target := e.TakeOrder(n); order != "" || target != uuid.Nil || a.Order != srd521.PhantasmStudied {
		t.Fatalf("%q at %s", order, target)
	}
	if e.AtPeace() {
		t.Fatal("the creature still fights")
	}
	// The movement of several turns adds up.
	if e.LeavesPhantasm(n, 0) || e.LeavesPhantasm(n, 10) || a.Choice != srd521.PhantasmStands {
		t.Fatalf("10 feet are not enough: %+v", a)
	}
	if !e.LeavesPhantasm(n, 5) || a.Choice != "" || e.LeavesPhantasm(n, 30) {
		t.Fatalf("after 15 feet: %+v", a)
	}
	if a = start(srd521.PhantasmHunts); e.LeavesPhantasm(n, 60) || a.Choice != srd521.PhantasmHunts {
		t.Fatalf("it follows: %+v", a)
	}
	// A creature that flees gets away too.
	a, npcActor(e).Speed = start(srd521.PhantasmStands), 30
	if feet, _ := e.FleeByReaction(n); feet != 30 || a.Choice != "" {
		t.Fatalf("it fled %d feet: %+v", feet, a)
	}
	if ended := e.EndConcentrationAfflictions(""); len(ended) != 1 || e.Phantasm(n) != nil {
		t.Fatalf("%+v", ended)
	}
}
