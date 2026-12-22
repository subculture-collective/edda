//go:build integration

package handlers_test

import (
	"context"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"slices"
	"strings"
	"testing"
)

func TestIntegrationMysticArcanum1494(t *testing.T) {
	low := newWarlockTable(t, 10, map[string]any{}, "eldritch-blast")
	low.refused(warlockChoice("arcanum/true-seeing"), "level 11")
	f := newWarlockTable(t, 16, map[string]any{"pact_slots_spent": 3}, "eldritch-blast")
	ctx := context.Background()
	f.openFoe()
	f.spellRuled(f.target)
	f.exec("UPDATE npcs SET hp=140 WHERE id=$1", f.target)
	f.exec("UPDATE items SET equipped=false WHERE player_character_id=$1", f.actor)
	f.refused(warlockChoice("arcanum/finger-of-death"), "next Mystic Arcanum tier")
	f.refused(warlockChoice("arcanum/fireball"), "not a level")
	for i, id := range []string{"circle-of-death", "finger-of-death", "glibness", "power-word-kill"} {
		if i == 3 {
			f.refused(warlockChoice("arcanum/power-word-kill"), "next Mystic Arcanum tier")
			initial := f.request(f.previewIntent(warlockChoice("replace-arcanum/circle-of-death/true-seeing")), uuid.Nil)
			f.roll(initial)
			f.refused(warlockChoice("replace-arcanum/true-seeing/circle-of-death"), "already replaced")
			// The level gain needs a complete level 16 row, and takes level 17's
			// own prepared spell and Mystic Arcanum.
			f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,
 '{srd521,features}',(stats#>'{srd521,features}')||'{"subclass":"fiend-patron","invocations":["armor-of-shadows","eldritch-mind","devils-sight","misty-visions","mask-of-many-faces","pact-of-the-blade","thirsting-blade","witch-sight","eldritch-smite"]}'::jsonb),
 '{srd521,casting,spell_cohort,spells}','["eldritch-blast","chill-touch","mage-hand","minor-illusion","bane","charm-person","comprehend-languages","detect-magic","expeditious-retreat","hellish-rebuke","hex","hideous-laughter","hold-person","mind-spike","mirror-image","misty-step","counterspell"]'::jsonb) WHERE id=$1`, f.actor)
			advance := game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "fixed+spell/dispel-magic+arcanum/power-word-kill"}
			if f.previewIntent(advance).Available {
				t.Fatal("advanced without earned XP")
			}
			f.exec("UPDATE player_characters SET experience=$2 WHERE id=$1", f.actor, classLevelXP[17])
			ar := f.request(f.previewIntent(advance), uuid.Nil)
			ar, turn := f.races(ar)
			f.replays(ar, turn)
			if rec := receiptAs[srd521.AdvancementReceipt](t, turn); rec.Class != "warlock" || rec.LevelAfter != 17 || f.savedBuild().Features.ArcanumReplacedAt != 16 {
				t.Fatalf("own-level advancement %+v", rec)
			}
		}
		if i == 3 {
			continue // The level gain chose it.
		}
		entry := "arcanum/" + id
		if !slices.ContainsFunc(f.sheet().CreationChoices, func(c srd521.CreationChoice) bool { return c.Kind == srd521.ChooseWarlock && c.EntryID == entry }) {
			t.Fatalf("missing choice %s", entry)
		}
		p := f.previewIntent(warlockChoice(entry))
		req := f.request(p, uuid.Nil)
		if i == 0 {
			f.rollsBack(req, nil, choiceStages...)
		}
		req, turn := f.races(req)
		f.replays(req, turn)
		receipt := receiptAs[srd521.CreationChoiceReceipt](t, turn)
		if receipt.Warlock == nil || len(receipt.Warlock.Added) != 1 || receipt.Warlock.Added[0].Instance != fmt.Sprintf("level-%d", 11+2*i) || receipt.Warlock.Added[0].ID != id || !strings.Contains(strings.Join(receipt.SourceIDs, " "), "mystic-arcanum") {
			t.Fatalf("source receipt %+v", receipt)
		}
	}
	f.refused(warlockChoice("arcanum/circle-of-death"), "next Mystic Arcanum tier")
	ids := []string{"true-seeing", "finger-of-death", "glibness", "power-word-kill"}
	resource := func(i int) string { return fmt.Sprintf("mystic-arcanum-%d", 6+i) }
	for i := range ids {
		if f.resources(f.sheet())[resource(i)] != "1/1" {
			t.Fatal("independent resource missing", i)
		}
	}
	f.exec("INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Mushroom Powder','misc','common',1,jsonb_build_object('srd521_id',$3::text,'value_gp',25))", f.campaign, f.actor, srd521.MushroomPowderID)
	cases := []struct {
		id     string
		target uuid.UUID
		faces  []int
	}{{ids[0], f.actor, nil}, {ids[1], f.target, []int{3, 3, 3, 3, 3, 3, 3, 3}}, {ids[2], f.actor, nil}, {ids[3], f.target, nil}}
	for i, c := range cases {
		normal := castIntent(c.id, 6+i)
		f.refused(normal, "No level")
		cast := castIntent(c.id+":"+srd521.CohortArcanum, 6+i)
		p := f.previewIntent(cast)
		if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: resource(i), Amount: 1}) || slices.ContainsFunc(p.Costs, func(c game.ActionCost) bool { return strings.HasPrefix(c.ResourceID, "spell-slot-") }) {
			t.Fatalf("preview %+v", p)
		}
		req := f.request(p, c.target)
		req, res := f.races(req, c.faces...)
		f.replays(req, res)
		got := receiptAs[srd521.CohortCastReceipt](t, res)
		if got.SlotsBefore != got.SlotsAfter || !strings.Contains(strings.Join(got.SourceIDs, " "), "mystic-arcanum") {
			t.Fatalf("receipt %+v", got)
		}
		for j := range ids {
			want := "1/1"
			if j <= i {
				want = "0/1"
			}
			if f.resources(f.sheet())[resource(j)] != want {
				t.Fatalf("tier %d after cast %d", j, i)
			}
		}
		if f.ledger().PactSlotsSpent != 3 {
			t.Fatal("Arcanum spent Pact slot")
		}
		f.refused(cast, "since your last Long Rest")
	}
	f.refused(warlockChoice("replace-arcanum/true-seeing/finger-of-death"), "same level")
	replacement := "replace-arcanum/true-seeing/circle-of-death"
	p := f.previewIntent(warlockChoice(replacement))
	if !p.Available {
		t.Fatal(p.Reason)
	}
	req := f.request(p, uuid.Nil)
	f.rollsBack(req, nil, choiceStages...)
	req, turn := f.races(req)
	f.replays(req, turn)
	receipt := receiptAs[srd521.CreationChoiceReceipt](t, turn)
	if receipt.Warlock == nil || len(receipt.Warlock.Removed) != 1 || receipt.Warlock.Removed[0].ID != "true-seeing" || receipt.Warlock.Removed[0].Instance != "level-11" || len(receipt.Warlock.Added) != 1 || receipt.Warlock.Added[0].ID != "circle-of-death" || receipt.Warlock.Added[0].Instance != "level-11" {
		t.Fatalf("replacement provenance %+v", receipt)
	}
	got := f.savedBuild()
	if got.Features.ArcanumReplacedAt != 17 || !slices.Equal(got.Features.MysticArcanum, []string{"circle-of-death", "finger-of-death", "glibness", "power-word-kill"}) || got.Features.ArcanumSixSpent != 1 {
		t.Fatalf("replacement altered resource %+v", got.Features)
	}
	f.refused(warlockChoice("replace-arcanum/circle-of-death/true-seeing"), "already replaced")
	f.refused(castIntent("circle-of-death:"+srd521.CohortArcanum, 6), "since your last Long Rest")
	f.restOnce(game.ActionIntent{Kind: srd521.ShortRest})
	for i := range ids {
		if f.resources(f.sheet())[resource(i)] != "0/1" {
			t.Fatal("Short Rest restored arcanum", i)
		}
	}
	f.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	for i := range ids {
		if f.resources(f.sheet())[resource(i)] != "1/1" {
			t.Fatal("Long Rest did not restore arcanum", i)
		}
	}
	f.refused(warlockChoice("replace-arcanum/circle-of-death/true-seeing"), "already replaced")
	if _, err := f.featureEngine().ConfirmAction(ctx, f.campaign, req); err != nil {
		t.Fatal("choice replay after rest", err)
	}
}
