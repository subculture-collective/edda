//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationExtendedOwnedDurations(t *testing.T) {
	for _, spell := range []string{"magic-weapon", "feather-fall"} {
		t.Run(spell, func(t *testing.T) {
			f := newMetamagicTable(t, []string{"extended-spell", "distant-spell", "subtle-spell", "quickened-spell"}, spell)
			slot, target := 2, f.weapon
			var fall string
			if spell == "feather-fall" {
				f.refused(castIntent(spell+"+extended-spell", 1), "falling")
				slot, target = 1, f.actor
				fall = uuid.NewString()
				f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_fall}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, map[string]any{"id": fall, "height_feet": 900, "landing": "solid", "flying": false, "onto_creature": false, "fall_prevention": false}))
			} else {
				f.exec(`UPDATE items SET properties=jsonb_set(properties,'{srd521_magical}','false') WHERE id=$1`, target)
			}
			p := f.cast(spell+"+extended-spell", slot)
			if !p.Available || !strings.Contains(strings.Join(p.Options, " "), map[string]string{"magic-weapon": "2 hours", "feather-fall": "1,200 feet"}[spell]) {
				t.Fatalf("preview %+v", p)
			}
			request := f.request(p, target)
			if spell == "feather-fall" {
				request.TargetID, request.TargetIDs = uuid.Nil, []uuid.UUID{target}
			}
			f.rollsBack(request, nil, actionStages...)
			request, result := f.races(request)
			f.replays(request, result)
			r := receiptAs[srd521.CohortCastReceipt](t, result)
			if r.Metamagic.Cost("extended-spell") != 1 || r.After != nil || f.sorceryPoints() != "9/10" {
				t.Fatalf("cast %+v points %s", r, f.sorceryPoints())
			}
			if spell == "feather-fall" {
				p := f.previewIntent(game.ActionIntent{Kind: srd521.FallResolve, EntryID: fall})
				got := receiptAs[srd521.FallReceipt](t, f.roll(f.request(p, uuid.Nil)))
				if !got.FeatherFall || got.Damage != 0 || len(got.Dice) != 0 {
					t.Fatalf("fall %+v", got)
				}
			} else {
				var raw []byte
				if err := testPool.QueryRow(t.Context(), `SELECT properties FROM items WHERE id=$1`, target).Scan(&raw); err != nil {
					t.Fatal(err)
				}
				if game.MagicWeaponBonus(raw, r.TimeAfter+3600) != 1 || game.MagicWeaponBonus(raw, r.TimeAfter+7199) != 1 || game.MagicWeaponBonus(raw, r.TimeAfter+7200) != 0 {
					t.Fatalf("item %s", raw)
				}
			}
		})
	}
}
