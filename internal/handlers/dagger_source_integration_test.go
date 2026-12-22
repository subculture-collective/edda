//go:build integration

package handlers_test

import (
	"fmt"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationExplicitDaggerDrawThrow(t *testing.T) {
	for _, tc := range []struct {
		feet, modifier, damage int
		ability                string
		dice                   []int
	}{
		{20, 4, 6, "dexterity", []int{15, 4}},
		{21, 3, 5, "strength", []int{15, 14, 4}},
		{61, 0, 0, "dexterity", nil},
	} {
		t.Run(fmt.Sprintf("%d-%s", tc.feet, tc.ability), func(t *testing.T) {
			f := newResourceTable(t, "warlock", 1, 16)
			f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,strength}','12') WHERE id=$1`, f.actor)
			f.monkWolfFoe(tc.feet)
			f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
			f.act(combat.EncounterStart, "", f.target, 18, 1)
			dagger := f.equip("dagger", "Dagger")
			f.exec(`UPDATE items SET equipped=false WHERE id=$1`, dagger)
			f.refused(attackIntent(dagger, "finesse-"+tc.ability), "reaches 5 feet")
			f.refused(attackIntent(dagger, "throw", "finesse-strength", "finesse-dexterity"), "")
			f.refused(attackIntent(uuid.New(), "throw", "finesse-dexterity"), "a weapon you own")
			intent := attackIntent(dagger, "throw", "finesse-"+tc.ability)
			p := f.previewIntent(intent)
			terminal, err := f.featureEngine().PreviewWeaponAttack(t.Context(), f.campaign, dagger, "throw+finesse-"+tc.ability)
			if err != nil || terminal == nil || terminal.ExpectedRevision != p.ExpectedRevision || terminal.Available != p.Available {
				t.Fatalf("terminal parity: %+v %v", terminal, err)
			}
			if tc.dice == nil {
				if p.Available && (len(p.Targets) != 1 || !strings.Contains(p.Targets[0].UnavailableReason, "range")) {
					t.Fatalf("61-foot target available: %+v", p)
				}
				return
			}
			if !p.Available || p.Modifier == nil || p.Modifier.Value != tc.modifier || !strings.Contains(strings.Join(p.Options, " "), "You draw the Dagger as part of this throw") {
				t.Fatalf("preview: %+v", p)
			}
			q := f.request(p, f.target)
			before := campaignSnapshot(t, f.campaign)
			different := q
			different.ActionID = uuid.New()
			otherAbility := "strength"
			if tc.ability == "strength" {
				otherAbility = "dexterity"
			}
			different.Intent.EntryID = dagger.String() + "+throw+finesse-" + otherAbility
			if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, different); err == nil || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("substituted attack ability under stale preview: %v", err)
			}
			foreign := q
			foreign.ActionID = uuid.New()
			foreign.TargetID = uuid.New()
			if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, foreign); err == nil || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("foreign target accepted: %v", err)
			}
			f.rollsBack(q, tc.dice, actionStages[1:]...)
			q, result := f.races(q, tc.dice...)
			r := receiptAs[srd521.AttackReceipt](t, result)
			if r.Damage != tc.damage || r.DamageType != "piercing" || r.Modifier.Value != tc.modifier || r.Mastery != nil || f.number(`SELECT COALESCE((properties->>'srd521_thrown')::int,0) FROM items WHERE id=$1`, dagger) != 1 {
				t.Fatalf("Dagger receipt: %+v", r)
			}
			if f.number(`SELECT equipped::int FROM items WHERE id=$1`, dagger) != 0 {
				t.Fatal("drawing to throw must not leave the item equipped")
			}
			f.replays(q, result)
		})
	}
}

func TestIntegrationDaggerDrawNeedsKnownFreeHand(t *testing.T) {
	f := newResourceTable(t, "warlock", 1, 16)
	f.monkWolfFoe(20)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	dagger := f.equip("dagger", "Dagger")
	f.exec(`UPDATE items SET equipped=false WHERE id=$1`, dagger)
	f.alsoEquip("sickle", "Sickle")
	f.alsoEquip("sickle", "Second Sickle")
	f.refused(attackIntent(dagger, "throw", "finesse-dexterity"), "Both of your hands are full with Second Sickle and Sickle")
}
