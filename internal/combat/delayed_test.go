package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func delayedEncounter(turn int) (*Encounter, uuid.UUID, uuid.UUID) {
	player, foe := uuid.New(), uuid.New()
	actors := []EncounterActor{{ID: player, Player: true, HP: 20, MaxHP: 20}, {ID: foe, HP: 20, MaxHP: 20}}
	if turn == 1 {
		actors[0], actors[1] = actors[1], actors[0]
	}
	return &Encounter{ID: uuid.New(), Status: "active", Round: 2, Turn: turn, Actors: actors}, player, foe
}

func schedule(t *testing.T, e *Encounter, target uuid.UUID) srd521.DelayedDamage {
	t.Helper()
	event, err := e.ScheduleTargetTurnEnd(srd521.DelayedDamage{CastID: "cast", Spell: srd521.AcidArrowSpell, TargetID: target.String()})
	if err != nil {
		t.Fatal(err)
	}
	return event
}

func settle(t *testing.T, e *Encounter) []srd521.DelayedDamage {
	t.Helper()
	changed, err := e.SettleDelayed(func(event srd521.DelayedDamage) (srd521.DelayedDamage, error) {
		event.Status = srd521.DelayedResolved
		return event, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return changed
}

func TestDelayedDamageTriggersOnlyAtTargetNextTurnEnd(t *testing.T) {
	// A target acting after the caster ends its next turn in this round; one
	// acting before the caster ends it in the next round.
	for turn, round := range map[int]int{0: 2, 1: 3} {
		e, _, foe := delayedEncounter(turn)
		event := schedule(t, e, foe)
		if event.DueRound != round || event.DueTurn != 1-turn || event.Status != srd521.DelayedPending || event.Phase != srd521.DelayedTargetTurnEnd {
			t.Fatalf("turn %d: %+v", turn, event)
		}
		if len(settle(t, e)) != 0 {
			t.Fatal("triggered before any turn ended")
		}
		// The caster's own turn ending triggers nothing.
		e.Advance()
		if len(settle(t, e)) != 0 || e.Active().ID != foe {
			t.Fatal("triggered at the caster's turn end")
		}
		// A preview that advances a shallow copy leaves the saved event alone.
		preview := *e
		preview.Advance()
		if e.Delayed[0].Status != srd521.DelayedPending {
			t.Fatal("preview changed the saved event")
		}
		e.Advance()
		if changed := settle(t, e); len(changed) != 1 || changed[0].Status != srd521.DelayedResolved {
			t.Fatalf("target turn end: %+v", changed)
		}
		e.Advance()
		e.Advance()
		if len(settle(t, e)) != 0 {
			t.Fatal("triggered twice")
		}
	}
}

func TestDelayedDamageFailsClosedWithoutKnownTurn(t *testing.T) {
	e, player, foe := delayedEncounter(0)
	for name, target := range map[string]uuid.UUID{"outsider": uuid.New(), "active actor": player} {
		if _, err := e.ScheduleTargetTurnEnd(srd521.DelayedDamage{CastID: "cast", TargetID: target.String()}); err == nil {
			t.Fatalf("%s scheduled", name)
		}
	}
	schedule(t, e, foe)
	e.SetHP(foe, 0)
	changed := settle(t, e)
	if len(changed) != 1 || changed[0].Status != srd521.DelayedUnavailable || changed[0].Reason == "" || changed[0].Damage != 0 {
		t.Fatalf("after the encounter: %+v", changed)
	}
	if _, err := e.ScheduleTargetTurnEnd(srd521.DelayedDamage{CastID: "late", TargetID: foe.String()}); err == nil {
		t.Fatal("scheduled after the encounter")
	}
}
