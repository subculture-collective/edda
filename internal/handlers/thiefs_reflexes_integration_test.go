//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// A Thief of level 17 takes two turns in the first round, each with its own action,
// Bonus Action, movement and Sneak Attack, and one in every later round (#1136).
func TestIntegrationThiefsReflexes(t *testing.T) {
	f, dagger := newRogueTable(t, 17)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,subclass}','"thief"') WHERE id=$1`, f.actor)
	f.exec(`UPDATE npcs SET hp=400 WHERE id=$1`, f.target)
	// The Thief rolls 15 and the Wolf 10, so the Wolf acts between the two turns.
	start := f.act(combat.EncounterStart, "", f.target, 15, 10)
	has(t, start.Narrative, "Thief's Reflexes: you take a second turn this round, at Initiative 7.")
	turn := func(round int, second bool) {
		t.Helper()
		e := f.encounter()
		b := e.Budget
		if !e.Active().Player || e.Round != round || e.SecondTurn() != second || !b.Action || !b.BonusAction || b.Movement != 30 || !e.Reaction.Available {
			t.Fatalf("round %d, %s, second %t, %+v %+v", e.Round, e.Active().Name, e.SecondTurn(), b, e.Reaction)
		}
		f.act(combat.EncounterSteadyAim, "", uuid.Nil)
		r := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, dagger.String(), f.target, 15, 14, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1))
		if r.SneakAttack == nil || len(r.SneakAttack.Dice) != 9 {
			t.Fatalf("sneak attack: %+v", r)
		}
	}
	turn(1, false)

	// The Wolf's bite misses, and the Thief is up again in the same round.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn})
	if !p.Available || before != campaignSnapshot(t, f.campaign) {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, []int{1}, actionStages[1:]...)
	request, end := f.races(request, 1)
	f.replays(request, end)
	has(t, end.Narrative, "Bite: miss", "Round 1; Mira, second turn (Thief's Reflexes).")
	turn(1, true)

	// Round two has one turn for the Thief: the Wolf acts after it.
	end = f.act(combat.EncounterEndTurn, "", uuid.Nil)
	if strings.Contains(end.Narrative, "Bite") || strings.Contains(end.Narrative, "second turn") {
		t.Fatal(end.Narrative)
	}
	turn(2, false)
	has(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, 1).Narrative, "Bite: miss", "Round 3; Mira.")
	turn(3, false)
}

// A creature slower than the second turn waits for both, and only a Thief of level 17
// has one.
func TestIntegrationThiefsReflexesTurnOrder(t *testing.T) {
	for _, c := range []struct {
		name         string
		level        int
		thief, twice bool
	}{
		{"thief 17", 17, true, true},
		{"thief 16", 16, true, false},
		{"rogue 17", 17, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newThiefTable(t, c.level, c.thief)
			start := f.act(combat.EncounterStart, "", f.target, 18, 1)
			if strings.Contains(start.Narrative, "Thief's Reflexes") != c.twice {
				t.Fatal(start.Narrative)
			}
			if c.twice {
				end := f.act(combat.EncounterEndTurn, "", uuid.Nil)
				has(t, end.Narrative, "Round 1; Mira, second turn (Thief's Reflexes).")
			}
			has(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, 1).Narrative, "Bite: miss", "Round 2; Mira.")
		})
	}
}
