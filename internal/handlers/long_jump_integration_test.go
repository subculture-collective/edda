//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func longJump(entry string) game.ActionIntent {
	return game.ActionIntent{Kind: combat.EncounterJump, EntryID: entry}
}

// jumper is a Rogue of level 3 with Strength 10 and Dexterity 16.
func jumper(t *testing.T, thief bool) *featureTable {
	f := newThiefTable(t, 3, thief)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,abilities,strength}','10'),'{srd521,abilities,dexterity}','16') WHERE id=$1`, f.actor)
	return f
}

// A Thief with Dexterity 16 and Strength 10 jumps 16 feet after a 10-foot run and 8 feet
// standing, for a foot of movement each; another Rogue jumps 10 and 5 (#1129).
func TestIntegrationLongJump(t *testing.T) {
	for _, c := range []struct {
		name              string
		thief             bool
		standing, running int
	}{{"thief", true, 8, 16}, {"rogue", false, 5, 10}} {
		t.Run(c.name, func(t *testing.T) {
			f := jumper(t, c.thief)
			f.refused(longJump("long"), "No supported encounter")
			f.act(combat.EncounterStart, "", f.target, 18, 1)
			p := f.offered(longJump("long"))
			if !p.Available || p.Costs[0].Amount != c.standing || len(p.Choices) != c.standing+1 || p.Choices[0].EntryID != "long" || p.Modifier != nil {
				t.Fatalf("standing: %+v", p)
			}
			tooFar := "long-9"
			if !c.thief {
				tooFar = "long-6"
			}
			f.refused(longJump(tooFar), "after you move 10 feet on foot right before it")
			for _, entry := range []string{"long-0", "long-", "long-x", "0"} {
				f.refused(longJump(entry), "whole number")
			}
			f.act(combat.EncounterMove, "", uuid.Nil)
			f.refused(longJump(tooFar), "")
			f.act(combat.EncounterMove, "", uuid.Nil)
			before := campaignSnapshot(t, f.campaign)
			p = f.previewIntent(longJump("long"))
			if !p.Available || p.Costs[0].Amount != c.running || before != campaignSnapshot(t, f.campaign) {
				t.Fatalf("running: %+v", p)
			}
			request := f.request(p, uuid.Nil)
			f.rollsBack(request, nil, actionStages[1:]...)
			request, result := f.races(request)
			f.replays(request, result)
			r := receiptAs[engine.LongJumpReceipt](t, result)
			b := f.encounter().Budget
			if r.JumpFeet != c.running || !r.RunningStart || r.Check != nil || b.Movement != 20-c.running || b.JumpUsed || !b.Action || !b.BonusAction {
				t.Fatalf("%+v %+v", r, b)
			}
			// The run-up is used up, and so is most of the movement.
			f.refused(longJump(tooFar), "")
		})
	}
}

// Anything between the run and the jump makes it a standing one, and nobody jumps while Prone.
func TestIntegrationLongJumpRunUp(t *testing.T) {
	f := jumper(t, true)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.act(combat.EncounterMove, "", uuid.Nil)
	f.act(combat.EncounterMove, "", uuid.Nil)
	if p := f.previewIntent(longJump("long")); p.Costs[0].Amount != 16 {
		t.Fatalf("%+v", p)
	}
	f.act(combat.EncounterDash, combat.CunningActionEntry, uuid.Nil)
	if p := f.previewIntent(longJump("long")); p.Costs[0].Amount != 8 {
		t.Fatalf("after Dash: %+v", p)
	}
	f.act(combat.EncounterDropProne, "", uuid.Nil)
	f.refused(longJump("long"), "stand up before jumping")
}

// A Long Jump that lands in Difficult Terrain takes a DC 10 Dexterity (Acrobatics) check: 9
// leaves the jumper Prone, 10 on its feet.
func TestIntegrationLongJumpLandsInDifficultTerrain(t *testing.T) {
	for _, c := range []struct {
		face  int
		prone bool
	}{{6, true}, {7, false}} {
		f := jumper(t, true)
		f.act(combat.EncounterStart, "", f.target, 18, 1)
		f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
			e.Tangled = append(e.Tangled, f.actor)
			return nil
		})
		p := f.previewIntent(longJump("long-5"))
		if !p.Available || p.Modifier == nil || !strings.Contains(strings.Join(p.Options, " "), "DC 10 Dexterity (Acrobatics)") {
			t.Fatalf("%+v", p)
		}
		request := f.request(p, uuid.Nil)
		f.rollsBack(request, []int{c.face}, actionStages[1:]...)
		request, result := f.races(request, c.face)
		f.replays(request, result)
		r := receiptAs[engine.LongJumpReceipt](t, result)
		if r.Check == nil || r.Prone != c.prone || f.playerActor().Prone != c.prone || *r.Check.DC != srd521.JumpLandingDC {
			t.Fatalf("%d: %+v %s", c.face, r, result.Narrative)
		}
	}
}

// A feature that acts on a failed check may save the landing.
func TestIntegrationLongJumpLandingWaitsForAFeature(t *testing.T) {
	for _, c := range []struct {
		choice string
		faces  []int
		prone  bool
	}{{srd521.RollInspiration, []int{4}, false}, {srd521.RollAccept, nil, true}} {
		f := jumper(t, true)
		f.holdDie()
		f.act(combat.EncounterStart, "", f.target, 18, 1)
		f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
			e.Tangled = append(e.Tangled, f.actor)
			return nil
		})
		jump := f.act(combat.EncounterJump, "long", uuid.Nil, 3)
		has(t, jump.Narrative, "your Acrobatics check (total 6) fails")
		if f.playerActor().Prone || f.playerActor().Roll == nil {
			t.Fatalf("%+v", f.playerActor())
		}
		f.refused(longJump("long"), combat.RollWaitingReason)
		f.waits("Your check to land on your feet failed (total 6).", "Add your Bardic Inspiration die", "Accept the failure")
		p := f.previewIntent(rollChoice(c.choice))
		request := f.request(p, uuid.Nil)
		f.rollsBack(request, c.faces, actionStages[1:]...)
		request, result := f.races(request, c.faces...)
		f.replays(request, result)
		has(t, result.Narrative, "Landing in Difficult Terrain")
		if a := f.playerActor(); a.Prone != c.prone || a.Roll != nil {
			t.Fatalf("%s: %+v %s", c.choice, a, result.Narrative)
		}
	}
}

// Step of the Wind doubles the jump distance for the turn it is used on.
func TestIntegrationStepOfTheWindDoublesAJump(t *testing.T) {
	f := monkFocusTable(t, 5)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	feet := func() int {
		t.Helper()
		p := f.previewIntent(longJump("long"))
		if !p.Available {
			t.Fatal(p.Reason)
		}
		return p.Costs[0].Amount
	}
	before := feet()
	f.act(combat.EncounterDash, srd521.StepOfTheWindFocusEntry, uuid.Nil)
	if feet() != 2*before {
		t.Fatalf("%d after %d", feet(), before)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if feet() != before {
		t.Fatalf("the next turn: %d", feet())
	}
}
