//go:build integration

package handlers_test

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationHunterOwnedChoices(t *testing.T) {
	f := newResourceTable(t, "ranger", 7, 8)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,skills}','["athletics","perception","stealth","survival"]'),'{srd521,features,subclass}','"hunter"') WHERE id=$1`, f.actor)
	read := func(key, want string) bool {
		return f.number(`SELECT (COALESCE(stats#>>ARRAY['srd521','features',$2::text],'')=$3)::int FROM player_characters WHERE id=$1`, f.actor, key, want) == 1
	}
	check := func(kind, entry string, available bool) *game.ActionPreview {
		t.Helper()
		before := campaignSnapshot(t, f.campaign)
		p := f.previewIntent(game.ActionIntent{Kind: kind, EntryID: entry})
		if p.Available != available || campaignSnapshot(t, f.campaign) != before {
			t.Fatalf("%s %s available=%t: %+v", kind, entry, available, p)
		}
		return p
	}
	owned := func(kind, entry, key, want string) {
		t.Helper()
		req := f.request(check(kind, entry, true), uuid.Nil)
		f.rollsBack(req, nil, actionStages...)
		req, result := f.races(req)
		if kind == srd521.HunterChoice {
			r := receiptAs[srd521.HunterChoiceChange](t, result)
			if r.Before != "" || r.After != want || r.Source == "" {
				t.Fatalf("initial source receipt: %+v", r)
			}
		} else {
			r := receiptAs[srd521.EffectReceipt](t, result)
			if r.HunterChoice == nil || r.HunterChoice.Before == "" || r.HunterChoice.After != want || r.Recharge == nil {
				t.Fatalf("missing completed rest source receipt: %+v", r)
			}
		}
		if !read(key, want) {
			t.Fatalf("%s: want %q", key, want)
		}
		f.replays(req, result)
	}
	check(srd521.ShortRest, "+hunter=horde-breaker", false)
	owned(srd521.HunterChoice, "colossus-slayer", "hunters_prey", "colossus-slayer")
	owned(srd521.HunterChoice, "escape-the-horde", "defensive_tactics", "escape-the-horde")
	check(srd521.HunterChoice, "horde-breaker", false)
	check(srd521.ShortRest, "+hunter=colossus-slayer", false)
	check(srd521.LongRest, "stopped-after-1+hunter=multiattack-defense", false)
	check(srd521.ShortRest, "+hunter=horde-breaker+hunter=multiattack-defense", false)
	owned(srd521.ShortRest, "+hunter=horde-breaker", "hunters_prey", "horde-breaker")
	owned(srd521.LongRest, "+hunter=multiattack-defense", "defensive_tactics", "multiattack-defense")
	if !read("hunters_prey", "horde-breaker") {
		t.Fatal("defense swap touched prey")
	}
}
