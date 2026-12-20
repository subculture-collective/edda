//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationIceStormGroupsKnownCharacterDamage(t *testing.T) {
	for _, tc := range []struct {
		name, resist   string
		faces          []int
		damage         int
		outcome        string
		resistPhysical bool
	}{
		{"secondary Cold is reduced", "cold", []int{3, 3, 3, 3, 3, 3, 3, 4, 20}, 14, "takes 4 (1d4) from cold damage, 12 to 8", false},
		{"unmatched Fire does not roll", "fire", []int{3, 3, 3, 3, 3, 3, 3, 20}, 18, "6 bludgeoning and 12 cold", false},
		{"small saved Cold reduced to zero", "cold", []int{1, 1, 1, 1, 1, 1, 20, 4, 20}, 1, "takes 4 (1d4) from cold damage, 2 to 0", false},
		{"both types mitigated to zero", "cold", []int{1, 1, 1, 1, 1, 1, 20, 4}, 0, "takes 4 (1d4) from cold damage, 2 to 0", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newCoverage7Table(t, srd521.IceStormSpell, "blur")
			var bram, cleric uuid.UUID
			f.must(testPool.QueryRow(t.Context(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,experience,status,current_location_id,abilities)
    SELECT campaign_id,user_id,'Bram',stats,hp,max_hp,level,experience,'active',current_location_id,abilities
    FROM player_characters WHERE id=$1 RETURNING id`, f.actor).Scan(&bram))
			const build = `{"srd521":{"class":"cleric","abilities":{"strength":10,"dexterity":12,"constitution":14,"intelligence":10,"wisdom":16,"charisma":10},"skills":["insight","religion"],"armor":"none","hit_dice":11,"casting":{"verbal":true,"somatic":true,"focus":true,"prepared":false,"shield_prepared":false,"slots":0,"spell_cohort":{"profile":"cleric-spell-cohort-isolated-v1","isolated_entitlement":true,"spells":["resistance"],"slots":[4,3,3,3,2,1,0,0,0]}}}}`
			f.must(testPool.QueryRow(t.Context(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,experience,status,current_location_id,abilities)
    SELECT campaign_id,user_id,'Mira',$2::jsonb,80,80,11,85000,'active',current_location_id,abilities
    FROM player_characters WHERE id=$1 RETURNING id`, f.actor, build).Scan(&cleric))
			prepare := func(actor uuid.UUID, entry string, slot int) *game.ActionPreview {
				c, pc, err := game.ReadActionSnapshot(t.Context(), testPool, f.campaign, actor, testUserID, false)
				f.must(err)
				a, err := game.PrepareStoredAction(t.Context(), testPool, c, pc, game.ActionIntent{ActorID: actor, Kind: srd521.SpellCast, EntryID: entry, SlotLevel: slot}, false)
				f.must(err)
				return a.Preview
			}

			f.ruleArea("ice-storm", 20, bram)
			before := campaignSnapshot(t, f.campaign)
			p := prepare(f.actor, "ice-storm", 4)
			if p.Available || strings.Contains(p.Reason, "Bram") || before != campaignSnapshot(t, f.campaign) {
				t.Fatalf("unruled area leaked or changed state: %+v", p)
			}
			ruled := map[string]any{"profile": "spell-target-v1", "actor_ids": []uuid.UUID{f.actor, cleric}, "location_id": f.location(), "hidden": false, "distance_feet": 0, "line_of_sight": true, "cover": "none", "willing": true}
			f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, bram, encodeJSON(t, ruled))
			f.roll(f.request(prepare(bram, "blur", 2), bram))
			f.roll(f.request(prepare(cleric, "resistance:"+tc.resist, 0), bram))

			if tc.resistPhysical {
				f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_resistances}','[{"id":"stonehide","damage_type":"bludgeoning","name":"Stone hide","origin":"srd-5.2.1:content/test","ends":"after this case"}]') WHERE id=$1`, bram)
			}
			before = campaignSnapshot(t, f.campaign)
			p = prepare(f.actor, "ice-storm", 4)
			if !p.Available || len(p.Targets) != 1 || !strings.Contains(p.Targets[0].Label, "Bram") || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-4", Amount: 1}) || before != campaignSnapshot(t, f.campaign) {
				t.Fatalf("known ruled owned character unavailable or preview mutated: %+v", p)
			}
			hp := f.number(`SELECT hp FROM player_characters WHERE id=$1`, bram)
			req := f.request(p, f.actor)
			f.rollsBack(req, tc.faces, actionStages...)
			req, result := f.races(req, tc.faces...)
			f.replays(req, result)
			c := receiptAs[srd521.CohortCastReceipt](t, result)
			wantChecks := 0
			if tc.damage > 0 {
				wantChecks = 1
			}
			if len(c.Dice) != 6 || len(c.Results) != 2 || c.Results[0].HPBefore == nil || c.Results[0].HPAfter == nil || *c.Results[0].HPBefore != hp || *c.Results[0].HPAfter != hp-tc.damage || !strings.Contains(c.Results[0].Outcome, tc.outcome) || strings.Count(strings.ToLower(c.Results[0].Outcome), "concentration") != wantChecks || f.number(`SELECT hp FROM player_characters WHERE id=$1`, bram) != hp-tc.damage || f.slotSpent(4) != 1 {
				t.Fatalf("not one damage event/slot/Concentration check (HP before=%d): %+v", hp, c)
			}
		})
	}
}
