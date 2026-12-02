//go:build integration

package handlers_test

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// newFeatTable stores the isolated level 4 Soldier Human Fighter feat
// selection fixture: Constitution 15, so 10 + 2 and three levels of 6 + 2.
func newFeatTable(t *testing.T, edit func(map[string]any)) *classTable {
	t.Helper()
	return newClassTable(t, "feat_selection.json", 4, 36, 2700, edit)
}

func featIntent(entry string) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.SelectFeat, EntryID: entry}
}

// vitals reads the saved Hit Points.
func (c *classTable) vitals() (hp, maxHP int) {
	c.t.Helper()
	c.must(testPool.QueryRow(context.Background(), `SELECT hp,max_hp FROM player_characters WHERE id=$1`, c.actor).Scan(&hp, &maxHP))
	return hp, maxHP
}

func TestIntegrationFeatSelectionSavesEachGrantOnce(t *testing.T) {
	c := newFeatTable(t, nil)
	// A later grant, a forged grant and an unknown feat are refused.
	for _, entry := range []string{"versatile/alert", "level-8/ability-score-improvement/strength+2", "background/alert", "background/unknown", ""} {
		if preview := c.prepare(featIntent(entry)); preview.Available {
			t.Fatalf("%q offered: %+v", entry, preview)
		}
	}
	for _, entry := range []string{"background/savage-attacker", "versatile/alert", "fighting-style/defense"} {
		receipt := choiceReceipt(t, c.confirm(c.request(featIntent(entry), uuid.Nil)))
		if receipt.Feat == nil || receipt.Feat.Grant+"/"+receipt.Feat.Feat != entry {
			t.Fatalf("%s: %+v", entry, receipt)
		}
	}

	// The Constitution increase: preview writes nothing; each write rolls back.
	intent := featIntent("level-4/ability-score-improvement/strength+1,constitution+1")
	before := campaignSnapshot(t, c.campaign)
	request := c.request(intent, uuid.Nil)
	if campaignSnapshot(t, c.campaign) != before {
		t.Fatal("the preview wrote")
	}
	c.rollsBack(request, nil, [2]string{"player_characters", "UPDATE"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
	result := c.confirm(request)
	receipt := choiceReceipt(t, result)
	if receipt.Feat.MaxHPBefore != 36 || receipt.Feat.MaxHPAfter != 40 || receipt.Feat.ScoresAfter["constitution"] != 16 || receipt.Feat.ScoresAfter["strength"] != 17 {
		t.Fatalf("receipt: %+v", receipt.Feat)
	}
	// Every level gains 1; current HP is unchanged.
	if hp, maxHP := c.vitals(); hp != 36 || maxHP != 40 {
		t.Fatalf("vitals %d/%d", hp, maxHP)
	}
	saved := campaignSnapshot(t, c.campaign)
	replay := c.confirm(request)
	if replay.TurnNumber != result.TurnNumber || choiceReceipt(t, replay).Reason != receipt.Reason || campaignSnapshot(t, c.campaign) != saved {
		t.Fatalf("replay: %+v", replay)
	}
	conflict := request
	conflict.Intent.EntryID = "level-4/ability-score-improvement/strength+2"
	c.refused(conflict, engine.ErrActionIDConflict)
	again := request
	again.ActionID = uuid.New()
	c.refused(again, engine.ErrActionRefresh)

	// A reload shows the saved feats and scores, and nothing is open.
	sheet := c.sheet()
	if len(sheet.CreationChoices) != 0 || len(sheet.FeatGrants) != 4 || sheet.Abilities["constitution"].Score != 16 || sheet.MaxHP.Value != 40 {
		t.Fatalf("sheet: %+v %+v", sheet.FeatGrants, sheet.CreationChoices)
	}
	for i, want := range []string{"savage-attacker", "alert", "defense", "ability-score-improvement"} {
		if sheet.FeatGrants[i].Feat != want || sheet.FeatGrants[i].Unavailable != "" {
			t.Fatalf("grant %d: %+v", i, sheet.FeatGrants[i])
		}
	}
	var kept bool
	c.must(testPool.QueryRow(context.Background(), `SELECT stats->'custom'->>'keep'='7' FROM player_characters WHERE id=$1`, c.actor).Scan(&kept))
	if !kept {
		t.Fatal("unrelated JSON lost")
	}
}

func TestIntegrationFeatSelectionStaleAndConcurrent(t *testing.T) {
	c := newFeatTable(t, nil)
	first := c.request(featIntent("background/savage-attacker"), uuid.Nil)
	c.confirm(first)
	// A preview from before that save is stale.
	stale := c.request(featIntent("versatile/alert"), uuid.Nil)
	c.exec(`UPDATE player_characters SET hp=hp-1 WHERE id=$1`, c.actor)
	c.refused(stale, engine.ErrActionRefresh)

	// Two confirmations of the same grant commit once.
	requests := []engine.PreparedAction{c.request(featIntent("versatile/alert"), uuid.Nil), c.request(featIntent("versatile/alert"), uuid.Nil)}
	engines := []*engine.Engine{c.engine(), c.engine()}
	errs := make([]error, 2)
	var wait sync.WaitGroup
	for i, request := range requests {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, errs[i] = engines[i].ConfirmAction(context.Background(), c.campaign, request)
		}()
	}
	wait.Wait()
	var attempts int
	c.must(testPool.QueryRow(context.Background(), `SELECT count(*) FROM turn_attempts WHERE campaign_id=$1`, c.campaign).Scan(&attempts))
	if (errs[0] == nil) == (errs[1] == nil) || attempts != 2 {
		t.Fatalf("attempts=%d errors=%v", attempts, errs)
	}
	sheet := c.sheet()
	if alerts := slices.IndexFunc(sheet.FeatGrants, func(g srd521.FeatGrantStatus) bool { return g.Feat == "alert" }); alerts != 1 || len(sheet.Capabilities) != 2 {
		t.Fatalf("grants: %+v", sheet.FeatGrants)
	}
}

func TestIntegrationFeatSelectionOtherFixturesAndEntitlement(t *testing.T) {
	// The Acolyte's Magic Initiate is composed, not listed: it is the first open
	// grant, so the Versatile grant waits and nothing is in the menu.
	c := newClassTable(t, "feat_selection.json", 1, 12, 0, func(b map[string]any) {
		b["class"] = "cleric"
		b["feat_selection"].(map[string]any)["background"] = "acolyte"
	})
	// Cleric level 1: 8 + 2.
	c.exec(`UPDATE player_characters SET hp=10,max_hp=10 WHERE id=$1`, c.actor)
	sheet := c.sheet()
	if len(sheet.FeatGrants[0].Compose) != 1 || sheet.FeatGrants[1].Unavailable == "" || len(sheet.CreationChoices) != 0 {
		t.Fatalf("acolyte: %+v %+v", sheet.FeatGrants, sheet.CreationChoices)
	}
	if preview := c.prepare(featIntent("background/magic-initiate")); preview.Available {
		t.Fatalf("magic initiate offered without its choices: %+v", preview)
	}
	// A fixture without its entitlement offers nothing.
	n := newClassTable(t, "feat_selection.json", 4, 36, 2700, func(b map[string]any) {
		b["feat_selection"].(map[string]any)["isolated_entitlement"] = false
	})
	if preview := n.prepare(featIntent("background/savage-attacker")); preview.Available {
		t.Fatalf("unentitled offered: %+v", preview)
	}
}
