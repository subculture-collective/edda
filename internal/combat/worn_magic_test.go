package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// Boots of Speed that start or stop on the wearer's turn change what is left of its
// movement, and a Cloak of Displacement rests after damage until the next turn.
func TestWear(t *testing.T) {
	e, _, _ := closingFight(t, 30)
	playersTurn(t, e)
	me := e.player().ID
	e.Budget.Movement = 10
	e.Wear(me, srd521.WornMagic{Quick: true})
	if e.Budget.Movement != 40 || e.QuickNote() == "" {
		t.Fatalf("started: %d feet, %q", e.Budget.Movement, e.QuickNote())
	}
	e.Wear(me, srd521.WornMagic{Quick: true})
	if e.Budget.Movement != 40 {
		t.Fatalf("read again: %d feet", e.Budget.Movement)
	}
	e.Budget.Movement = 20
	e.Wear(me, srd521.WornMagic{})
	if e.Budget.Movement != 0 || e.QuickNote() != "" {
		t.Fatalf("stopped: %d feet, %q", e.Budget.Movement, e.QuickNote())
	}
	e.Wear(me, srd521.WornMagic{Displaced: true})
	if !e.player().displaced() {
		t.Fatal("the cloak does nothing")
	}
	e.StopDisplacement(me)
	if e.player().displaced() {
		t.Fatal("the cloak works after damage")
	}
	e.Advance()
	playersTurn(t, e)
	if !e.player().displaced() {
		t.Fatal("the cloak doesn't work again on the next turn")
	}
}

// A condition with an end time ends in a fight as well. One that a record of the fight
// keeps waits for that record.
func TestEndExpired(t *testing.T) {
	e, _, foes := closingFight(t, 30)
	a := e.actor(foes[0])
	give := func(id, condition string, until int) {
		a.Conditions, _ = a.WithInstance(srd521.ConditionInstance{ID: id, Condition: condition, Source: "srd-5.2.1:spells/" + id, Until: until})
	}
	give("old", srd521.ConditionPoisoned, 60)
	give("later", srd521.ConditionBlinded, 66)
	give("kept", srd521.ConditionDeafened, 60)
	give("endless", srd521.ConditionProne, 0)
	e.Timed = append(e.Timed, TimedCondition{HolderID: a.ID, InstanceID: "kept"})
	if gone := e.EndExpired(59); len(gone) != 0 {
		t.Fatalf("too early: %+v", gone)
	}
	gone := e.EndExpired(60)
	if len(gone) != 1 || len(gone[a.ID]) != 1 || gone[a.ID][0].ID != "old" {
		t.Fatalf("ended: %+v", gone)
	}
	if a.Has(srd521.ConditionPoisoned) || !a.Has(srd521.ConditionBlinded) || !a.Has(srd521.ConditionDeafened) {
		t.Fatalf("left: %+v", a.Conditions)
	}
}
