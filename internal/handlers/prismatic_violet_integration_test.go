//go:build integration

package handlers_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (f *featureTable) ruleViolet() uuid.UUID {
	f.t.Helper()
	var to uuid.UUID
	f.must(testPool.QueryRow(f.t.Context(), `SELECT coalesce((stats->>'srd521_prismatic_destination')::uuid,gen_random_uuid()) FROM player_characters WHERE id=$1`, f.actor).Scan(&to))
	f.exec(`UPDATE locations SET properties=coalesce(properties,'{}')||'{"srd521_plane":"material"}'::jsonb WHERE id=$1`, f.location())
	f.exec(`INSERT INTO locations(id,campaign_id,name,properties) VALUES($1,$2,'Secret destination','{"srd521_plane":"astral"}') ON CONFLICT(id) DO UPDATE SET properties=excluded.properties`, to, f.campaign)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_prismatic_destination}',to_jsonb($2::uuid)) WHERE id=$1`, f.actor, to)
	return to
}

func violetTable(t *testing.T) *featureTable {
	t.Helper()
	f := newCoverage7Table(t, srd521.PrismaticSpraySpell)
	f.facts(`"distance_feet":30,"line_of_sight":true,"cover":"none"`)
	f.spellRuled(f.target)
	f.ruleArea(srd521.PrismaticSpraySpell, 60, f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	return f
}

func TestIntegrationPrismaticViolet(t *testing.T) {
	for _, wis := range []int{3, 20} {
		t.Run(map[int]string{3: "transport", 20: "resist"}[wis], func(t *testing.T) {
			f := violetTable(t)
			to := f.ruleViolet()
			p := f.cast(srd521.PrismaticSpraySpell, 7)
			if !p.Available || strings.Contains(encodeJSON(t, p), to.String()) {
				t.Fatalf("preview %v: %s", p.Available, p.Reason)
			}
			req := f.request(p, f.actor)
			// One Dexterity save for acid and violet, including rejected eights.
			faces := slices.Concat([]int{8, 8, 2, 8, 7}, slices.Repeat([]int{1}, 12), []int{3})
			before := f.hpOf(f.target)
			f.rollsBack(req, faces, actionStages...)
			req, result := f.races(req, faces...)
			f.replays(req, result)
			r := receiptAs[srd521.CohortCastReceipt](t, result)
			roll := r.Results[0].Prismatic
			if !slices.Equal(roll.Selections, faces[:5]) || !slices.Equal(roll.SaveDice, []int{3}) || !slices.Equal(roll.Rays[0].Dice, faces[5:17]) || f.hpOf(f.target) != before-12 || !f.foe().Has(srd521.ConditionBlinded) || len(f.encounter().Violet) != 1 || len(f.encounter().Public().Violet) != 0 || f.slotSpent(7) != 1 {
				t.Fatalf("wrong pair: %+v", r.Results)
			}
			if f.number(`SELECT count(*) FROM npcs WHERE id=$1 AND location_id=$2`, f.target, f.location()) != 1 {
				t.Fatal("left before the caster's turn")
			}
			if wis == 20 {
				f.trusted(func(tx pgx.Tx, e *combat.Encounter) error {
					_, err := engine.ApplyConditionInstance(t.Context(), tx, f.campaign, f.target, e, srd521.ConditionInstance{ID: "other-blind", Condition: srd521.ConditionBlinded, Source: unarmedTestSource}, f.faces)
					return err
				})
			}
			end := f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil)
			if wis == 3 {
				f.rollsBack(end, []int{wis}, [2]string{"npcs", "UPDATE"}, [2]string{"session_logs", "INSERT"})
			}
			turn := f.roll(end, wis)
			f.replays(end, turn)
			if strings.Contains(turn.Narrative, to.String()) || strings.Contains(turn.Narrative, "Secret destination") {
				t.Fatal("GM destination leaked")
			}
			if wis == 3 {
				if f.number(`SELECT count(*) FROM npcs WHERE id=$1 AND location_id=$2 AND alive AND hp=$3`, f.target, to, before-12) != 1 {
					t.Fatal("transport failed")
				}
				// It was the only foe. The finished fight still reads, so the
				// campaign goes on.
				if enc := f.encounter(); enc.Status == "active" || len(enc.Actors) != 1 {
					t.Fatalf("the fight goes on: %s %+v", enc.Status, enc.Actors)
				}
				f.previewIntent(game.ActionIntent{Kind: srd521.AbilityCheck, EntryID: "wisdom"})
			} else if len(f.foe().Instances) != 1 || f.foe().Instances[0].ID != "other-blind" || len(f.encounter().Violet) != 0 {
				t.Fatal("wrong blind removal")
			}
		})
	}
}

func TestIntegrationPrismaticRulingAndBadDice(t *testing.T) {
	f := violetTable(t)
	to := f.ruleViolet()
	old := f.request(f.cast(srd521.PrismaticSpraySpell, 7), f.actor)
	f.exec(`UPDATE locations SET properties='{"srd521_plane":"Material"}' WHERE id=$1`, to)
	f.refused(castIntent(srd521.PrismaticSpraySpell, 7), "another plane")
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, old); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("stale ruling: %v", err)
	}
	f.ruleViolet()
	req := f.request(f.cast(srd521.PrismaticSpraySpell, 7), f.actor)
	before := campaignSnapshot(t, f.campaign)
	f.faces.faces = []int{8, 6, 9}
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, req); err == nil || campaignSnapshot(t, f.campaign) != before {
		t.Fatal("invalid second ray committed")
	}
}
