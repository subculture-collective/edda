//go:build integration

package handlers_test

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationRangerMasteryOwnChoiceAndRest(t *testing.T) {
	f := newResourceTable(t, "ranger", 1, 8)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,skills}','["athletics","perception","stealth","survival"]'),'{srd521_creation}','{"sentinel":"keep"}') WHERE id=$1`, f.actor)
	check := func(kind, entry string, want bool) *game.ActionPreview {
		t.Helper()
		before := campaignSnapshot(t, f.campaign)
		p := f.previewIntent(game.ActionIntent{Kind: kind, EntryID: entry})
		if p.Available != want || campaignSnapshot(t, f.campaign) != before {
			t.Fatalf("%s %s: %+v", kind, entry, p)
		}
		return p
	}
	commit := func(kind, entry string) *srd521.EffectReceipt {
		t.Helper()
		req := f.request(check(kind, entry, true), uuid.Nil)
		f.rollsBack(req, nil, actionStages...)
		req, result := f.races(req)
		f.replays(req, result)
		if kind == srd521.LongRest {
			r := receiptAs[srd521.EffectReceipt](t, result)
			return &r
		}
		return nil
	}
	if list := check(srd521.RangerMasteryChoice, "list", false); len(list.Options) != 2 {
		t.Fatalf("missing inert weapon list: %+v", list)
	}
	check(srd521.RangerMasteryChoice, "Dagger>Dagger", false)
	check(srd521.RangerMasteryChoice, "Dagger>Unarmed Strike", false)
	check(srd521.LongRest, "+weapon-mastery=Dagger>Greatsword", false)
	commit(srd521.RangerMasteryChoice, "Dagger>Longsword")
	check(srd521.RangerMasteryChoice, "Dagger>Greatsword", false)
	check(srd521.LongRest, "+weapon-mastery=Dagger>Longsword", false)
	check(srd521.ShortRest, "+weapon-mastery=Dagger>Greatsword", false)
	check(srd521.LongRest, "stopped-after-1+weapon-mastery=Dagger>Greatsword", false)
	rest := commit(srd521.LongRest, "+weapon-mastery=Dagger>Greatsword")
	if !slices.Equal(rest.WeaponMastery, []string{"Greatsword", "Longsword"}) || !slices.Contains(rest.SourceIDs, srd521.RangerMasterySource) || rest.Recharge == nil || rest.Recharge.Event != srd521.LongRestCompleted {
		t.Fatalf("rest receipt %+v", rest)
	}
	if f.number(`SELECT ((stats#>>'{srd521_creation,sentinel}')='keep' AND (stats#>'{srd521_creation,weapon_mastery}')='["Greatsword","Longsword"]'::jsonb)::int FROM player_characters WHERE id=$1`, f.actor) != 1 {
		t.Fatal("saved kinds or unrelated creation field changed")
	}
	great := f.equip("greatsword", "Greatsword")
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, great.String(), f.target, 18, 1)
	attack := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, great.String(), f.target, 2))
	if attack.Mastery == nil || attack.Mastery.Property != srd521.MasteryGraze || !attack.Mastery.Applied || attack.Mastery.Damage <= 0 {
		t.Fatalf("real attack missing Graze: %+v", attack)
	}
}
