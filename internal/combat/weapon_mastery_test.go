package combat

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestVexGivesOneAdvantageUntilTheEndOfThePlayersNextTurn(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	e.Vex(n)
	facts, sources, err := e.PlayerAttack()
	if err != nil || !slices.Contains(facts.Advantage, srd521.VexAdvantage) || !slices.Contains(sources, srd521.MasterySource(srd521.MasteryVex)) {
		t.Fatalf("facts=%+v sources=%v err=%v", facts, sources, err)
	}
	if e.TakeVex(p) || !e.TakeVex(n) || e.TakeVex(n) {
		t.Fatal("Vex not consumed exactly once")
	}
	// Set on the player's turn, it lasts through the player's next turn.
	e.Vex(n)
	e.Advance() // the NPC's turn
	e.Advance() // the player's next turn
	if e.Vexed == nil {
		t.Fatal("Vex ended before the player's next turn")
	}
	e.Advance()
	if e.Vexed != nil {
		t.Fatal("Vex outlived the end of the player's next turn")
	}
}

func TestSlowTakesTenFeetOnceUntilThePlayersNextTurn(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	e.MasterySlow(n, p)
	e.MasterySlow(n, p)
	e.Advance()
	if e.Active().ID != n || e.Budget.Movement != 20 {
		t.Fatalf("NPC movement=%d", e.Budget.Movement)
	}
	e.Advance()
	for _, a := range e.Actors {
		if a.MasterySlowedBy == p {
			t.Fatal("Slow outlasted the start of the player's next turn")
		}
	}
}

func TestMasteryPushStopsAtABlockedPath(t *testing.T) {
	e, _, _ := meleeEncounter(t, 30)
	if moved := e.MasteryPush(srd521.PushFeet); moved != 10 || *e.Space.DistanceFeet != 15 {
		t.Fatalf("moved=%d distance=%d", moved, *e.Space.DistanceFeet)
	}
	// Half cover is no unobstructed path.
	e.Space.Cover = "half"
	if moved := e.MasteryPush(srd521.PushFeet); moved != 0 || *e.Space.DistanceFeet != 15 {
		t.Fatalf("blocked push moved %d", moved)
	}
}

func TestPlayerWeaponAttackAddsRangeAndHeavy(t *testing.T) {
	e, _, _ := meleeEncounter(t, 30)
	bow, _ := srd521.LookupWeapon("shortbow")
	facts, _, err := e.PlayerWeaponAttack(bow, "heavy")
	if err != nil || !slices.Equal(facts.Disadvantage, []string{"heavy", srd521.CloseRangeDisadvantage}) {
		t.Fatalf("facts=%+v err=%v", facts, err)
	}
	distance := 15
	e.Space.DistanceFeet = &distance
	mace, _ := srd521.LookupWeapon("mace")
	if _, _, err := e.PlayerWeaponAttack(mace); err == nil {
		t.Fatal("mace reached 15 feet")
	}
}

func TestVexSurvivesAPreviewOfACopy(t *testing.T) {
	e, _, n := meleeEncounter(t, 30)
	e.Vex(n)
	copy := *e
	copy.Advance()
	if e.Vexed.PlayerTurnsLeft != 2 {
		t.Fatal("advancing a copy changed the Vex")
	}
}
