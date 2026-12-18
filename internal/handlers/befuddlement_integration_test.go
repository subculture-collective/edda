//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationBefuddlementMagicBlock(t *testing.T) {
	for _, tc := range []struct {
		name, foe    string
		save, damage int
		blocked      bool
	}{
		{"failed-cultist", srd521.FoeCultistFanatic, 1, 120, true},
		{"success-cultist", srd521.FoeCultistFanatic, 20, 60, false},
		{"failed-priest", srd521.FoePriestAcolyte, 1, 10, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newWarlockTable(t, 15, map[string]any{"mystic_arcanum": []string{srd521.CircleOfDeathSpell, srd521.FingerOfDeathSpell, srd521.BefuddlementSpell}}, "eldritch-blast")
			f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
			f.rosterFoe(tc.foe)
			f.spellRuled(f.target)
			initial, damageDie := 200, 12
			if tc.foe == srd521.FoePriestAcolyte {
				initial, damageDie = 11, 1
				f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target}',$2::jsonb) WHERE id=$1`, f.target, rosterRuling(t, f.actor, tc.foe, 30))
				f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,distance_feet}','30') WHERE id=$1`, f.target)
			}
			f.exec(`UPDATE npcs SET hp=$2 WHERE id=$1`, f.target, initial)
			spell := srd521.BefuddlementSpell + ":" + srd521.CohortArcanum
			intent := game.ActionIntent{Kind: srd521.SpellCast, EntryID: spell, SlotLevel: 8}
			f.refused(intent, "active one-foe encounter")
			f.act(combat.EncounterStart, "", f.target, 18, 1)
			before := campaignSnapshot(t, f.campaign)
			p := f.previewIntent(intent)
			if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.target || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "mystic-arcanum-8", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("preview %+v", p)
			}
			req := f.request(p, f.target)
			faces := append(slices.Repeat([]int{damageDie}, 10), tc.save)
			f.rollsBack(req, faces, actionStages...)
			req, result := f.races(req, faces...)
			receipt := receiptAs[srd521.CohortCastReceipt](t, result)
			if receipt.BefuddlementSave == nil || receipt.BefuddlementSave.Success == tc.blocked || !slices.Equal(receipt.BefuddlementSave.Dice, []int{tc.save}) || receipt.Total != 10*damageDie || !slices.Equal(receipt.Dice, slices.Repeat([]int{damageDie}, 10)) || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != initial-tc.damage || f.ledger().ArcanumEightSpent != 1 || f.ledger().PactSlotsSpent != 0 {
				t.Fatalf("cast %+v ledger %+v", receipt, f.ledger())
			}
			f.replays(req, result)
			var raw []byte
			f.must(testPool.QueryRow(t.Context(), `SELECT properties->'srd521_befuddlement' FROM npcs WHERE id=$1`, f.target).Scan(&raw))
			if tc.blocked {
				var effect game.BefuddlementEffect
				if json.Unmarshal(raw, &effect) != nil || effect.CastID != req.ActionID || effect.TargetID != f.target || effect.CasterID != f.actor || !strings.Contains(receipt.Results[0].Outcome, "cannot cast spells or take the Magic action") {
					t.Fatalf("effect %s receipt %+v", raw, receipt)
				}
			} else if len(raw) != 0 || !strings.Contains(receipt.Results[0].Outcome, "no new Magic restriction") {
				t.Fatalf("success effect %s", raw)
			}
			if tc.blocked {
				// A forged source UUID that has no committed failed-save receipt must
				// never be treated as an authorized effect. Restore the actual record.
				f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_befuddlement,cast_id}',to_jsonb($2::text)) WHERE id=$1`, f.target, uuid.NewString())
				if _, err := game.ReadEncounter(t.Context(), testPool, f.campaign); err == nil {
					t.Fatal("forged failed-save source accepted")
				}
				f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_befuddlement}',$2::jsonb) WHERE id=$1`, f.target, raw)
			}
			// ReadEncounter rehydrates the private source even after the cast receipt
			// was saved; public next-turn projection exposes no raw source/caster ID.
			enc := f.encounter()
			public, _ := json.Marshal(enc.Public())
			if strings.Contains(string(public), "BefuddlementCast") || strings.Contains(string(public), req.ActionID.String()) || len(game.BefuddlementRevision(enc)) != btoi(tc.blocked) {
				t.Fatalf("encounter projection %s", public)
			}
			p = f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn})
			if !p.Available {
				t.Fatal(p.Reason)
			}
			if tc.blocked && (strings.Contains(strings.Join(p.Options, " "), "casts Hold Person") || !strings.Contains(strings.Join(p.Options, " "), "Befuddlement prevents")) {
				t.Fatalf("blocked preview %+v", p)
			}
			// Failed save: no spell roll or spent use, ordinary weapon attack.
			// Success: actual Cultist casts Hold Person and spends its daily use.
			turnReq := f.request(p, uuid.Nil)
			turnFaces := []int{3}
			if tc.blocked && tc.foe == srd521.FoeCultistFanatic {
				turnFaces = []int{15, 3, 3, 3}
			}
			turn := f.roll(turnReq, turnFaces...)
			enc = f.encounter()
			foe := enc.FocusFoe()
			if tc.blocked {
				if foe.UseSpent(srd521.FoeHoldPerson) || foe.UseSpent(srd521.FoeHealingWord) || enc.FoeSpellPending() || strings.Contains(turn.Narrative, "casts Hold Person") || strings.Contains(turn.Narrative, "casts Healing Word") || (!strings.Contains(turn.Narrative, "Pact Blade") && !strings.Contains(turn.Narrative, "Radiant") && !strings.Contains(turn.Narrative, "Mace")) {
					t.Fatalf("blocked ordinary turn %s actor %+v", turn.Narrative, foe)
				}
			} else if !foe.UseSpent(srd521.FoeHoldPerson) || !strings.Contains(turn.Narrative, "casts Hold Person") {
				t.Fatalf("success ordinary casting %s", turn.Narrative)
			}
			f.replays(turnReq, turn)
		})
	}
}
func btoi(v bool) int {
	if v {
		return 1
	}
	return 0
}
