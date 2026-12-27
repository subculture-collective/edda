package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// #1552: a hurled creature is away and Incapacitated until the end of the Warlock's next turn,
// not of its own, and comes back to the space it left.
func TestHurledCreatureReturnsAfterTheWarlocksNextTurn(t *testing.T) {
	e, _, foes := closingFight(t, 5, 40)
	playersTurn(t, e)
	warlock, gone := e.player().ID, foes[0]
	instance := srd521.ConditionInstance{ID: "hurl", Condition: srd521.ConditionIncapacitated, Source: srd521.HurlThroughHellSource}
	conditions, err := e.actor(gone).WithInstance(instance)
	if err != nil {
		t.Fatal(err)
	}
	e.actor(gone).Conditions = conditions
	e.Hurl(gone, warlock, instance)
	if !e.Hurled(gone) || !e.Away(gone) || e.Away(foes[1]) {
		t.Fatal("the creature isn't away")
	}
	turns := 0
	for ; turns < 20 && e.Hurled(gone); turns++ {
		ending, again := e.Active().ID, turns > 0
		e.EndTimed()
		if !e.Hurled(gone) {
			if ending != warlock || !again {
				t.Fatalf("it came back at the end of the wrong turn: %v, %d", ending == warlock, turns)
			}
			break
		}
		e.Advance()
	}
	if a := e.actor(gone); e.Away(gone) || a.IsIncapacitated() || e.DistanceTo(gone) != 5 {
		t.Fatalf("after the Warlock's next turn: %+v, %d feet", a.Conditions, e.DistanceTo(gone))
	}
}
