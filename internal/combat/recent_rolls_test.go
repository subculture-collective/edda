package combat

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// #589: the rolls of the player's last turn and later stay, as long as they weigh on
// somebody.
func TestRecentRollsLastARound(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	wound := func() uuid.UUID { return e.NoteRoll(RecentRoll{By: n, Of: p, What: "Bite", Lost: 3}) }
	if id := e.NoteRoll(RecentRoll{By: p, Of: n, Lost: 3}); id != uuid.Nil || len(e.Rolls) != 0 {
		t.Fatalf("a hit on a foe was kept: %+v", e.Rolls)
	}
	first := wound()
	e.Turn = slices.IndexFunc(e.Actors, func(a EncounterActor) bool { return a.ID == n })
	second := wound()
	if len(e.RollsToRedo()) != 2 || e.RollToRedo(first) == nil || e.RollToRedo(uuid.New()) != nil {
		t.Fatalf("%+v", e.RollsToRedo())
	}
	e.Turn, e.Round = slices.IndexFunc(e.Actors, func(a EncounterActor) bool { return a.ID == p }), e.Round+1
	if len(e.RollsToRedo()) != 2 {
		t.Fatalf("a turn later: %+v", e.RollsToRedo())
	}
	e.Round++
	if len(e.RollsToRedo()) != 0 {
		t.Fatalf("two turns later: %+v", e.RollsToRedo())
	}
	third := wound()
	if len(e.Rolls) != 1 || e.Rolls[0].ID != third || e.Rolls[0].OfName != player(e).Name {
		t.Fatalf("%+v", e.Rolls)
	}
	if shown := e.Public(); len(shown.Rolls) != 0 || len(e.Rolls) != 1 || second == third {
		t.Fatalf("clients see %+v", shown.Rolls)
	}
	changed := e.Rolls[0]
	changed.Lost = 1
	e.ChangeRoll(changed)
	if r := e.RollToRedo(third); r == nil || r.Lost != 1 {
		t.Fatalf("%+v", r)
	}
	e.ForgetRoll(third)
	if len(e.Rolls) != 0 {
		t.Fatalf("%+v", e.Rolls)
	}
}

// A roll without anything left of it isn't offered, and a dead creature only the roll that
// it died of.
func TestRollsToRedoStillWeigh(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	a := player(e)
	poisoned := srd521.ConditionInstance{ID: "sting", Condition: srd521.ConditionPoisoned, Source: "srd-5.2.1:monster/pseudodragon"}
	a.Instances = append(a.Instances, poisoned)
	e.AddTimed(TimedCondition{HolderID: p, InstanceID: poisoned.ID, Source: poisoned.Source, EndsOn: p})
	hit := e.NoteRoll(RecentRoll{By: n, Of: p, Instances: []string{poisoned.ID}, Prone: true})
	e.NoteRoll(RecentRoll{By: n, Of: p, Save: "constitution", Instances: []string{poisoned.ID}, Within: hit})
	if len(e.RollsToRedo()) != 2 {
		t.Fatalf("%+v", e.RollsToRedo())
	}
	if gone := e.DropInstances(p, []string{poisoned.ID}); len(gone) != 1 || len(a.Instances) != 0 || len(e.Timed) != 0 {
		t.Fatalf("%+v, %+v, %+v", gone, a.Instances, e.Timed)
	}
	if len(e.RollsToRedo()) != 0 {
		t.Fatalf("%+v", e.RollsToRedo())
	}
	if a.Prone = true; len(e.RollsToRedo()) != 1 {
		t.Fatalf("%+v", e.RollsToRedo())
	}
	if e.ForgetRoll(hit); len(e.Rolls) != 0 {
		t.Fatalf("the save outlived its hit: %+v", e.Rolls)
	}
	rex := uuid.New()
	e.JoinAlly(EncounterActor{ID: rex, Name: "Rex", HP: 0, MaxHP: 20, Ally: true})
	e.NoteRoll(RecentRoll{By: n, Of: rex, Lost: 8})
	last := e.NoteRoll(RecentRoll{By: n, Of: rex, Lost: 12, Felled: true})
	if rolls := e.RollsToRedo(); len(rolls) != 1 || rolls[0].ID != last {
		t.Fatalf("%+v", rolls)
	}
}
