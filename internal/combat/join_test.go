package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// What waits for a foe's turn still waits for that foe when an ally joins or
// leaves the turn order.
func TestJoiningAllyKeepsLaterTurns(t *testing.T) {
	e, p, ids := newPack(t)
	place := func(id uuid.UUID) int {
		for i, a := range e.Actors {
			if a.ID == id {
				return i
			}
		}
		return -1
	}
	at := place(p)
	last := ids[0]
	turn := place(last)
	e.TurnEffects = []TurnEffect{{ID: "late", TargetID: last, EndsRound: 3, EndsTurn: turn}, {ID: "own", TargetID: p, EndsRound: 3, EndsTurn: at}}
	e.Afflictions = []Affliction{{TargetID: last, EndsRound: 3, EndsTurn: turn}}
	e.Delayed = []srd521.DelayedDamage{{CastID: "arrow", TargetID: last.String(), DueRound: 2, DueTurn: turn}}
	zone := &SpellZone{Spell: srd521.WebSpell, EndsRound: 3, EndsTurn: turn}
	e.Ground = []*SpellZone{zone}
	broom := EncounterActor{ID: uuid.New(), Name: "broom", Ally: true, HP: 10, Speed: 30, Foe: &FoeFacts{Summon: &srd521.Summon{Source: srd521.AnimateObjectsSpell}}}
	e.JoinAlly(broom)
	if e.Actors[at+1].ID != broom.ID || place(last) != turn+1 {
		t.Fatalf("the ally joins right after the player: %+v", e.Actors)
	}
	for name, got := range map[string]int{"effect": e.TurnEffects[0].EndsTurn, "affliction": e.Afflictions[0].EndsTurn, "delayed": e.Delayed[0].DueTurn, "zone": e.Ground[0].EndsTurn} {
		if got != turn+1 {
			t.Errorf("the %s waits for turn %d, want %d", name, got, turn+1)
		}
	}
	if e.TurnEffects[1].EndsTurn != at || zone.EndsTurn != turn {
		t.Errorf("the player's own span or a shared zone changed: %d %d", e.TurnEffects[1].EndsTurn, zone.EndsTurn)
	}
	e.Leave(broom.ID)
	if e.TurnEffects[0].EndsTurn != turn || e.Delayed[0].DueTurn != turn || e.TurnEffects[1].EndsTurn != at {
		t.Errorf("leaving doesn't undo it: %+v %+v", e.TurnEffects, e.Delayed)
	}
}
