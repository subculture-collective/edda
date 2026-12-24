package combat

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestBlinkTakesThePlayerOutOfReachUntilTheirNextTurn(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	addInstance(t, player(e), grapple(n, "hold", srd521.GrappleHandMain))
	e.Zone = &SpellZone{Spell: srd521.SpiritGuardiansSpell, CasterID: p}
	web := &SpellZone{Spell: srd521.WebSpell, CasterID: p}
	if e.Away(p) || e.Beyond(e.Zone) {
		t.Fatal("away before the spell took them")
	}
	e.Blink()
	if !e.Away(p) || e.Away(n) || e.Reaction.Available || player(e).Has(srd521.ConditionGrappled) {
		t.Fatalf("blinked: %+v", player(e))
	}
	// What surrounds the caster went along. What they put somewhere stays.
	if !e.Beyond(e.Zone) || e.Beyond(web) {
		t.Fatal("which zones reach the fight")
	}
	e.Advance()
	if e.Active().Player || !e.Away(p) || e.Budget.Returned {
		t.Fatal("back on the foe's turn")
	}
	e.Advance()
	if !e.Active().Player || e.Away(p) || !e.Budget.Returned || !e.Reaction.Available {
		t.Fatalf("their own turn: away %v, %+v", e.Away(p), e.Budget)
	}
	e.Advance()
	e.Advance()
	if e.Budget.Returned {
		t.Fatal("back from nowhere")
	}
}

func TestTimeStopGivesThePlayerTurnsInARow(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	e.StopTime(2)
	if e.TimeStopped() || e.Untouched() != nil {
		t.Fatal("the turn the spell is cast in is an ordinary one")
	}
	seen := []string{e.TurnKey()}
	sequence := e.TurnIdentity().Sequence
	for left := 1; left >= 0; left-- {
		e.Budget.Action, e.Budget.Movement = false, 0
		e.Advance()
		if e.Round != 1 || e.Active().ID != p || !e.TimeStopped() || e.TimeStop.Left != left || !e.Budget.Action || e.Budget.Movement != 30 {
			t.Fatalf("round %d, %s, %+v, %+v", e.Round, e.Active().Name, e.TimeStop, e.Budget)
		}
		if key := e.TurnKey(); slices.Contains(seen, key) {
			t.Fatalf("%s is a turn that was before", key)
		} else {
			seen = append(seen, key)
		}
		if next := e.TurnIdentity().Sequence; next <= sequence {
			t.Fatalf("turn %d after %d", next, sequence)
		} else {
			sequence = next
		}
		if e.Provoker() != nil {
			t.Fatal("somebody reacts while time stands still")
		}
	}
	e.Advance()
	if e.Active().ID != n || e.TimeStopped() || e.TimeStop != nil || e.TurnIdentity().Sequence <= sequence {
		t.Fatalf("afterwards: %s, %+v", e.Active().Name, e.TimeStop)
	}
	e.Advance()
	if e.Round != 2 || e.Active().ID != p {
		t.Fatalf("the order went on: round %d, %s", e.Round, e.Active().Name)
	}
}

func TestTimeStopEndsWhenItTouchesSomebody(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	npcActor(e).Name = "Foe"
	e.StopTime(3)
	e.Advance()
	before := e.Untouched()
	if len(before) != 1 {
		t.Fatalf("others: %v", before)
	}
	// Moving, and what the player does to themselves, leaves the spell alone.
	if _, _, err := e.Approach(10); err != nil {
		t.Fatal(err)
	}
	e.SetHP(p, player(e).HP-1)
	if name := e.TimeResumes(before); name != "" || !e.TimeStopped() {
		t.Fatalf("ended by %q", name)
	}
	e.SetHP(n, npcActor(e).HP-1)
	if name := e.TimeResumes(before); name != "Foe" || e.TimeStop != nil {
		t.Fatalf("a wound: %q, %+v", name, e.TimeStop)
	}
	// The turn in progress goes on, and the others act after it.
	if e.Active().ID != p {
		t.Fatal("the turn ended with the spell")
	}
	e.Advance()
	if e.Active().ID != n {
		t.Fatal("another extra turn")
	}
}

func TestTimeStopEndsOnAnEffect(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	npcActor(e).Name = "Foe"
	e.StopTime(3)
	e.Advance()
	before := e.Untouched()
	held := srd521.ConditionInstance{ID: "banishment:cast-1", Condition: srd521.ConditionIncapacitated, Source: srd521.SourceID(srd521.BanishmentSpell)}
	afflict(t, e, p, n, held, Affliction{CastID: "cast-1", Spell: srd521.BanishmentSpell, Concentration: true, Exile: true}, srd521.EncounterRoundsPerMinute)
	if e.TimeResumes(before) == "" || e.TimeStop != nil {
		t.Fatal("a spell on somebody else left time standing")
	}
	if e.TimeResumes(nil) != "" {
		t.Fatal("an ordinary turn ended a spell")
	}
	// Killing the last foe ends it too.
	e, _, n = meleeEncounter(t, 30)
	npcActor(e).Name = "Foe"
	e.StopTime(1)
	e.Advance()
	before = e.Untouched()
	e.SetHP(n, 0)
	if e.Status == "active" || e.TimeResumes(before) == "" {
		t.Fatalf("status %s, %+v", e.Status, e.TimeStop)
	}
}
