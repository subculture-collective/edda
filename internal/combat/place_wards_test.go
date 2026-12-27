package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// holdInWard has a Symbol's effect hold target, and returns the ID of the hold.
func holdInWard(t *testing.T, e *Encounter, target uuid.UUID, choice string) (cast uuid.UUID, instance string) {
	t.Helper()
	symbol, _ := srd521.StorySpellByID(srd521.SymbolSpell)
	strike, ok := symbol.Strike(choice, 7, srd521.HeldSpell{}, "")
	if !ok {
		t.Fatalf("no %s", choice)
	}
	cast = uuid.New()
	held := strike.Instance(cast, "", 0)
	e.actor(target).Prone = choice == srd521.SymbolSleep
	addInstance(t, e.actor(target), held)
	a := Affliction{CastID: cast.String(), Spell: srd521.SymbolSpell, TargetID: target, InstanceID: held.ID, Source: held.Source}
	if strike.Away {
		a.Order = srd521.WardAway
	}
	e.StartAffliction(a, 10)
	return cast, held.ID
}

// A foe that a Symbol frightens runs from it on every turn.
func TestWardAwayOrderStays(t *testing.T) {
	e, _, n := meleeEncounter(t, 30)
	holdInWard(t, e, n, srd521.SymbolFear)
	for range 2 {
		if order, _ := e.TakeOrder(n); order != srd521.WardAway {
			t.Fatalf("order %q", order)
		}
	}
}

// The record of a ward's hold goes with its condition, whatever ended that.
func TestDropLooseWards(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	_, fear := holdInWard(t, e, n, srd521.SymbolFear)
	cast, sleep := holdInWard(t, e, p, srd521.SymbolSleep)
	e.DropLooseWards()
	if e.WardOn(n, fear) == nil || e.WardOn(p, sleep) == nil || e.WardOn(n, sleep) != nil {
		t.Fatalf("afflictions %+v", e.Afflictions)
	}
	if !e.WakePlayer() || player(e).Has(srd521.ConditionUnconscious) || e.WardOn(p, sleep) != nil || e.WardOn(n, fear) == nil {
		t.Fatalf("woken player %+v, afflictions %+v", player(e).Conditions, e.Afflictions)
	}
	if e.EndAffliction(p, cast.String()) != nil {
		t.Fatal("the hold ended twice")
	}
	var none *Encounter
	none.DropLooseWards()
	if none.WardOn(n, fear) != nil {
		t.Fatal("a ward holds in no fight")
	}
}

// A player whom a Symbol put to sleep sleeps the time out when the fight ends and
// nobody is there to wake them.
func TestSettleStungEndsASymbol(t *testing.T) {
	e, _, _ := meleeEncounter(t, 30)
	symbol, _ := srd521.StorySpellByID(srd521.SymbolSpell)
	strike, _ := symbol.Strike(srd521.SymbolSleep, 7, srd521.HeldSpell{}, "")
	player(e).Prone = true
	addInstance(t, player(e), strike.Instance(uuid.New(), "", 900))
	e.Status = "completed"
	if until, woken := e.SettleStung(); until != 900 || woken || player(e).Has(srd521.ConditionUnconscious) {
		t.Fatalf("until %d, woken %v, %+v", until, woken, player(e).Conditions)
	}
}

// A ward holds a creature by a record of its own or by what a stored spell does on the
// creature's turns, and by nothing once that has ended.
func TestWardGrips(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	cast, instance := holdInWard(t, e, n, srd521.SymbolFear)
	if a := e.WardOn(n, instance); a == nil || a.CastID != cast.String() || !e.WardGrips(n, instance) || e.WardGrips(p, instance) {
		t.Fatalf("held by %+v", a)
	}
	slow := srd521.WardInstanceID(uuid.New(), "")
	e.AddTurnEffect(TurnEffect{ID: srd521.WardCastID(slow), Kind: TurnEffectSlow, Spell: srd521.SlowSpell, CasterID: p, TargetID: n}, 10)
	if e.WardOn(n, slow) != nil || !e.WardGrips(n, slow) || e.WardGrips(p, slow) {
		t.Fatalf("Slow: %+v", e.TurnEffects)
	}
	e.EndTurnEffect(srd521.WardCastID(slow), n)
	e.Afflictions = nil
	if e.WardGrips(n, slow) || e.WardGrips(n, instance) || (*Encounter)(nil).WardGrips(n, slow) {
		t.Fatal("still held")
	}
}
