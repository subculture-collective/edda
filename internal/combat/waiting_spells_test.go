package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// A conjured spirit holds one creature. Freed on its own turn, the creature can
// move again.
func TestSpiritHoldsOneCreature(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	if e.Seized() != uuid.Nil {
		t.Fatal("held by no spell")
	}
	e.Zone = &SpellZone{CastID: "one", Spell: srd521.ConjureElementalSpell, CasterID: p}
	if e.Seized() != uuid.Nil {
		t.Fatal("the spirit starts with somebody")
	}
	foe, web := e.actor(n), srd521.ConditionInstance{ID: "web:x", Condition: srd521.ConditionRestrained, Source: srd521.WebSource}
	foe.Instances = append(foe.Instances, web)
	if e.Seized() != uuid.Nil {
		t.Fatal("a web counts as the spirit")
	}
	foe.Instances = append(foe.Instances, e.Zone.Grip())
	if e.Seized() != n {
		t.Fatal("the spirit lost its creature")
	}
	e.Unhand(n)
	if e.Seized() != uuid.Nil || !foe.Has(srd521.ConditionRestrained) {
		t.Fatal("the web let go too")
	}
	e.EndSourceFor(n, srd521.WebSource)

	caster := e.actor(p)
	caster.Instances = append(caster.Instances, e.Zone.Grip())
	turnOf(e, p)
	e.StopIfPinned()
	if e.Budget.Movement != 0 {
		t.Fatalf("held, it can move %d feet", e.Budget.Movement)
	}
	e.Unhand(p)
	if e.Budget.Movement != 30 || e.Seized() != uuid.Nil {
		t.Fatalf("free, it can move %d feet", e.Budget.Movement)
	}
	foe.Instances, foe.HP = append(foe.Instances, e.Zone.Grip()), 0
	if e.Seized() != uuid.Nil {
		t.Fatal("the spirit holds a corpse")
	}
}
