//go:build integration

package handlers_test

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestIntegrationTrueStrikeWeapon(t *testing.T) {
	f := newSorcererChoiceTable(t, 3, map[string]any{}, srd521.TrueStrikeSpell)
	f.openFoe()
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,distance_feet}','20') WHERE id=$1`, f.target)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,casting,verbal}','false'),'{srd521,casting,focus}','false') WHERE id=$1`, f.actor)
	sword := f.equip("longsword", "Longsword")
	f.refused(attackIntent(sword, "true-strike-radiant"), "proficiency")
	dagger := f.equip("dagger", "Dagger")
	normal := attackIntent(dagger, "true-strike-normal", "throw")
	base := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(f.previewIntent(normal), f.target), 15, 3))
	if base.DamageType != "piercing" || base.Damage != 6 || base.DamageModifier != 3 {
		t.Fatalf("native damage type %+v", base)
	}
	sling := f.equip("sling", "Sling")
	shot := attackIntent(sling, "true-strike-radiant")
	f.refused(shot, "ammunition")
	f.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Bullets','misc','common',3,'{"srd521_id":"bullets-sling"}')`, f.campaign, f.actor)
	f.refused(attackIntent(sling, "true-strike-radiant", "light"), "")
	f.exec(`UPDATE items SET properties=jsonb_set(properties,'{value_cp}','0') WHERE id=$1`, sling)
	f.refused(shot, "at least 1 CP")
	f.exec(`UPDATE items SET properties=properties-'value_cp' WHERE id=$1`, sling)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,somatic}','false') WHERE id=$1`, f.actor)
	f.refused(shot, "Somatic")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,somatic}','true') WHERE id=$1`, f.actor)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(shot)
	if !p.Available || p.Modifier == nil || p.Modifier.Value != 5 || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "magic-action", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview %+v", p)
	}
	req := f.request(p, f.target)
	f.rollsBack(req, []int{15, 3}, [2]string{"items", "UPDATE"}, [2]string{"npcs", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	req, res := f.races(req, 15, 3)
	f.replays(req, res)
	hit := receiptAs[srd521.AttackReceipt](t, res)
	if hit.DamageModifier != 3 || hit.Damage != 6 || hit.DamageType != "radiant" || !slices.Contains(hit.SourceIDs, srd521.SourceID(srd521.TrueStrikeSpell)) {
		t.Fatalf("hit %+v", hit)
	}
	if f.number(`SELECT quantity FROM items WHERE player_character_id=$1 AND properties->>'srd521_id'='bullets-sling'`, f.actor) != 2 {
		t.Fatal("didn't spend exactly one ammunition")
	}
	budget := f.encounter().Budget
	if budget.Action || budget.Attacks != 0 || budget.LightWeapon != "" || !budget.BonusAction {
		t.Fatalf("Magic cast incorrectly qualified Attack action economy: %+v", budget)
	}
	f.refused(attackIntent(sling, "true-strike-normal"), "")
}
