package game

import (
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"github.com/google/uuid"
	"testing"
)

func TestGazeExactOwnTurnDeadline(t *testing.T) {
	caster, other := uuid.New(), uuid.New()
	e := &combat.Encounter{ID: uuid.New(), Status: "active", Round: 2, Turn: 1, Actors: []combat.EncounterActor{{ID: other}, {ID: caster}, {ID: uuid.New()}}}
	l := GazeLink{ID: uuid.New(), Latest: uuid.New(), Encounter: e.ID, Caster: caster, Recipient: other, EndRound: 2, EndTurn: 1}
	if !l.Live(e, caster) || l.Live(e, other) {
		t.Fatal("exact owner turn")
	}
	e.Turn = 2
	if l.Live(e, caster) {
		t.Fatal("past end of owned next turn")
	}
	e.Turn = 0
	e.Round = 3
	if l.Live(e, caster) {
		t.Fatal("later round")
	}
}
