//go:build integration

package handlers_test

import (
	"context"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"slices"
	"strings"
	"testing"
)

func TestIntegrationGlibness(t *testing.T) {
	f := newBardCastTable(t, 15, nil, srd521.GlibnessSpell)
	en := f.featureEngine()
	ctx := context.Background()
	cast := castIntent(srd521.GlibnessSpell, 8)
	replace := castIntent("glibness:"+srd521.GlibnessReplace, 0)
	keep := castIntent("glibness:"+srd521.GlibnessKeep, 0)
	check := game.ActionIntent{Kind: srd521.AbilityCheck, Ability: "charisma", Skill: "persuasion"}
	f.refused(replace, "No live")
	p := f.previewIntent(cast)
	req := f.request(p, f.actor)
	f.rollsBack(req, nil, actionStages...)
	req, turn := f.races(req)
	f.replays(req, turn)
	effect := receiptAs[srd521.CohortCastReceipt](t, turn)
	if effect.Glibness == nil || effect.Glibness.Effect == nil || effect.Glibness.Effect.ExpiresAt-effect.TimeAfter != 3600 || effect.SlotsBefore != effect.SlotsAfter+1 {
		t.Fatalf("cast %+v", effect)
	}
	f.refused(replace, "No immediately preceding")
	checkPreview := f.previewIntent(check)
	if !slices.Contains(checkPreview.SourceIDs, srd521.GlibnessSource) || !strings.Contains(strings.Join(checkPreview.Options, " "), "Glibness") {
		t.Fatalf("check source preview %+v", checkPreview)
	}
	checkReq := f.request(checkPreview, uuid.Nil)
	checkResult := receiptAs[srd521.CheckReceipt](t, f.roll(checkReq, 4))
	if checkResult.Dice[0].Value != 4 || checkResult.Total != 4+checkResult.Modifier.Value {
		t.Fatalf("initial roll %+v", checkResult)
	}
	got := f.sheet()
	if !slices.ContainsFunc(got.Spellcasting.Spells, func(s srd521.Spell) bool {
		return s.ID == srd521.GlibnessSpell && slices.ContainsFunc(s.Choices, func(c srd521.SpellChoice) bool {
			return c.ID == srd521.GlibnessReplace && c.Slotless && strings.Contains(c.Label, "4")
		})
	}) {
		var raw string
		var turn int
		f.must(testPool.QueryRow(ctx, "SELECT COALESCE((stats->'srd521_glibness_window')::text,'') FROM player_characters WHERE id=$1", f.actor).Scan(&raw))
		f.must(testPool.QueryRow(ctx, "SELECT COALESCE(MAX(turn_number),0) FROM session_logs WHERE campaign_id=$1", f.campaign).Scan(&turn))
		t.Fatalf("post-roll choice %+v; actual check %+v window %s turn %d", got.Spellcasting, checkResult, raw, turn)
	}
	p = f.previewIntent(replace)
	if !p.Available || len(p.Costs) != 0 {
		t.Fatalf("replacement preview %+v", p)
	}
	req = f.request(p, f.actor)
	f.rollsBack(req, nil, actionStages...)
	req, turn = f.races(req)
	f.replays(req, turn)
	final := receiptAs[srd521.CohortCastReceipt](t, turn)
	if final.Glibness == nil || final.Glibness.Replacement == nil || final.Glibness.Replacement.Rolled != 4 || final.Glibness.Replacement.Used != 15 || final.Glibness.Final.Total != 15+checkResult.Modifier.Value || final.Glibness.CheckID != checkReq.ActionID || final.Glibness.Original.Total != checkResult.Total || final.SlotsBefore != final.SlotsAfter {
		t.Fatalf("replacement %+v", final)
	}
	f.refused(replace, "No immediately preceding")
	high := receiptAs[srd521.CheckReceipt](t, f.roll(f.request(f.previewIntent(check), uuid.Nil), 20))
	kept := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(keep), f.actor)))
	if kept.Glibness == nil || kept.Glibness.Replacement != nil || kept.Glibness.Final.Total != high.Total {
		t.Fatalf("kept 20 %+v", kept)
	}
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.SavingThrow, Ability: "charisma"}), f.actor), 4)
	f.refused(replace, "No immediately preceding")
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.AbilityCheck, Ability: "dexterity"}), uuid.Nil), 4)
	f.refused(replace, "No immediately preceding")
	// Stale revision after a subsequent new roll must not reroll or replace the old one.
	f.roll(f.request(f.previewIntent(check), uuid.Nil), 2)
	stale := f.request(f.previewIntent(replace), f.actor)
	f.roll(f.request(f.previewIntent(check), uuid.Nil), 3)
	if _, err := en.ConfirmAction(ctx, f.campaign, stale); err == nil {
		t.Fatal("stale replacement")
	}
	f.roll(f.request(f.previewIntent(keep), f.actor))
	// Existing Heroic Inspiration still has its real reroll. Glibness may then
	// choose the newly kept number without consuming another die.
	f.exec("UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_heroic_inspiration}','true') WHERE id=$1", f.actor)
	f.roll(f.request(f.previewIntent(check), uuid.Nil), 2)
	h := f.previewIntent(game.ActionIntent{Kind: srd521.HeroicInspiration, EntryID: srd521.HeroicUse})
	if !h.Available {
		t.Fatalf("heroic choice %+v", h)
	}
	f.roll(f.request(h, uuid.Nil), 6)
	next := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(replace), f.actor)))
	if next.Glibness == nil || next.Glibness.Replacement == nil || next.Glibness.Replacement.Rolled != 6 {
		t.Fatalf("after heroic reroll %+v", next)
	}
	end := effect.Glibness.Effect.ExpiresAt
	f.exec("UPDATE campaign_time SET day=$2,hour=$3,minute=$4,second=$5 WHERE campaign_id=$1", f.campaign, end/86400+1, (end/3600)%24, (end/60)%60, end%60)
	f.roll(f.request(f.previewIntent(check), uuid.Nil), 4)
	f.refused(replace, "No live")
}
func TestIntegrationGlibnessWarlockArcanum(t *testing.T) {
	f := newWarlockTable(t, 15, map[string]any{"mystic_arcanum": []string{"circle-of-death", "finger-of-death", srd521.GlibnessSpell}, "pact_slots_spent": 3}, "eldritch-blast")
	cast := castIntent("glibness:"+srd521.CohortArcanum, 8)
	r := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(cast), f.actor)))
	if r.Glibness == nil || r.Glibness.Effect == nil || r.SlotsBefore != r.SlotsAfter || f.ledger().PactSlotsSpent != 3 || f.ledger().ArcanumEightSpent != 1 {
		t.Fatalf("arcanum %+v", r)
	}
	f.refused(cast, "since your last Long Rest")
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.AbilityCheck, Ability: "charisma"}), uuid.Nil), 4)
	replace := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(castIntent("glibness:"+srd521.GlibnessReplace, 0)), f.actor)))
	if replace.Glibness == nil || replace.Glibness.Replacement == nil || replace.Glibness.Replacement.Rolled != 4 || f.ledger().ArcanumEightSpent != 1 {
		t.Fatalf("arcanum replacement %+v", replace)
	}
	f.roll(f.request(f.previewIntent(castIntent("glibness:"+srd521.GlibnessDismiss, 0)), f.actor))
	f.refused(castIntent("glibness:"+srd521.GlibnessReplace, 0), "No live")
}
