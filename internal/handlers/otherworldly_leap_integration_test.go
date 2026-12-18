//go:build integration

package handlers_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

func TestIntegrationOtherworldlyLeapUsesRealJump(t *testing.T) {
	const entry = srd521.JumpSpell + ":" + srd521.CohortOtherworldlyLeap
	const choose = "invocation/" + srd521.FeatureOtherworldlyLeap
	atOne := newWarlockTable(t, 1, map[string]any{}, "chill-touch")
	atOne.refused(warlockChoice(choose), "Warlock level 2")
	f := newWarlockTable(t, 2, map[string]any{"pact_slots_spent": 2}, "chill-touch", "hex")
	f.refused(boonCast(entry, 0), "not available")
	choice := f.previewIntent(warlockChoice(choose))
	if !choice.Available {
		t.Fatal(choice.Reason)
	}
	learn := f.request(choice, uuid.Nil)
	f.rollsBack(learn, nil, choiceStages...)
	winner, learned := f.races(learn)
	f.replays(winner, learned)
	r := receiptAs[srd521.CreationChoiceReceipt](t, learned)
	if r.Warlock == nil || !slices.ContainsFunc(r.Warlock.Added, func(g srd521.WarlockGrant) bool {
		return g.Instance == choose && g.Kind == "spell" && g.ID == srd521.JumpSpell && g.SourceID == srd521.OtherworldlyLeapSource
	}) {
		t.Fatalf("source grant %+v", r)
	}
	f.spend(map[string]any{"pact_slots_spent": 0})
	f.refused(boonCast("jump", 1), "choose that casting")
	f.spend(map[string]any{"pact_slots_spent": 2})
	f.refused(boonCast(entry, 1), "no slot")
	f.refused(boonCast("hex:"+srd521.CohortOtherworldlyLeap, 0), "not available")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,focus}','false') WHERE id=$1`, f.actor)
	f.refused(boonCast(entry, 0), "Material component or a Spellcasting Focus")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,focus}','true') WHERE id=$1`, f.actor)
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(boonCast(entry, 0))
	eng := f.featureEngine()
	terminal, err := eng.PreviewSpellCohort(engine.WithActor(t.Context(), f.actor), f.campaign, entry, 0)
	f.must(err)
	c := &classTable{t: t, campaign: f.campaign, actor: f.actor, queries: statedb.New(testPool), dice: &lifecycleIntegrationDice{}}
	var web game.ActionPreview
	f.must(json.Unmarshal([]byte(campaignActionHTTP(t, c)("GET", fmt.Sprintf("/character/action-preview?actor_id=%s&kind=spell-cast&entry_id=%s", f.actor, entry), "", 200)), &web))
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.actor || web.ExpectedRevision != p.ExpectedRevision || terminal.ExpectedRevision != p.ExpectedRevision ||
		slices.ContainsFunc(p.Costs, func(c game.ActionCost) bool { return strings.HasPrefix(c.ResourceID, "spell-slot") }) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview %+v", p)
	}
	foreign := f.request(p, f.target)
	c.refused(foreign, engine.ErrActionRefresh)
	stale := f.request(p, f.actor)
	f.spend(map[string]any{"invocations": []string{}})
	c.refused(stale, engine.ErrActionRefresh)
	f.spend(map[string]any{"invocations": []string{srd521.FeatureOtherworldlyLeap}})
	req := f.request(f.previewIntent(boonCast(entry, 0)), f.actor)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	cast := receiptAs[srd521.CohortCastReceipt](t, result)
	if cast.SlotLevel != 1 || cast.SlotsBefore != 0 || cast.SlotsAfter != 0 || cast.Choice != srd521.CohortOtherworldlyLeap || !slices.Contains(cast.SourceIDs, srd521.OtherworldlyLeapSource) ||
		f.encounter().Budget.BonusAction || !f.encounter().Budget.Action || f.encounter().Budget.SpellSlotSpent {
		t.Fatalf("cast %+v budget %+v", cast, f.encounter().Budget)
	}
	jump := f.previewIntent(game.ActionIntent{Kind: combat.EncounterJump, EntryID: "20"})
	old := f.encounter().Budget.Movement
	if !jump.Available {
		t.Fatal(jump.Reason)
	}
	f.roll(f.request(jump, uuid.Nil))
	if f.encounter().Budget.Movement != old-10 || !f.encounter().Budget.JumpUsed {
		t.Fatal("Jump did not consume real movement")
	}
	f.refused(game.ActionIntent{Kind: combat.EncounterJump, EntryID: "20"}, "already")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if p := f.previewIntent(boonCast(entry, 0)); !p.Available {
		t.Fatal("the at-will invocation did not open on a new turn:", p.Reason)
	}
}

func TestIntegrationOtherworldlyLeapDoesNotGrantOtherCastersFreeJump(t *testing.T) {
	e := newDruidEnv(t, "Normal Jump", druidOptions{level: 3, wisdom: 16}, srd521.JumpSpell)
	e.unavailable(srd521.JumpSpell+":"+srd521.CohortOtherworldlyLeap, 0, "not available to this caster")
	if p := e.prepare(e.spell(srd521.JumpSpell, 1)); !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-1", Amount: 1}) {
		t.Fatalf("ordinary Jump changed %+v", p)
	}
}
