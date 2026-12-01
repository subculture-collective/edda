//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func (f *featureTable) windowOpen() bool {
	return f.number(`SELECT (stats ? 'srd521_heroic_window')::int FROM player_characters WHERE id=$1`, f.actor) == 1
}

func (f *featureTable) holdsHeroic() bool {
	return f.number(`SELECT COALESCE((stats->>'srd521_heroic_inspiration')::boolean,false)::int FROM player_characters WHERE id=$1`, f.actor) == 1
}

func (f *featureTable) giveHeroic() {
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_heroic_inspiration}','true'::jsonb) WHERE id=$1`, f.actor)
}

func TestIntegrationHeroicInspirationRerollsTheJustRolledD20(t *testing.T) {
	f := newFeatureTable(t, "barbarian2")
	wisdom := game.ActionIntent{Kind: srd521.AbilityCheck, Ability: "wisdom"}
	heroic := func(choice string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.HeroicInspiration, EntryID: choice}
	}

	// Without Heroic Inspiration a roll opens no window and the action is closed.
	f.roll(f.request(f.previewIntent(wisdom), uuid.Nil), 12)
	if f.windowOpen() {
		t.Fatal("a window opened without Heroic Inspiration")
	}
	f.refused(heroic(srd521.HeroicUse), "Heroic Inspiration needs")

	// Holding it opens an immediate window for the roll just made, with the DC
	// and outcome still undisclosed.
	f.giveHeroic()
	first := receiptAs[srd521.CheckReceipt](t, f.roll(f.request(f.previewIntent(wisdom), uuid.Nil), 17))
	if !f.windowOpen() || first.DC != nil || first.Outcome != "unknown" || !f.holdsHeroic() {
		t.Fatalf("window=%t receipt %+v", f.windowOpen(), first)
	}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(heroic(srd521.HeroicUse))
	if !p.Available || len(p.Costs) != 1 || p.Costs[0].ResourceID != "heroic-inspiration" || !strings.Contains(strings.Join(p.Options, " "), "even if it is lower") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	f.refused(heroic("reroll-everything"), "Heroic Inspiration needs")
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, []int{2}, actionStages[1:]...)
	request, result := f.races(request, 2)
	used := receiptAs[srd521.HeroicReceipt](t, result)
	// The new face counts although it is lower; the original is kept in the receipt.
	if used.OriginalDie != 17 || used.ReplacementDie != 2 || used.Final.Total != first.Total-15 || used.Original.Total != first.Total || used.Final.Dice[0].Value != 2 || used.HeldAfter {
		t.Fatalf("use: %+v", used)
	}
	if f.holdsHeroic() || f.windowOpen() {
		t.Fatal("using it left the flag or window behind")
	}
	f.replays(request, result)
	f.refused(heroic(srd521.HeroicUse), "Heroic Inspiration needs")
}

func TestIntegrationHeroicInspirationEndsWithTheNextActionOrADecline(t *testing.T) {
	f := newFeatureTable(t, "barbarian2")
	f.giveHeroic()
	wisdom := game.ActionIntent{Kind: srd521.AbilityCheck, Ability: "wisdom"}
	heroic := func(choice string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.HeroicInspiration, EntryID: choice}
	}

	// Another confirmed roll replaces the window, and the earlier die is gone.
	f.roll(f.request(f.previewIntent(wisdom), uuid.Nil), 9)
	stale := f.request(f.previewIntent(heroic(srd521.HeroicUse)), uuid.Nil)
	f.roll(f.request(f.previewIntent(wisdom), uuid.Nil), 14)
	f.faces.faces, f.faces.calls = []int{3}, 0
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, stale); err == nil || f.faces.calls != 0 {
		t.Fatalf("a stale window rolled: %v calls=%d", err, f.faces.calls)
	}
	// The newest roll is the one the window now holds.
	p := f.previewIntent(heroic(srd521.HeroicUse))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "(14)") {
		t.Fatalf("newest: %+v", p)
	}

	// Declining closes the window, rolls nothing and keeps the flag.
	decline := f.roll(f.request(f.previewIntent(heroic(srd521.HeroicDecline)), uuid.Nil))
	kept := receiptAs[srd521.HeroicReceipt](t, decline)
	if kept.ReplacementDie != 0 || !kept.HeldAfter || !f.holdsHeroic() || f.windowOpen() || kept.Final.Total != kept.Original.Total {
		t.Fatalf("decline: %+v", kept)
	}
	f.refused(heroic(srd521.HeroicDecline), "Heroic Inspiration needs")

	// A roll with Advantage has two dice, so no registered adapter covers it.
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.SavingThrow, Ability: "dexterity"}), f.actor), 4, 17)
	if f.windowOpen() {
		t.Fatal("a two-die roll opened a window")
	}
}
