//go:build integration

package handlers_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func criticalChampion(t *testing.T, level int) *classTable {
	t.Helper()
	if level == 3 {
		return chosenChampion(t)
	}
	return newClassTable(t, "creation_choice.json", 15, 124, 165000, func(b map[string]any) {
		b["class"] = "fighter"
		b["creation_choices"].(map[string]any)["subclass"] = "champion"
	})
}

func TestIntegrationChampionCriticalPhysicalAttacks(t *testing.T) {
	for _, tc := range []struct {
		level, die    int
		unarmed, crit bool
	}{
		{3, 18, false, false}, {3, 19, false, true}, {3, 20, false, true}, {15, 17, false, false}, {15, 18, false, true},
		{3, 18, true, false}, {3, 19, true, true}, {15, 17, true, false}, {15, 18, true, true},
	} {
		t.Run(fmt.Sprintf("%d/%d/unarmed=%t", tc.level, tc.die, tc.unarmed), func(t *testing.T) {
			c := criticalChampion(t, tc.level)
			npc := c.foe(5, "none")
			weapon := c.item("Dagger", "weapon", `{"srd521_id":"dagger"}`, true)
			c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterStart}, npc), 4, 18, 1)
			intent := game.ActionIntent{Kind: srd521.MartialAttack, EntryID: weapon.String()}
			faces := []int{tc.die - 1, 2}
			damage := 5
			if tc.crit {
				faces = append(faces, 3)
				damage += 4
			}
			if tc.unarmed {
				intent = game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: srd521.UnarmedDamage}
				faces = []int{tc.die - 1}
				damage = 3
			}
			before := campaignSnapshot(t, c.campaign)
			p := c.prepare(intent)
			var terminal *game.ActionPreview
			var err error
			if tc.unarmed {
				terminal, err = c.engine().PreviewUnarmed(t.Context(), c.campaign, srd521.UnarmedDamage)
			} else {
				terminal, err = c.engine().PreviewWeaponAttack(t.Context(), c.campaign, weapon, "")
			}
			c.must(err)
			if !p.Available || !terminal.Available || terminal.ExpectedRevision != p.ExpectedRevision || !strings.Contains(strings.Join(p.Options, " "), "Critical Hit") || campaignSnapshot(t, c.campaign) != before {
				t.Fatalf("preview mismatch: %+v %+v", p, terminal)
			}
			r := c.request(intent, npc)
			bad := r
			bad.ActionID, bad.TargetID = uuid.New(), uuid.New()
			c.refused(bad, engine.ErrActionRefresh)
			var result *engine.TurnResult
			if tc.crit && tc.die != 20 {
				c.rollsBack(r, faces, [2]string{"npcs", "UPDATE"}, [2]string{"session_logs", "INSERT"}, [2]string{"turn_attempts", "INSERT"})
				c.dice.calls, c.dice.values = 0, slices.Clone(faces)
				var wg sync.WaitGroup
				var out [2]*engine.TurnResult
				var errs [2]error
				for i := range out {
					wg.Go(func() { out[i], errs[i] = c.engine().ConfirmAction(t.Context(), c.campaign, r) })
				}
				wg.Wait()
				for i, e := range errs {
					if e == nil {
						result = out[i]
					} else if !errors.Is(e, engine.ErrTurnInProgress) {
						t.Fatal(e)
					}
				}
				if result == nil || c.dice.calls != len(faces) {
					t.Fatalf("confirmation race: %v %d", errs, c.dice.calls)
				}
			} else {
				result = c.confirm(r, faces...)
			}
			if replay := c.confirm(r); replay.Narrative != result.Narrative {
				t.Fatal("rerolled on replay")
			}
			var a *srd521.AttackReceipt
			if tc.unarmed {
				a = receiptAs[srd521.UnarmedReceipt](t, result).Attack
			} else {
				r := receiptAs[srd521.AttackReceipt](t, result)
				a = &r
			}
			if a == nil || (a.Outcome == "critical-hit") != tc.crit || a.Die != tc.die || a.Damage != damage {
				t.Fatalf("attack: %+v, expected %d", a, damage)
			}
			if tc.unarmed && len(a.DamageDice) != 0 {
				t.Fatal("doubled static Unarmed Strike damage")
			}
		})
	}
}

