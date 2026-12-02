package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func studiedFacts(t *testing.T, e *Encounter) []string {
	t.Helper()
	facts, _, err := e.PlayerAttack()
	if err != nil {
		t.Fatal(err)
	}
	return facts.Advantage
}

func studiedEncounter(t *testing.T) (*Encounter, uuid.UUID, uuid.UUID) {
	t.Helper()
	e, player, foe := monkEncounter(t, true)
	e.Space = &Space{DistanceFeet: new(int), LineOfSight: new(bool)}
	*e.Space.LineOfSight = true
	return e, player, foe
}

// A miss gives Advantage on the next attack roll against that creature, and
// that roll, hit or miss, spends it.
func TestStudiedAttacksWindowIsSpentByTheNextRoll(t *testing.T) {
	e, _, foe := studiedEncounter(t)
	if len(studiedFacts(t, e)) != 0 {
		t.Fatal("Advantage with no miss")
	}
	e.StudyMiss(foe)
	if got := studiedFacts(t, e); len(got) != 1 || got[0] != srd521.StudiedAdvantage {
		t.Fatalf("after a miss: %v", got)
	}
	// Previewing is read-only: the window is still open.
	if len(studiedFacts(t, e)) != 1 {
		t.Fatal("preview spent the window")
	}
	e.TakeStudied(foe)
	if len(studiedFacts(t, e)) != 0 || e.player().Studied != nil {
		t.Fatal("the window outlived the next roll")
	}
}

// Windows do not stack: a second miss replaces the first, and one roll spends
// the only window.
func TestStudiedAttacksDoNotStack(t *testing.T) {
	e, _, foe := studiedEncounter(t)
	e.StudyMiss(foe)
	e.StudyMiss(foe)
	if got := studiedFacts(t, e); len(got) != 1 {
		t.Fatalf("stacked: %v", got)
	}
	e.TakeStudied(foe)
	if len(studiedFacts(t, e)) != 0 {
		t.Fatal("a second window remained")
	}
}

// Another creature's attack roll leaves the window; an unknown or the
// player's own ID opens none.
func TestStudiedAttacksNameOneCreature(t *testing.T) {
	e, player, foe := studiedEncounter(t)
	e.StudyMiss(uuid.New())
	e.StudyMiss(player)
	if e.player().Studied != nil {
		t.Fatal("window on an unknown creature or the Fighter")
	}
	e.StudyMiss(foe)
	e.TakeStudied(uuid.New())
	if len(studiedFacts(t, e)) != 1 {
		t.Fatal("another creature's roll spent the window")
	}
	// The foe's own attacks never read the player's window.
	e.Status = "ended"
	e.StudyMiss(foe)
}

// The window lasts to the end of the Fighter's next turn: the turn it opened
// on and the foe's turn between do not end it.
func TestStudiedAttacksExpireAtTheEndOfTheNextTurn(t *testing.T) {
	e, _, foe := studiedEncounter(t)
	e.StudyMiss(foe)
	e.Advance() // the Fighter's turn ends: the window stays
	if e.player().Studied == nil {
		t.Fatal("ended at the end of the turn it opened on")
	}
	e.Advance() // the foe's turn ends; the Fighter's next turn begins
	if !e.Active().Player || e.player().Studied == nil || len(studiedFacts(t, e)) != 1 {
		t.Fatalf("not live during the next turn: %+v", e.player().Studied)
	}
	e.Advance() // the end of the Fighter's next turn
	if e.player().Studied != nil {
		t.Fatal("outlived the end of the next turn")
	}
	e.Advance()
	if len(studiedFacts(t, e)) != 0 {
		t.Fatal("Advantage returned")
	}
}

// A miss on the foe's turn (a Reaction) lasts through the Fighter's next turn.
func TestStudiedAttacksOpenedOnAnotherTurn(t *testing.T) {
	e, _, foe := studiedEncounter(t)
	e.Advance() // the foe's turn
	e.StudyMiss(foe)
	e.Advance() // the Fighter's next turn starts; the foe's turn ended
	if e.player().Studied == nil {
		t.Fatal("expired before the Fighter's next turn")
	}
	e.Advance()
	e.Advance()
	if e.player().Studied != nil {
		t.Fatal("outlived the next turn")
	}
}
