//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

var fighterWeapons = []string{"Dagger", "Longsword", "Sickle", "Warhammer", "Greataxe", "Rapier", "Greatsword"}

func TestIntegrationFighterMasteryTierChoices(t *testing.T) {
	for _, tc := range []struct{ level, count int }{{1, 3}, {4, 4}, {10, 5}, {16, 6}} {
		f := newFighterTable(t, tc.level)
		f.exec(`UPDATE player_characters SET stats=stats||'{"srd521_creation":{"sentinel":"keep"}}'::jsonb WHERE id=$1`, f.actor)
		selection := strings.Join(fighterWeapons[:tc.count], ">")
		intent := game.ActionIntent{Kind: srd521.FighterMasteryChoice, EntryID: selection}
		state := campaignSnapshot(t, f.campaign)
		p := f.previewIntent(intent)
		terminal, err := f.featureEngine().PreviewRest(t.Context(), f.campaign, srd521.FighterMasteryChoice+"+"+selection)
		f.must(err)
		if !p.Available || !terminal.Available || terminal.ExpectedRevision != p.ExpectedRevision || !slices.Contains(p.SourceIDs, srd521.FighterMasterySource) || campaignSnapshot(t, f.campaign) != state {
			t.Fatalf("Fighter %d web/TUI: %+v %+v", tc.level, p, terminal)
		}
		for _, bad := range []string{strings.Join(fighterWeapons[:tc.count-1], ">"), selection + ">Greatsword", strings.Replace(selection, "Longsword", "Dagger", 1), strings.Replace(selection, "Longsword", "Unarmed Strike", 1)} {
			if f.previewIntent(game.ActionIntent{Kind: srd521.FighterMasteryChoice, EntryID: bad}).Available {
				t.Fatalf("Fighter %d admitted %q", tc.level, bad)
			}
		}
		f.refused(game.ActionIntent{Kind: srd521.RangerMasteryChoice, EntryID: "Dagger>Longsword"}, "requires your Ranger level")
		req := f.request(p, uuid.Nil)
		foreign := req
		foreign.Intent.ActorID, foreign.ActionID = uuid.New(), uuid.New()
		if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, foreign); err != engine.ErrActionRefresh {
			t.Fatalf("foreign: %v", err)
		}
		f.rollsBack(req, nil, actionStages...)
		req, result := f.races(req)
		f.replays(req, result)
		if f.number(`SELECT jsonb_array_length(stats#>'{srd521_creation,weapon_mastery}') FROM player_characters WHERE id=$1`, f.actor) != tc.count ||
			f.number(`SELECT ((stats#>>'{srd521_creation,sentinel}')='keep')::int FROM player_characters WHERE id=$1`, f.actor) != 1 {
			t.Fatal("wrong Fighter count or unrelated creation marker lost")
		}
		if f.previewIntent(intent).Available {
			t.Fatal("initial choice reopened")
		}
	}
}

func TestIntegrationFighterMasteryCompletedRestAndAttack(t *testing.T) {
	f := newFighterTable(t, 4)
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.FighterMasteryChoice, EntryID: "Dagger>Longsword>Sickle>Warhammer"}), uuid.Nil))
	for _, i := range []game.ActionIntent{
		{Kind: srd521.ShortRest, EntryID: "+weapon-mastery=Dagger>Greatsword"},
		{Kind: srd521.LongRest, EntryID: "stopped-after-1+weapon-mastery=Dagger>Greatsword"},
		{Kind: srd521.LongRest, EntryID: "+weapon-mastery=Dagger>Longsword"},
		{Kind: srd521.LongRest, EntryID: "+weapon-mastery=Dagger>Greatsword>Sickle"},
		{Kind: srd521.LongRest, EntryID: "+weapon-mastery=Dagger>Greatsword+weapon-mastery=Sickle>Rapier"},
	} {
		if f.previewIntent(i).Available {
			t.Fatalf("invalid swap: %+v", i)
		}
	}
	i := game.ActionIntent{Kind: srd521.LongRest, EntryID: "+weapon-mastery=Dagger>Greatsword"}
	p := f.previewIntent(i)
	terminal, err := f.featureEngine().PreviewRest(t.Context(), f.campaign, "rest-long+weapon-mastery=Dagger>Greatsword")
	f.must(err)
	if !terminal.Available || terminal.ExpectedRevision != p.ExpectedRevision {
		t.Fatalf("rest terminal parity: %+v", terminal)
	}
	req := f.request(p, uuid.Nil)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	rest := receiptAs[srd521.EffectReceipt](t, result)
	want := []string{"Greatsword", "Longsword", "Sickle", "Warhammer"}
	if !slices.Equal(rest.WeaponMastery, want) || !slices.Contains(rest.SourceIDs, srd521.FighterMasterySource) || rest.Recharge == nil || rest.Recharge.Event != srd521.LongRestCompleted {
		t.Fatalf("rest: %+v", rest)
	}
	great := f.equip("greatsword", "Greatsword")
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, great.String(), f.target, 18, 1)
	gr := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, great.String(), f.target, 2))
	if gr.Mastery == nil || gr.Mastery.Property != srd521.MasteryGraze || !gr.Mastery.Applied {
		t.Fatalf("qualified property's actual execution: %+v", gr)
	}
}
