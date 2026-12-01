package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestPersistentRageEndsOnlyWhenUnconscious(t *testing.T) {
	e, _, _ := meleeEncounter(t, 30)
	e.StartRage(&srd521.RageState{ID: "a", StartRound: 1, Round: 1, Persistent: true})
	// Unextended turns don't end it.
	for range 6 {
		e.Advance()
	}
	if e.PlayerRage() == nil {
		t.Fatal("ended without extension")
	}
	player(e).Incapacitated = true
	e.CheckRage()
	if e.PlayerRage() == nil {
		t.Fatal("ended on Incapacitated")
	}
	player(e).Unconscious = true
	e.CheckRage()
	if e.PlayerRage() != nil || e.RageEnded != "you have the Unconscious condition" {
		t.Fatalf("unconscious: %q", e.RageEnded)
	}
	// It still ends after 10 minutes.
	e, _, _ = meleeEncounter(t, 30)
	e.Round = 100
	e.StartRage(&srd521.RageState{ID: "a", StartRound: 1, Round: 1, Persistent: true})
	e.Advance()
	if e.PlayerRage() != nil || e.RageEnded != "it reached 10 minutes" {
		t.Fatalf("ten minutes: %q", e.RageEnded)
	}
}

func TestHamstringBlowReplacesAndEndsAtTheBarbariansTurn(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	e.Hamstring(n, p)
	e.Hamstring(n, p)
	if got := actorSpeed(*e.actor(n)); got != 15 {
		t.Fatalf("speed %d, want 15: two Hamstring Blows don't add up", got)
	}
	// The NPC's turn starts with the reduced Speed.
	e.Advance()
	if e.Budget.Movement != 15 {
		t.Fatalf("npc movement %d", e.Budget.Movement)
	}
	// The player's next turn starts: it ends.
	e.Advance()
	if e.actor(n).HamstrungBy != uuid.Nil || actorSpeed(*e.actor(n)) != 30 {
		t.Fatal("lasted into the player's turn")
	}
	// A Ray of Frost's slow is a separate effect and stays.
	e.Slow(n, n, 10)
	e.Hamstring(n, p)
	if got := actorSpeed(*e.actor(n)); got != 5 {
		t.Fatalf("with a slow: %d", got)
	}
}

func TestForcefulPushAndFreeMoves(t *testing.T) {
	e, _, _ := meleeEncounter(t, 30)
	if err := e.ForcefulPush(srd521.ForcefulBlowFeet); err != nil || *e.Space.DistanceFeet != 20 {
		t.Fatalf("push: %v", err)
	}
	// Follow: at most half Speed, toward the target, spending no movement.
	if err := e.FreeMove(EncounterApproach, 20, "Forceful Blow's follow"); err == nil || *e.Space.DistanceFeet != 20 {
		t.Fatal("followed past half Speed")
	}
	if err := e.FreeMove(EncounterApproach, 15, "Forceful Blow's follow"); err != nil || *e.Space.DistanceFeet != 5 || e.Budget.Movement != 30 {
		t.Fatalf("follow: %v %+v", err, e.Budget)
	}
	// Tactical Shift may move away.
	if err := e.FreeMove(EncounterRetreat, 10, "Tactical Shift"); err != nil || *e.Space.DistanceFeet != 15 {
		t.Fatalf("shift away: %v", err)
	}
	// A path with cover is not clear: nothing moves.
	e.Space.Cover = "half"
	if err := e.ForcefulPush(srd521.ForcefulBlowFeet); err == nil || *e.Space.DistanceFeet != 15 {
		t.Fatal("pushed along a blocked path")
	}
	if err := e.FreeMove(EncounterRetreat, 5, "Tactical Shift"); err == nil {
		t.Fatal("shifted along a blocked path")
	}
	// Only the player moves on its own turn.
	e.Space.Cover = "none"
	e.Advance()
	if err := e.FreeMove(EncounterApproach, 5, "Tactical Shift"); err == nil {
		t.Fatal("moved on the NPC's turn")
	}
}