func TestIntegrationChampionHeroicRerollUsesSuperiorCritical(t *testing.T) {
	c := criticalChampion(t, 15)
	npc := c.foe(5, "none")
	weapon := c.item("Dagger", "weapon", `{"srd521_id":"dagger"}`, true)
	c.exec(`UPDATE player_characters SET stats=stats||'{"srd521_heroic_inspiration":true}'::jsonb WHERE id=$1`, c.actor)
	c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterStart}, npc), 4, 18, 1)
	c.confirm(c.request(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: weapon.String()}, npc), 0)
	r := c.request(game.ActionIntent{Kind: combat.EncounterRollChoice, EntryID: srd521.RollHeroic}, uuid.Nil)
	result := c.confirm(r, 17, 2, 3)
	a := receiptAs[srd521.AttackReceipt](t, result)
	if a.Outcome != "critical-hit" || a.Die != 18 || a.Damage != 9 || a.RollChoice == nil || !a.RollChoice.Spent {
		t.Fatalf("reroll: %+v", a)
	}
	c.confirm(r)
	var held bool
	c.must(testPool.QueryRow(t.Context(), `SELECT (stats->>'srd521_heroic_inspiration')::boolean FROM player_characters WHERE id=$1`, c.actor).Scan(&held))
	if held {
		t.Fatal("Heroic Inspiration was not spent")
	}
}

func TestIntegrationChampionCriticalMovementIsBoundAndFree(t *testing.T) {
	c := criticalChampion(t, 3)
	npc := c.foe(5, "none")
	weapon := c.item("Dagger", "weapon", `{"srd521_id":"dagger"}`, true)
	c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterStart}, npc), 4, 18, 1)
	attack := c.request(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: weapon.String()}, npc)
	c.confirm(attack, 19, 2, 3)
	move := game.ActionIntent{Kind: combat.EncounterChampionCriticalMove, EntryID: srd521.ChampionCriticalMoveEntry(srd521.TacticalShiftAway, 10)}
	before := campaignSnapshot(t, c.campaign)
	p := c.prepare(move)
	if !p.Available || len(p.Costs) != 0 || !strings.Contains(strings.Join(p.Options, " "), "immediately after your Critical Hit") || campaignSnapshot(t, c.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := c.request(move, uuid.Nil)
	c.rollsBack(request, nil, [2]string{"session_logs", "INSERT"}, [2]string{"turn_attempts", "INSERT"})
	result := c.confirm(request)
	enc, err := game.ReadEncounter(t.Context(), testPool, c.campaign)
	if err != nil || enc == nil || !strings.Contains(result.Narrative, "move 10 feet away") || *enc.Space.DistanceFeet != 15 || enc.Budget.Movement != 30 {
		t.Fatalf("move: %s %+v %v", result.Narrative, enc, err)
	}
	if replay := c.confirm(request); replay.Narrative != result.Narrative {
		t.Fatal("replayed movement")
	}
	stale := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent}
	c.refused(stale, engine.ErrActionRefresh)
}

func TestIntegrationChampionOpportunityCriticalMovementResumesWithdrawal(t *testing.T) {
	for _, feet := range []int{0, 10} {
		t.Run(fmt.Sprintf("move-%d", feet), func(t *testing.T) {
			c := fighterProgressionTable(t, 3)
			c.facts(`"distance_feet":5,"line_of_sight":true,"cover":"none","tactic":"withdraw"`)
			c.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, c.actor)
			c.dice.d20 = []int{4, 18, 1, 0, 19}
			c.confirm(c.prepare(combat.EncounterStart))
			c.confirm(c.prepare(combat.EncounterEndTurn))
			react, result := c.confirm(c.prepare(combat.EncounterReact))
			if strings.Contains(result.Narrative, "no reaction has been spent") {
				t.Fatal("offered the spent reaction again")
			}
			saved, err := game.ReadEncounter(t.Context(), testPool, c.campaign)
			c.must(err)
			if saved.CriticalMove == nil || saved.CriticalMove.ActionID != react.ActionID || !saved.CriticalMove.Withdrawal || saved.Reaction.Pending == nil || saved.Active().Player {
				t.Fatalf("withdrawal did not pause: %+v", saved.CriticalMove)
			}
			if saved.Public().Reaction.Pending != nil {
				t.Fatal("exposed the spent reaction as pending")
			}
			if c.prepare(combat.EncounterDecline).Available || c.prepare(combat.EncounterReact).Available {
				t.Fatal("resumed withdrawal without the critical movement decision")
			}
			move := game.ActionIntent{Kind: combat.EncounterChampionCriticalMove}
			if feet != 0 {
				move.EntryID = srd521.ChampionCriticalMoveEntry(srd521.TacticalShiftAway, feet)
			}
			c.confirm(c.previewIntent(move))
			saved, err = game.ReadEncounter(t.Context(), testPool, c.campaign)
			c.must(err)
			if saved.CriticalMove != nil || saved.Reaction.Pending != nil || !saved.Active().Player || *saved.Space.DistanceFeet != 10+feet {
				t.Fatalf("withdrawal did not resume correctly, distance %d", *saved.Space.DistanceFeet)
			}
		})
	}
}
