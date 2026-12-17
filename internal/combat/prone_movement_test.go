package combat

import (
	"reflect"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestProneMovement(t *testing.T) {
	p, n := uuid.New(), uuid.New()
	newTurn := func(speed int) *Encounter {
		e, err := NewEncounter(EncounterActor{ID: p, HP: 12, MaxHP: 12, Speed: speed}, EncounterActor{ID: n, HP: 20, MaxHP: 20}, 0, fixedEncounterDice(9))
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	for speed, cost := range map[int]int{30: 15, 25: 12, 5: 2} {
		e := newTurn(speed)
		before := e.Budget
		if e.Spend(n, EncounterDropProne) == nil {
			t.Fatal("offturn")
		}
		if err := e.Spend(p, EncounterDropProne); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(before, e.Budget) || !e.Active().Has(srd521.ConditionProne) || e.Active().Prone || e.Spend(p, EncounterDropProne) == nil {
			t.Fatal("drop", speed, before, e.Budget, e.Active().Conditions)
		}
		a := e.Active()
		a.Instances = append(a.Instances, srd521.ConditionInstance{ID: "second", Condition: "prone", Source: "srd-5.2.1:second"}, srd521.ConditionInstance{ID: "other", Condition: "poisoned", Source: "srd-5.2.1:other"})
		if e.StandCost() != cost || e.Spend(p, EncounterStand) != nil || a.IsProne() || !a.Has("poisoned") || e.Budget.Movement != speed-cost {
			t.Fatal("righting", speed, e.Budget)
		}
	}
	for _, instance := range []srd521.ConditionInstance{
		{ID: "web", Condition: "restrained", Source: "srd-5.2.1:web"},
		{ID: "grab", Condition: "grappled", Source: "srd-5.2.1:grab", Creator: n.String(), Hand: "main", ReachFeet: 5, EscapeDC: 12},
	} {
		for _, speed := range []int{30, 40} {
			e := newTurn(speed)
			a := e.Active()
			held, err := a.WithInstance(instance)
			if err != nil {
				t.Fatal(err)
			}
			a.Conditions = held
			if e.Spend(p, EncounterDropProne) == nil {
				t.Fatal("dropped at zero")
			}
			a.Prone = true
			if e.Spend(p, EncounterStand) == nil || !a.Has(instance.Condition) || !a.Prone {
				t.Fatal("stood at zero")
			}
			a.Conditions, _ = a.Without(func(i srd521.ConditionInstance) bool { return i.ID == instance.ID })
			if e.Spend(p, EncounterStand) != nil || e.Budget.Movement != speed/2 {
				t.Fatal("release")
			}
		}
	}
	slowed := newTurn(40)
	slowed.Active().MasterySlowedBy = n
	if slowed.Spend(p, EncounterDropProne) != nil || slowed.StandCost() != 15 {
		t.Fatal("current reduced Speed")
	}
	short := newTurn(30)
	if short.Spend(p, EncounterDropProne) != nil || short.Spend(p, EncounterMove) != nil || short.Spend(p, EncounterMove) != nil {
		t.Fatal("two crawls")
	}
	short.Hail = &SpellHail{CasterID: n, Members: []uuid.UUID{p}}
	if short.Budget.Movement != 10 || short.Spend(p, EncounterMove) == nil || short.Spend(p, EncounterStand) == nil || short.Budget.Movement != 10 || !short.Active().IsProne() {
		t.Fatal("overspent movement")
	}
	e := newTurn(30)
	if e.Spend(p, EncounterDropProne) != nil || e.Spend(p, EncounterMove) != nil || e.Budget.Movement != 20 {
		t.Fatal("crawl")
	}
	e.Hail = &SpellHail{CasterID: n, Members: []uuid.UUID{p}}
	if e.Spend(p, EncounterMove) != nil || e.Budget.Movement != 5 || e.Spend(p, EncounterMove) == nil || e.Spend(p, EncounterStand) == nil || !e.Active().IsProne() {
		t.Fatal("difficult terrain")
	}
}

func TestProneWalkingSpeedAndAttacks(t *testing.T) {
	p, n := uuid.New(), uuid.New()
	e, err := NewEncounter(EncounterActor{ID: p, HP: 12, MaxHP: 12, Speed: 60, WalkBeforeFlight: 30}, EncounterActor{ID: n, HP: 20, MaxHP: 20}, 0, fixedEncounterDice(9))
	if err != nil {
		t.Fatal(err)
	}
	if e.Spend(p, EncounterDropProne) != nil || e.StandCost() != 15 {
		t.Fatal("used Fly Speed")
	}
	facts := func(within bool) srd521.AttackFacts {
		f, err := srd521.ConditionAttack(srd521.Combatant{ID: n.String()}, srd521.Combatant{ID: p.String(), Conditions: e.Active().Conditions}, within, nil)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	if len(facts(true).Advantage) != 1 || len(facts(false).Disadvantage) != 1 {
		t.Fatal("Prone attacks")
	}
	if e.Spend(p, EncounterStand) != nil || len(facts(true).Advantage) != 0 || e.Spend(p, EncounterMove) == nil {
		t.Fatal("special speed after righting")
	}
}
