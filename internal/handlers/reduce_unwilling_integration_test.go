//go:build integration

package handlers_test

import (
	"context"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"strings"
	"testing"
)

func TestIntegrationReduceUnwillingCharacter(t *testing.T) {
	ctx := context.Background()
	f := newCoverage5Table(t, srd521.FireBoltSpell, srd521.EnlargeReduceSpell)
	f.spend(map[string]any{"metamagic": []string{"subtle-spell", "seeking-spell"}})
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_size}','"medium"') WHERE id=$1`, f.actor)
	template := newResourceTable(t, "fighter", 5, 13)
	var target uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id) SELECT $2,user_id,'Known second character',stats,hp,max_hp,experience,level,status,abilities,$3 FROM player_characters WHERE id=$1 RETURNING id`, template.actor, f.campaign, f.location()).Scan(&target))
	other := *f
	spatial := *f.spatialFixture
	other.spatialFixture = &spatial
	other.actor = target
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_size}','"medium"') WHERE id=$1`, target)
	set := func(willing bool, feet int, hidden bool) {
		facts := map[string]any{"profile": "spell-target-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": f.location(), "hidden": hidden, "distance_feet": feet, "line_of_sight": true, "cover": "none", "willing": willing}
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, target, encodeJSON(t, facts))
	}
	offer := func(p *game.ActionPreview) bool {
		for _, t := range p.Targets {
			if t.ID == target {
				return true
			}
		}
		return false
	}
	const entry = "enlarge-reduce:reduce"
	set(false, 31, false)
	if offer(f.cast(entry, 2)) {
		t.Fatal("31ft offered")
	}
	set(false, 30, true)
	if offer(f.cast(entry, 2)) {
		t.Fatal("hidden offered")
	}
	set(false, 30, false)
	p := f.cast(entry, 2)
	if !p.Available || !offer(p) {
		t.Fatal(p)
	}
	en := f.featureEngine()
	terminal, err := en.PreviewSpellCohort(engine.WithActor(ctx, f.actor), f.campaign, entry, 2)
	f.must(err)
	if terminal.ExpectedRevision != p.ExpectedRevision {
		t.Fatal("TUI preview mismatch")
	}
	req := f.request(p, target)
	f.rollsBack(req, []int{20}, actionStages...)
	winner, res := f.races(req, 20)
	r := receiptAs[srd521.CohortCastReceipt](t, res)
	if r.ReduceSave == nil || !r.ReduceSave.Success || len(r.ReduceSave.Dice) != 1 || r.ReduceSave.Die != 20 || r.After != nil || r.SlotsBefore-r.SlotsAfter != 1 || other.sheet().Size != "medium" || f.ledger().SlotsSpent[1] != 1 {
		t.Fatalf("successful target save %+v, roll %+v", r, r.ReduceSave)
	}
	f.replays(winner, res)
	if f.ledger().SlotsSpent[1] != 1 || other.sheet().Size != "medium" {
		t.Fatal("replay")
	}
	req = f.request(f.cast(entry, 2), target)
	f.rollsBack(req, []int{1}, actionStages...)
	winner, res = f.races(req, 1)
	r = receiptAs[srd521.CohortCastReceipt](t, res)
	if r.ReduceSave == nil || r.ReduceSave.Success || r.ReduceSave.Die != 1 || len(r.ReduceSave.Dice) != 1 || r.After == nil || len(r.After.RecipientIDs) != 1 || r.After.RecipientIDs[0] != target.String() || r.After.ExpiresAt-r.After.StartedAt != 60 || !srd521.ReduceActive(other.sheet()) || other.sheet().Size != "small" || f.ledger().SlotsSpent[1] != 2 {
		t.Fatalf("failed target save %+v, roll %+v, sheet %+v", r, r.ReduceSave, other.sheet())
	}
	f.replays(winner, res)
	if f.number(`SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND tool_calls::text LIKE '%reduce_save%'`, f.campaign) != 0 {
		t.Fatal("private saving throw in public history")
	}
	// Real recipient's Strength save uses the source-specific disadvantage.
	check := game.ActionIntent{Kind: srd521.SavingThrow, Ability: "strength"}
	receipt := receiptAs[srd521.CheckReceipt](t, other.roll(other.request(other.previewIntent(check), target), 17, 4))
	if receipt.Mode != "disadvantage" {
		t.Fatal(receipt)
	}
	// Next actual calibration: willingness changes revision; a willing creature
	// receives the same source without an unsolicited save.
	stale := f.request(f.cast(entry, 2), target)
	set(true, 30, false)
	if _, err := en.ConfirmAction(ctx, f.campaign, stale); err == nil {
		t.Fatal("stale willingness")
	}
	p = f.cast(entry, 2)
	if !offer(p) {
		t.Fatal(p)
	}
	req = f.request(p, target)
	res = f.roll(req)
	r = receiptAs[srd521.CohortCastReceipt](t, res)
	if r.ReduceSave != nil || r.After == nil || !strings.Contains(r.Results[0].Outcome, "shrinks") || f.ledger().SlotsSpent[1] != 3 {
		t.Fatal(r)
	}
	f.replays(req, res)
	f.endConcentration()
	if other.sheet().Size != "medium" || srd521.ReduceActive(other.sheet()) {
		t.Fatal("live source did not end")
	}
}
