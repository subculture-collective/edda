package combat

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// meleeEncounter starts a player-first encounter at 5 feet with clear sight.
func meleeEncounter(t *testing.T, speed int) (*Encounter, uuid.UUID, uuid.UUID) {
	t.Helper()
	p, n := uuid.New(), uuid.New()
	e, err := NewEncounter(EncounterActor{ID: p, HP: 12, MaxHP: 12, Speed: speed}, EncounterActor{ID: n, HP: 20, MaxHP: 20}, 0, fixedEncounterDice(9))
	if err != nil || e.Active().ID != p {
		t.Fatalf("start=%+v err=%v", e, err)
	}
	distance, sight := 5, true
	e.Space = &Space{DistanceFeet: &distance, LineOfSight: &sight, Cover: "none"}
	return e, p, n
}

func player(e *Encounter) *EncounterActor {
	for i := range e.Actors {
		if e.Actors[i].Player {
			return &e.Actors[i]
		}
	}
	return nil
}

func TestDashAddsCurrentSpeedForThisTurnOnly(t *testing.T) {
	e, p, _ := meleeEncounter(t, 15)
	if err := e.Spend(p, EncounterDash); err != nil || e.Budget.Movement != 30 || e.Budget.Action {
		t.Fatalf("Speed 15 Dash: budget=%+v err=%v", e.Budget, err)
	}
	e.Advance()
	e.Advance()
	if e.Active().ID != p || e.Budget.Movement != 15 {
		t.Fatalf("Dash carried into the next turn: %+v", e.Budget)
	}
}

func TestDodgeGivesVisibleAttacksDisadvantageUntilNextTurn(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	if err := e.Spend(p, EncounterDodge); err != nil || e.Budget.Action || !player(e).Dodging {
		t.Fatalf("dodge: %+v err=%v", e.Budget, err)
	}
	if err := e.Spend(p, EncounterDodge); err == nil {
		t.Fatal("second Dodge without an action accepted")
	}
	e.Advance()
	if e.Active().ID != n || !player(e).Dodging {
		t.Fatal("Dodge ended before the player's next turn")
	}
	incoming, err := e.IncomingAttack()
	if err != nil || !slices.Contains(incoming.Disadvantage, DodgeDisadvantage) {
		t.Fatalf("visible attack: %+v err=%v", incoming, err)
	}
	if got := e.NPCAttackDisadvantage(); !slices.Equal(got, []string{DodgeDisadvantage}) {
		t.Fatalf("preview=%v", got)
	}
	for name, change := range map[string]func(*Encounter){
		"unseen attacker":  func(e *Encounter) { sight := false; e.Space.LineOfSight = &sight },
		"unresolved sight": func(e *Encounter) { e.Space.LineOfSight = nil },
		"incapacitated":    func(e *Encounter) { player(e).Incapacitated = true },
		"speed 0":          func(e *Encounter) { player(e).Unconscious, player(e).Prone = true, true },
	} {
		copy := *e
		copy.Actors = append([]EncounterActor(nil), e.Actors...)
		space := *e.Space
		copy.Space = &space
		change(&copy)
		incoming, _ := copy.IncomingAttack()
		if slices.Contains(incoming.Disadvantage, DodgeDisadvantage) {
			t.Fatalf("%s: Dodge still applied", name)
		}
	}
	e.Advance()
	if e.Active().ID != p || player(e).Dodging {
		t.Fatal("Dodge outlasted the start of the player's next turn")
	}
	incoming, _ = e.IncomingAttack()
	if slices.Contains(incoming.Disadvantage, DodgeDisadvantage) {
		t.Fatal("expired Dodge applied")
	}
}

func TestIncapacitatedPlayerCannotDodge(t *testing.T) {
	e, p, _ := meleeEncounter(t, 30)
	player(e).Incapacitated = true
	if err := e.Spend(p, EncounterDodge); err == nil {
		t.Fatal("Incapacitated Dodge accepted")
	}
}

func TestSapIsConsumedOnceAndExpiresAtThePlayersTurn(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	e.Sap(n)
	if e.TakeSap(p) != "" {
		t.Fatal("Sap applied to another creature")
	}
	e.Advance()
	if got := e.NPCAttackDisadvantage(); !slices.Equal(got, []string{srd521.SapDisadvantage}) {
		t.Fatalf("preview=%v", got)
	}
	if e.TakeSap(n) != srd521.SapDisadvantage || e.TakeSap(n) != "" {
		t.Fatal("Sap not consumed exactly once")
	}
	e.Sap(n)
	e.Advance()
	if e.Active().ID != p || e.Sapped != nil {
		t.Fatal("Sap outlasted the start of the player's next turn")
	}
}

func TestViciousMockeryIsConsumedOnceAndEndsWithTheCreaturesTurn(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	e.Mock(n)
	e.Mock(n)
	if len(e.Mocked) != 1 || e.TakeMock(p) != "" {
		t.Fatalf("mocked=%v", e.Mocked)
	}
	e.Advance()
	if got := e.NPCAttackDisadvantage(); !slices.Equal(got, []string{srd521.ViciousMockeryDisadvantage}) {
		t.Fatalf("preview=%v", got)
	}
	if e.TakeMock(n) != srd521.ViciousMockeryDisadvantage || e.TakeMock(n) != "" {
		t.Fatal("Vicious Mockery not consumed exactly once")
	}
	// A mocked creature that never attacks loses it when its turn ends.
	e.Mock(n)
	e.Advance()
	if e.Active().ID != p || len(e.Mocked) != 0 {
		t.Fatalf("Vicious Mockery outlasted the creature's turn: %v", e.Mocked)
	}
}
