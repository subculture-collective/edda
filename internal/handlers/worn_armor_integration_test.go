//go:build integration

package handlers_test

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// A record with no bound Armor Class puts on and takes off what its class is
// trained in, and the sheet follows.
func TestIntegrationWornArmorByClass(t *testing.T) {
	for _, c := range []struct {
		class, order, armor string
		unarmored, armored  int
		don, doff           int
		shield              bool
		// untrained is worn too, with its Armor Class and its penalty.
		untrained, penalty string
		untrainedAC        int
	}{
		{class: "ranger", armor: "half-plate-armor", unarmored: 12, armored: 17, don: 300, doff: 60, shield: true, untrained: "chain-mail", penalty: "You have no training with Chain Mail: you have Disadvantage on every D20 Test that uses Strength or Dexterity, and you can't cast spells.", untrainedAC: 16},
		{class: "paladin", armor: "plate-armor", unarmored: 12, armored: 18, don: 600, doff: 300, shield: true},
		{class: "cleric", order: "protector", armor: "chain-mail", unarmored: 12, armored: 16, don: 600, doff: 300, shield: true},
		{class: "rogue", armor: "studded-leather-armor", unarmored: 12, armored: 14, don: 60, doff: 60, untrained: "shield", penalty: "Your Shield gives no Armor Class: you have no training with Shields.", untrainedAC: 12},
	} {
		t.Run(c.class, func(t *testing.T) {
			ctx := context.Background()
			f := newResourceTable(t, c.class, 1, 14)
			f.exec(`UPDATE player_characters SET stats=stats #- '{srd521,features,armor_class}' WHERE id=$1`, f.actor)
			if c.order != "" {
				f.spend(map[string]any{"divine_order": c.order})
			}
			item := func(slug string) uuid.UUID {
				var id uuid.UUID
				f.must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,quantity,properties) VALUES($1,$2,$3,'armor','common',false,1,jsonb_build_object('srd521_id',$3::text)) RETURNING id`, f.campaign, f.actor, slug).Scan(&id))
				return id
			}
			clock := func() int {
				now, err := game.ReadSpellClock(ctx, testPool, f.campaign)
				f.must(err)
				return now
			}
			ac := func() int { return f.sheet().Defenses["armor-class"].Value }
			stages := append([][2]string{{"items", "UPDATE"}, {"campaign_time", "UPDATE"}}, actionStages...)
			// change confirms one don or doff after checking that nothing is
			// saved on a failed write, and replays it.
			change := func(kind string, id uuid.UUID, seconds, want int) {
				t.Helper()
				before := clock()
				request := f.request(f.previewIntent(game.ActionIntent{Kind: kind, EntryID: id.String()}), uuid.Nil)
				f.rollsBack(request, nil, stages...)
				result, err := f.featureEngine().ConfirmAction(ctx, f.campaign, request)
				f.must(err)
				if r := receiptAs[srd521.EquipmentReceipt](t, result); r.TimeAfter-r.TimeBefore != seconds || r.ACAfter != want || clock() != before+seconds || ac() != want {
					t.Fatalf("%s: receipt %+v clock %d AC %d", kind, r, clock()-before, ac())
				}
				var agrees bool
				f.must(testPool.QueryRow(ctx, `SELECT i.equipped = CASE WHEN i.name='shield' THEN (p.stats#>>'{srd521,shield}')::boolean ELSE p.stats#>>'{srd521,armor}'=i.name END FROM items i JOIN player_characters p ON p.id=i.player_character_id WHERE i.id=$1`, id).Scan(&agrees))
				if !agrees {
					t.Fatalf("%s: item and build disagree", kind)
				}
				f.replays(request, result)
			}

			if got := ac(); got != c.unarmored {
				t.Fatalf("unarmored AC %d", got)
			}
			if c.untrained != "" {
				piece := item(c.untrained)
				seconds := map[bool][2]int{true: {6, 6}, false: {600, 300}}[c.untrained == "shield"]
				change(srd521.EquipmentEquip, piece, seconds[0], c.untrainedAC)
				if got := f.sheet().ArmorPenalties; !slices.Contains(got, c.penalty) {
					t.Fatalf("penalties %v", got)
				}
				change(srd521.EquipmentRemove, piece, seconds[1], c.unarmored)
				if got := f.sheet().ArmorPenalties; len(got) != 0 {
					t.Fatalf("penalties after taking it off: %v", got)
				}
			}
			suit := item(c.armor)
			change(srd521.EquipmentEquip, suit, c.don, c.armored)
			f.refused(game.ActionIntent{Kind: srd521.EquipmentEquip, EntryID: item("leather-armor").String()}, "Take off the armor")
			if c.shield {
				shield := item("shield")
				change(srd521.EquipmentEquip, shield, 6, c.armored+2)
				change(srd521.EquipmentRemove, shield, 6, c.armored)
			}
			change(srd521.EquipmentRemove, suit, c.doff, c.unarmored)
		})
	}
}
