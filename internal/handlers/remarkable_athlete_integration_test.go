//go:build integration

package handlers_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func chosenChampion(t *testing.T) *classTable {
	t.Helper()
	c := newChoiceTable(t, "fighter", 3, 28, 900)
	c.confirm(c.request(game.ActionIntent{Kind: srd521.ChooseSubclass, EntryID: "champion"}, uuid.Nil))
	return c
}

func TestIntegrationRemarkableAthletics(t *testing.T) {
	c := chosenChampion(t)
	for _, tc := range []struct {
		ability, skill, condition string
		faces                     []int
		advantage                 bool
	}{{"strength", "athletics", "", []int{5, 18}, true}, {"strength", "", "", []int{11}, false}, {"dexterity", "acrobatics", "", []int{11}, false}, {"strength", "athletics", `{"instances":[{"id":"poison","condition":"poisoned","source":"srd-5.2.1:content/spells/ray-of-sickness"}]}`, []int{11}, true}} {
		if tc.condition != "" {
			c.exec("UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}',$2::jsonb) WHERE id=$1", c.actor, tc.condition)
		}
		intent := game.ActionIntent{Kind: srd521.AbilityCheck, Ability: tc.ability, Skill: tc.skill}
		before := campaignSnapshot(t, c.campaign)
		preview := c.prepare(intent)
		if !preview.Available || strings.Contains(strings.Join(preview.Options, " "), "Remarkable Athlete") != tc.advantage || campaignSnapshot(t, c.campaign) != before {
			t.Fatalf("preview: %+v", preview)
		}
		request := c.request(intent, uuid.Nil)
		if len(tc.faces) == 2 {
			c.rollsBack(request, tc.faces, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
		}
		result := c.confirm(request, tc.faces...)
		if strings.Contains(result.Narrative, "Advantage from Remarkable Athlete.") != tc.advantage {
			t.Fatalf("receipt: %s", result.Narrative)
		}
		if replay := c.confirm(request); replay.Narrative != result.Narrative {
			t.Fatalf("replay changed: %s", replay.Narrative)
		}
	}
}

func TestIntegrationRemarkableInitiative(t *testing.T) {
	for _, tc := range []struct {
		name, condition string
		faces           []int
		diceCount       int
	}{{"advantage", "", []int{4, 18, 1}, 2}, {"cancelled", `{"incapacitated":true}`, []int{18, 1}, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			c := chosenChampion(t)
			if tc.condition != "" {
				c.exec("UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}',$2::jsonb) WHERE id=$1", c.actor, tc.condition)
			}
			npc := c.foe(5, "none")
			intent := game.ActionIntent{Kind: combat.EncounterStart}
			p := c.prepare(intent)
			if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Remarkable Athlete") {
				t.Fatalf("preview: %+v", p)
			}
			tui, err := c.engine().PreviewChampionInitiative(t.Context(), c.campaign)
			c.must(err)
			if !tui.Available || tui.ExpectedRevision != p.ExpectedRevision || !jsonEqual(t, tui.Intent, p.Intent) {
				t.Fatalf("terminal and web disagree: %+v %+v", tui, p)
			}
			r := c.request(intent, npc)
			c.rollsBack(r, tc.faces, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
			c.dice.calls, c.dice.values = 0, append([]int(nil), tc.faces...)
			var wg sync.WaitGroup
			var results [2]*engine.TurnResult
			var errs [2]error
			for i := range results {
				wg.Go(func() { results[i], errs[i] = c.engine().ConfirmAction(t.Context(), c.campaign, r) })
			}
			wg.Wait()
			if c.dice.calls != len(tc.faces) {
				t.Fatalf("race rolled %d dice, want %d", c.dice.calls, len(tc.faces))
			}
			var result *engine.TurnResult
			for i, err := range errs {
				if err == nil {
					result = results[i]
				} else if !errors.Is(err, engine.ErrTurnInProgress) {
					t.Fatalf("competing initiative: %v", err)
				}
			}
			if result == nil {
				t.Fatal("neither initiative confirmation completed")
			}
			if replay := c.confirm(r); replay.Narrative != result.Narrative {
				t.Fatal("initiative replay changed")
			}
			enc, err := game.ReadEncounter(context.Background(), testPool, c.campaign)
			c.must(err)
			roll := enc.Active().InitiativeRoll
			if roll == nil || len(roll.Dice) != tc.diceCount || !strings.Contains(strings.Join(roll.Advantage, " "), "Remarkable Athlete") {
				t.Fatalf("persisted initiative: %+v", roll)
			}
			stale := r
			stale.ActionID = uuid.New()
			c.refused(stale, engine.ErrActionRefresh)
		})
	}
}

// A Champion's failed Easy Athletics waits for Tactical Mind like any failed
// check whose outcome the player is told (#738).
func TestIntegrationChampionEasyAthleticsOpensNoTacticalMind(t *testing.T) {
	c := chosenChampion(t)
	req := c.request(game.ActionIntent{Kind: srd521.AbilityCheck, EntryID: game.EasyAthleticsEntry}, uuid.Nil)
	result := c.confirm(req, 1, 2)
	if !strings.Contains(result.Narrative, "Remarkable Athlete") || strings.Contains(result.Narrative, "Tactical Mind") {
		t.Fatalf("receipt: %s", result.Narrative)
	}
	var pending bool
	c.must(testPool.QueryRow(t.Context(), `SELECT stats ? 'srd521_tactical_mind' FROM player_characters WHERE id=$1`, c.actor).Scan(&pending))
	if pending {
		t.Fatal("Champion received Tactical Mind")
	}
}

// A Champion whose class record holds Tactical Mind is asked about it when the
// check fails, before anything of the check is told (#738).
func TestIntegrationChampionEasyAthleticsOffersTacticalMind(t *testing.T) {
	f := fighterProgressionTable(t, 3)
	held := f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.AbilityCheck, EntryID: game.EasyAthleticsEntry}), uuid.Nil), 1, 2)
	has(t, held.Narrative, "Your Strength (Athletics) check failed: total 7 against DC 10.")
	if strings.Contains(held.Narrative, "Remarkable Athlete") {
		t.Fatalf("held: %s", held.Narrative)
	}
	w := f.waits("Your Strength (Athletics) check failed", "Add 1d10 with Tactical Mind (Second Wind is spent only on a success)", "Accept the failure")
	result := f.answers(w, []int{1}, 10)
	has(t, result.Narrative, "Remarkable Athlete", "Tactical Mind on the failed check: 10 (1d10) added", "success")
	if f.number(`SELECT COALESCE((stats#>>'{srd521,features,second_wind_spent}')::int,0) FROM player_characters WHERE id=$1`, f.actor) != 2 {
		t.Fatal("the second Second Wind wasn't spent on a success")
	}
}
