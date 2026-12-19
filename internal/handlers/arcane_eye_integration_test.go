//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationArcaneEye(t *testing.T) {
	f := newSorcererChoiceTable(t, 7, map[string]any{"subclass": srd521.DraconicSorcery}, "shield")
	f.spellRuled(f.target)
	ctx, eng := t.Context(), f.featureEngine()
	loc := f.location()
	set := func(r srd521.ArcaneEyeRuling) {
		f.must(eng.SetArcaneEyeRuling(ctx, f.campaign, testUserID, f.actor, r))
	}
	near, zero := 30, 0
	initial := srd521.ArcaneEyeRuling{Location: loc, DistanceFeet: &near, SightFeet: &near, Visible: true, Light: "dark", Obscurement: "none", Observation: "a sealed vault"}
	if err := eng.SetArcaneEyeRuling(ctx, f.campaign, uuid.New(), f.actor, initial); err == nil {
		t.Fatal("foreign GM")
	}
	set(initial)
	cast := castIntent(srd521.ArcaneEyeSpell, 4)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(cast)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.actor {
		t.Fatalf("initial preview: %+v", p)
	}
	if strings.Contains(string(encodeJSON(t, p)), initial.Observation) || campaignSnapshot(t, f.campaign) != before {
		t.Fatal("initial preview leaked observation or wrote state")
	}
	staleCast := f.request(p, f.actor)
	initial.Observation = "a changed private vault"
	set(initial)
	if _, err := eng.ConfirmAction(ctx, f.campaign, staleCast); err == nil {
		t.Fatal("stale observation was delivered")
	}
	req := f.request(f.previewIntent(cast), f.actor)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if receipt.ArcaneEye == nil || receipt.ArcaneEye.Cast != req.ActionID || receipt.ArcaneEye.ExpiresAt-receipt.ArcaneEye.StartedAt != 3600 {
		t.Fatalf("cast receipt: %+v", receipt)
	}
	if f.number(`SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND (llm_response LIKE '%private vault%' OR tool_calls::text LIKE '%private vault%')`, f.campaign) != 0 {
		t.Fatal("observation leaked into public history")
	}
	// A perception ruling has no movement route and must not surface in preview.
	perceive := srd521.ArcaneEyeRuling{Cast: req.ActionID, Location: loc, DistanceFeet: &zero, SightFeet: &near, Visible: true, Light: "dark", Obscurement: "none", Observation: "only a painted door"}
	set(perceive)
	p = f.previewIntent(castIntent("arcane-eye:perceive", 0))
	if !p.Available || len(p.Costs) != 0 || strings.Contains(string(encodeJSON(t, p)), perceive.Observation) {
		t.Fatalf("perception preview: %+v", p)
	}
	perceived := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, f.actor)))
	if !strings.Contains(perceived.Results[0].Outcome, perceive.Observation) {
		t.Fatalf("perception: %+v", perceived)
	}
	// A solid wall and a half-inch opening cannot be accepted as movement.
	solid, half := true, 0.5
	bad := perceive
	bad.Route = uuid.New()
	bad.SolidBarrier, bad.OpeningInches = &solid, &half
	if err := eng.SetArcaneEyeRuling(ctx, f.campaign, testUserID, f.actor, bad); err == nil {
		t.Fatal("half-inch wall route accepted")
	}
	one := 1.0
	move := perceive
	move.Route = uuid.New()
	move.DistanceFeet = &near
	move.SolidBarrier, move.OpeningInches = &solid, &one
	set(move)
	if f.previewIntent(castIntent("arcane-eye:perceive", 0)).Available {
		t.Fatal("perception bypassed route")
	}
	p = f.previewIntent(castIntent("arcane-eye:move-eye", 0))
	if !p.Available || strings.Contains(encodeJSON(t, p), move.Observation) || len(p.Costs) != 1 || p.Costs[0].ResourceID != "bonus-action" {
		t.Fatalf("movement preview: %+v", p)
	}
	moveReq := f.request(p, f.actor)
	f.rollsBack(moveReq, nil, actionStages...)
	moveReq, moveResult := f.races(moveReq)
	f.replays(moveReq, moveResult)
	// The exact route is consumed; expiry also prevents stale later use.
	if p := f.previewIntent(castIntent("arcane-eye:move-eye", 0)); p.Available {
		t.Fatal("consumed route offered again")
	}
	set(perceive)
	stale := f.request(f.previewIntent(castIntent("arcane-eye:perceive", 0)), f.actor)
	_, _, _, err := db.AdvanceCampaignTime(ctx, testPool, f.campaign, 1, 0)
	f.must(err)
	if _, err = eng.ConfirmAction(ctx, f.campaign, stale); err == nil {
		t.Fatal("expired perception confirmed")
	}
	if p := f.previewIntent(game.ActionIntent{Kind: srd521.SpellCast, EntryID: "arcane-eye:perceive", SlotLevel: 0}); p.Available {
		t.Fatal("expired eye offered perception")
	}
}

func TestIntegrationArcaneEyeEncounter(t *testing.T) {
	f := newSorcererChoiceTable(t, 7, map[string]any{"subclass": srd521.DraconicSorcery}, "shield")
	f.spellRuled(f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	near, zero, inch, solid := 30, 0, 1.0, true
	rule := srd521.ArcaneEyeRuling{Location: f.location(), DistanceFeet: &near, Visible: true}
	use := func(entry string, slot int) {
		t.Helper()
		f.must(f.featureEngine().SetArcaneEyeRuling(t.Context(), f.campaign, testUserID, f.actor, rule))
		f.roll(f.request(f.previewIntent(castIntent(entry, slot)), f.actor))
	}
	use("arcane-eye", 4)
	if b := f.encounter().Budget; b.Action || !b.BonusAction {
		t.Fatal("cast did not consume only the action")
	}
	rule.Cast = uuid.MustParse(f.concentrationOf().ID)
	rule.DistanceFeet = &zero
	use("arcane-eye:perceive", 0)
	if !f.encounter().Budget.BonusAction {
		t.Fatal("perception spent the bonus action")
	}
	rule.Route, rule.SolidBarrier, rule.OpeningInches, rule.DistanceFeet = uuid.New(), &solid, &inch, &near
	use("arcane-eye:move-eye", 0)
	if f.encounter().Budget.BonusAction {
		t.Fatal("movement did not consume bonus action")
	}
}
