//go:build integration

package handlers_test

import (
	"context"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"strings"
	"testing"
)

func TestIntegrationDetectThoughtsProbe(t *testing.T) {
	for _, tc := range []struct {
		name  string
		wis   int
		shift bool
	}{{"success", 20, false}, {"failure", 3, false}, {"attention-shift", 3, true}} {
		t.Run(tc.name, func(t *testing.T) {
			wis := tc.wis
			f := newCoverage5Table(t, srd521.DetectThoughtsSpell)
			f.pouch(1)
			f.exec(`UPDATE npcs SET hp=13,properties=jsonb_set(properties,'{srd521_target}',$2::jsonb) WHERE id=$1`, f.target, rosterRuling(t, f.actor, srd521.FoeSkeleton, 5))
			f.spellRuled(f.target)
			monster, _, err := srd521.FoeRecord(srd521.FoeSkeleton)
			f.must(err)
			f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,wisdom_save_modifier}',to_jsonb($2::int)) WHERE id=$1`, f.target, monster.Abilities["wis"].Save)
			sense := map[string]any{"profile": "sense-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": f.location(), "hidden": false, "distance_feet": 5, "direction": "east", "barrier": "none", "sense": "thoughts", "kind": "language"}
			f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_sense}',$2::jsonb) WHERE id=$1`, f.target, encodeJSON(t, sense))
			f.act(combat.EncounterStart, "", f.target, 18, 1)
			eng := f.featureEngine()
			const secret = "Fear of a secret door is foremost."
			author := func(deep string, attempt bool) {
				t.Helper()
				f.must(eng.SetSurfaceThought(context.Background(), f.campaign, testUserID, f.actor, game.SurfaceThoughtRuling{Target: f.target, Text: "A surface thought.", DeepText: deep, AttemptArcana: attempt}))
			}
			if err := eng.SetSurfaceThought(context.Background(), f.campaign, uuid.New(), f.actor, game.SurfaceThoughtRuling{Target: f.target, Text: "Foreign", DeepText: secret}); err == nil {
				t.Fatal("foreign author accepted")
			}
			author(secret, true)
			first := f.cast("detect-thoughts:read", 2)
			if !first.Available {
				t.Fatalf("initial %+v", first)
			}
			f.roll(f.request(first, first.Targets[0].ID))
			f.refused(castIntent("detect-thoughts:probe", 0), "next turn")
			f.endTurnAnyway()
			other := f.thoughts("A different known creature", "language", "none", 5)
			f.spellRuled(other)
			f.must(eng.SetSurfaceThought(context.Background(), f.campaign, testUserID, f.actor, game.SurfaceThoughtRuling{Target: other, Text: "Other thought", DeepText: "Other reasoning"}))
			f.refused(castIntent("detect-thoughts:probe", 0), "same known creature")
			author(secret, true)
			p := f.cast("detect-thoughts:probe", 0)
			if !p.Available || len(p.Targets) != 1 || strings.Contains(string(encodeJSON(t, p)), secret) || p.Targets[0].ID == f.target {
				t.Fatalf("probe %+v", p)
			}
			terminal, err := eng.PreviewSpellCohort(engine.WithActor(context.Background(), f.actor), f.campaign, "detect-thoughts:probe", 0)
			if err != nil || !terminal.Available || terminal.ExpectedRevision != p.ExpectedRevision {
				t.Fatalf("terminal %+v %v", terminal, err)
			}
			req := f.request(p, p.Targets[0].ID)
			f.rollsBack(req, []int{wis}, actionStages...)
			req, res := f.races(req, wis)
			f.replays(req, res)
			r := receiptAs[srd521.CohortCastReceipt](t, res)
			if r.SlotLevel != 0 || len(r.Dice) != 1 || r.Dice[0] != wis || len(r.Results) != 1 || !strings.Contains(r.Results[0].Outcome, "knows you probed") || r.Results[0].TargetID != "" || strings.Contains(r.Results[0].Outcome, secret) != (wis == 3) || (r.After != nil) != (wis == 3) {
				t.Fatalf("receipt %+v", r)
			}
			if f.number(`SELECT count(*) FROM player_characters WHERE id=$1 AND stats#>>'{srd521_thought_attention,aware}'='true'`, f.actor) != 1 {
				t.Fatal("awareness missing")
			}
			if n := f.number(`SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND (llm_response LIKE '%'||$2||'%' OR tool_calls::text LIKE '%'||$2||'%')`, f.campaign, secret); n != 0 {
				t.Fatal("public history exposed deep thought")
			}
			if wis == 3 {
				// The target's action uses the pinned Skeleton Intelligence modifier;
				// it cannot attack in addition. First attempt fails, second succeeds.
				end := func(face int) *engine.TurnResult {
					return f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), face)
				}
				arcanaReq := f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil)
				f.rollsBack(arcanaReq, []int{3}, actionStages...)
				arcanaReq, arcanaResult := f.races(arcanaReq, 3)
				f.replays(arcanaReq, arcanaResult)
				if f.concentrationOf() == nil || f.number(`SELECT (stats#>>'{srd521_thought_attention,arcana,die}')::int FROM player_characters WHERE id=$1`, f.actor) != 3 || f.number(`SELECT (stats#>>'{srd521_thought_attention,arcana,total}')::int FROM player_characters WHERE id=$1`, f.actor) != 3+monster.Abilities["int"].Modifier {
					t.Fatal("failed Arcana incorrectly ended spell")
				}
				if tc.shift {
					// A Magic action to sense shifts attention. The formerly
					// aware creature cannot use a special Arcana check now.
					p := f.cast("detect-thoughts:sense", 0)
					f.roll(f.request(p, f.actor))
					if f.number(`SELECT count(*) FROM player_characters WHERE id=$1 AND stats ? 'srd521_thought_attention'`, f.actor) != 0 {
						t.Fatal("attention not cleared")
					}
					f.endTurnAnyway()
					if f.concentrationOf() == nil {
						t.Fatal("old target ended shifted concentration")
					}
					return
				}
				end(20)
				if f.concentrationOf() != nil || f.number(`SELECT (stats#>>'{srd521_thought_attention,arcana,die}')::int FROM player_characters WHERE id=$1`, f.actor) != 20 {
					t.Fatal("successful actual target action did not end spell")
				}
			}
		})
	}
}
