package combat

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// reflexFight is a fight of the Thief T and creatures with these Initiatives, in order.
func reflexFight(thief int, others ...int) (*Encounter, map[string]uuid.UUID) {
	e := &Encounter{ID: uuid.New(), Status: "active", Round: 1}
	ids := map[string]uuid.UUID{}
	add := func(name string, initiative int, player bool) {
		ids[name] = uuid.New()
		e.Actors = append(e.Actors, EncounterActor{ID: ids[name], Name: name, Initiative: initiative, Player: player, HP: 10, Speed: 30, Foe: &FoeFacts{}})
	}
	for i, initiative := range others {
		if ids["T"] == uuid.Nil && initiative <= thief {
			add("T", thief, true)
		}
		add(string(rune('A'+i)), initiative, false)
	}
	if ids["T"] == uuid.Nil {
		add("T", thief, true)
	}
	e.GrantReflexes()
	return e, ids
}

// #1136: the second turn of the first round comes at the Thief's Initiative minus 10,
// before a creature with an equal total, and there is no third.
func TestThiefsReflexesTurnOrder(t *testing.T) {
	for name, tc := range map[string]struct {
		thief  int
		others []int
		want   string
	}{
		"15 and 5":                       {15, []int{20, 12, 6, 3}, "A T B C T D A T B C D A"},
		"an equal total lets it first":   {15, []int{8, 5}, "T A T B T A B T"},
		"right after its own turn":       {15, []int{3}, "T T A T A T"},
		"last in the round":              {8, []int{10, 4}, "A T B T A T B A"},
		"the Thief is last and is again": {5, []int{10}, "A T T A T A"},
	} {
		e, _ := reflexFight(tc.thief, tc.others...)
		var got []byte
		keys, last := map[string]bool{}, 0
		for i := 0; i < len(tc.want); i += 2 {
			got = append(append(got, e.Active().Name...), ' ')
			if key := e.TurnKey(); keys[key] {
				t.Errorf("%s: two turns are %s", name, key)
			} else {
				keys[key] = true
			}
			if n := e.TurnIdentity().Sequence; n != last+1 {
				t.Errorf("%s: turn %d after %d", name, n, last)
			} else {
				last = n
			}
			if second := e.Round == 1 && e.Active().Player && strings.Count(string(got), "T") == 2; second != e.SecondTurn() {
				t.Errorf("%s: turn %d says it is the second: %t", name, last, !second)
			}
			e.Budget.Action = false
			e.Advance()
			if !e.Budget.Action {
				t.Errorf("%s: a turn without its own action", name)
			}
		}
		if s := string(got[:len(got)-1]); s != tc.want {
			t.Errorf("%s: %s, want %s", name, s, tc.want)
		}
		if e.Reflexes != nil {
			t.Errorf("%s: %+v left", name, e.Reflexes)
		}
	}
}

// What lasts until the start or the end of the Thief's next turn ends with the second
// turn, not a round later.
func TestThiefsReflexesAreTheNextTurn(t *testing.T) {
	fight := func() (*Encounter, map[string]uuid.UUID) {
		e, ids := reflexFight(15, 20, 12, 3)
		e.Advance()
		if e.Active().ID != ids["T"] || e.ActsAgain(ids["A"]) || !e.ActsAgain(ids["T"]) {
			t.Fatalf("%s", e.Active().Name)
		}
		return e, ids
	}
	e, ids := fight()
	if round, turn := e.UntilTurnEndOf(ids["T"]); round != 1 || turn != 3 {
		t.Errorf("the end of the next turn is %d-%d", round, turn)
	}
	if round, turn := e.UntilTurnEndOf(ids["B"]); round != 1 || turn != 3 {
		t.Errorf("the end of the next creature's turn is %d-%d", round, turn)
	}
	if round, turn := e.UntilTurnEndOf(ids["A"]); round != 2 || turn != 1 {
		t.Errorf("the end of the turn of the creature before is %d-%d", round, turn)
	}
	e.Advance()
	e.AddShield(ids["T"], "shield")
	e.AddTimed(TimedCondition{HolderID: ids["T"], InstanceID: "x", Source: "y", EndsOn: ids["T"], SkipApplied: true})
	if _, err := e.ScheduleTargetTurnEnd(srd521.DelayedDamage{CastID: "acid", TargetID: ids["T"].String()}); err != nil {
		t.Fatal(err)
	}
	if !e.Shielded(ids["T"]) {
		t.Fatal("no Shield")
	}
	e.Advance()
	if e.ExpireTurnEffects(); !e.SecondTurn() || e.Shielded(ids["T"]) {
		t.Errorf("the Shield outlasts the start of the second turn: %+v", e.TurnEffects)
	}
	if e.EndTimed(); len(e.Timed) != 0 {
		t.Errorf("a condition outlasts the end of the second turn: %+v", e.Timed)
	}
	if round, turn := e.UntilTurnEndOf(ids["T"]); round != 2 || turn != 2 {
		t.Errorf("from the second turn, the end of the next one is %d-%d", round, turn)
	}
	e.Advance()
	if e.Active().ID != ids["C"] || e.Delayed[0].Status != srd521.DelayedDue {
		t.Errorf("%s, %+v", e.Active().Name, e.Delayed)
	}
}
