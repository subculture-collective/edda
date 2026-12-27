package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// One foe and one ally: the dice give the player 10, the foe 6 and the ally
// 15, so the ally acts first, then the player, then the foe.
func TestAllyJoinsTakesTurnsAndIsNeverAFoe(t *testing.T) {
	p, foe, ally := uuid.New(), uuid.New(), uuid.New()
	dice := queueEncounterDice{9, 5, 14}
	e, err := NewEncounterWith(EncounterActor{ID: p, Name: "Mira", HP: 12}, []FoeStart{
		{Actor: EncounterActor{ID: foe, Name: "Wolf", HP: 10}, Facts: FoeFacts{Space: foeSpace(20, ally)}},
		{Actor: EncounterActor{ID: ally, Name: "Hound", HP: 8, Ally: true}, Facts: FoeFacts{Space: foeSpace(10)}},
	}, 0, &dice)
	if err != nil {
		t.Fatal(err)
	}
	if !e.Multi() || len(e.Foes()) != 1 || len(e.Allies()) != 1 || e.Active().ID != ally || e.Focus != foe {
		t.Fatalf("start: %+v", e.Actors)
	}
	if e.Living(ally) || !e.IsAlly(ally) || e.IsFoe(ally) || !e.IsFoe(foe) || e.FocusOn(ally) == nil {
		t.Fatal("the ally is treated as a foe")
	}
	if e.EngagedFoe(ally) == nil || e.EngagedAlly(foe) == nil || !e.AllyNear(foe) {
		t.Fatal("engagement")
	}
	// An Incapacitated ally gives no Sneak Attack route.
	e.actor(ally).Incapacitated = true
	if e.AllyNear(foe) {
		t.Fatal("incapacitated ally counts")
	}
	e.actor(ally).Incapacitated = false
	// A fallen ally does not end the encounter; a fallen foe does.
	e.SetHP(ally, 0)
	if e.Status != "active" || e.EngagedAlly(foe) != nil {
		t.Fatalf("ally down: %s", e.Status)
	}
	e.SetHP(foe, 0)
	if e.Status != "completed" {
		t.Fatalf("foe down: %s", e.Status)
	}
	if _, err := NewEncounterWith(EncounterActor{ID: p}, []FoeStart{{Actor: EncounterActor{ID: ally, Ally: true}}}, 0, &dice); err == nil {
		t.Fatal("an encounter with only an ally started")
	}
}

func TestSunderingBlowOncePerRollAndExpiry(t *testing.T) {
	e, p, ids := newPack(t)
	ally := uuid.New()
	e.Actors = append(e.Actors, EncounterActor{ID: ally, Name: "Hound", HP: 5, Ally: true})
	e.Sunder(ids[0], p)
	if e.TakeSundering(ids[0], p) != 0 {
		t.Fatal("the Barbarian's own attack used its Sundering Blow")
	}
	if e.TakeSundering(ids[0], ally) != SunderingBonus || e.TakeSundering(ids[0], ally) != 0 {
		t.Fatal("Sundering Blow is one bonus, spent by the next roll")
	}
	// It ends when the Barbarian's next turn starts.
	e.Sunder(ids[0], p)
	for !e.Active().Player || e.Round == 1 {
		e.Advance()
	}
	if e.TakeSundering(ids[0], ally) != 0 {
		t.Fatal("Sundering Blow outlasted the Barbarian's next turn start")
	}
}

func TestAnAllyIsAwareOfThePlayerBySightOrHearing(t *testing.T) {
	e, ally, _ := closingFight(t, 5, 30)
	for _, x := range []struct {
		conditions []string
		aware      bool
	}{{nil, true}, {[]string{"blinded"}, true}, {[]string{"deafened"}, true}, {[]string{"blinded", "deafened"}, false}, {[]string{"unconscious"}, false}} {
		a := e.actor(ally)
		a.Conditions = srd521.Conditions{}
		for _, c := range x.conditions {
			a.Conditions.Instances = append(a.Conditions.Instances, srd521.ConditionInstance{ID: c, Condition: c, Source: srd521.StormSource})
		}
		if e.AwareOfPlayer(ally) != x.aware {
			t.Errorf("%v: %v", x.conditions, !x.aware)
		}
	}
	if e.AwareOfPlayer(uuid.New()) {
		t.Error("a stranger to the fight is aware of the player")
	}
}
