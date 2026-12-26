//go:build integration

package handlers_test

import (
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"slices"
	"strings"
	"testing"
)

func TestIntegrationVisionsOfDistantRealms(t *testing.T) {
	entry := srd521.ArcaneEyeSpell + ":" + srd521.CohortDistantRealms
	f8 := newWarlockTable(t, 8, map[string]any{}, "eldritch-blast")
	f8.refused(warlockChoice("invocation/"+srd521.FeatureDistantRealms), "Warlock level 9")
	f := newWarlockTable(t, 9, map[string]any{}, "eldritch-blast")
	f.refused(castIntent(entry, 0), "not available")
	choice := receiptAs[srd521.CreationChoiceReceipt](t, f.roll(f.request(f.previewIntent(warlockChoice("invocation/"+srd521.FeatureDistantRealms)), uuid.Nil)))
	if choice.Warlock == nil || len(choice.Warlock.Added) != 2 {
		t.Fatalf("grants %+v", choice.Warlock)
	}
	if !slices.ContainsFunc(f.sheet().Spellcasting.Spells, func(s srd521.Spell) bool {
		return s.ID == srd521.ArcaneEyeSpell && s.SourceID == srd521.DistantRealmsSource && s.ChoiceRequired && len(s.SlotLevels) == 0 && len(s.Choices) == 3 && s.Choices[0].Slotless
	}) {
		t.Fatal("source projection")
	}
	f.refused(castIntent(entry, 0), "sk the storyteller")
	en := f.featureEngine()
	ctx := t.Context()
	near, zero := 30, 0
	set := func(r srd521.ArcaneEyeRuling) { f.must(en.SetArcaneEyeRuling(ctx, f.campaign, testUserID, f.actor, r)) }
	origin := srd521.ArcaneEyeRuling{Location: f.location(), DistanceFeet: &near, SightFeet: &near, Visible: true, Light: "dark", Obscurement: "none", Observation: "PRIVATE distant vault"}
	if en.SetArcaneEyeRuling(ctx, f.campaign, uuid.New(), f.actor, origin) == nil {
		t.Fatal("foreign GM")
	}
	set(origin)
	f.refused(castIntent(entry, 5), "no spell slot")
	for _, field := range []string{"verbal", "somatic", "focus"} {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2],'false') WHERE id=$1`, f.actor, field)
		if f.previewIntent(castIntent(entry, 0)).Available {
			t.Fatalf("missing component %s", field)
		}
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2],'true') WHERE id=$1`, f.actor, field)
	}
	before := campaignSnapshot(t, f.campaign)
	p := f.cast(entry, 0)
	if campaignSnapshot(t, f.campaign) != before || strings.Contains(encodeJSON(t, p), origin.Observation) || !slices.Contains(p.SourceIDs, srd521.DistantRealmsSource) || len(p.Costs) != 1 || p.Costs[0].ResourceID != "magic-action" {
		t.Fatalf("preview %+v", p)
	}
	req := f.request(p, f.actor)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	one := receiptAs[srd521.CohortCastReceipt](t, result)
	if one.ArcaneEye == nil || one.ArcaneEye.Cast != req.ActionID || one.SlotLevel != 4 || one.SlotsAfter != one.SlotsBefore || one.ArcaneEye.ExpiresAt-one.ArcaneEye.StartedAt != 3600 || !strings.Contains(one.Results[0].Outcome, origin.Observation) {
		t.Fatalf("cast %+v", one)
	}
	view := srd521.ArcaneEyeRuling{Cast: req.ActionID, Location: f.location(), DistanceFeet: &zero, SightFeet: &near, Visible: true, Light: "dark", Obscurement: "none", Observation: "PRIVATE authorized view"}
	far := 31
	bad := view
	bad.SightFeet = &far
	if en.SetArcaneEyeRuling(ctx, f.campaign, testUserID, f.actor, bad) == nil {
		t.Fatal("extends darkvision")
	}
	set(view)
	p = f.cast(srd521.ArcaneEyeSpell+":"+srd521.ArcaneEyePerceive, 0)
	if strings.Contains(encodeJSON(t, p), view.Observation) {
		t.Fatal("perception preview leaked")
	}
	seen := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, f.actor)))
	if !strings.Contains(seen.Results[0].Outcome, view.Observation) || seen.SlotsAfter != one.SlotsBefore {
		t.Fatalf("actual perception %+v", seen)
	}
	move := view
	move.Route = uuid.New()
	move.DistanceFeet = &near
	solid, half, oneInch := true, 0.5, 1.0
	move.SolidBarrier = &solid
	move.OpeningInches = &half
	if en.SetArcaneEyeRuling(ctx, f.campaign, testUserID, f.actor, move) == nil {
		t.Fatal("half inch route")
	}
	move.OpeningInches = &oneInch
	move.Observation = "PRIVATE reached alcove"
	set(move)
	p = f.cast(srd521.ArcaneEyeSpell+":"+srd521.ArcaneEyeMove, 0)
	if len(p.Costs) != 1 || p.Costs[0].ResourceID != "bonus-action" {
		t.Fatalf("movement cost %+v", p)
	}
	moved := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, f.actor)))
	if moved.ArcaneEye == nil || moved.ArcaneEye.Cast != one.ArcaneEye.Cast || moved.ArcaneEye.Moves != 1 || moved.SlotsAfter != one.SlotsBefore {
		t.Fatalf("actual move %+v", moved)
	}
	if f.number(`SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND (llm_response LIKE '%PRIVATE%' OR tool_calls::text LIKE '%PRIVATE%')`, f.campaign) != 0 {
		t.Fatal("private point/observations entered history")
	}
	set(origin)
	two := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(entry, 0), f.actor)))
	if two.ArcaneEye == nil || two.ArcaneEye.Cast == one.ArcaneEye.Cast || two.SlotsAfter != one.SlotsBefore {
		t.Fatalf("repeat %+v", two)
	}
	if en.SetArcaneEyeRuling(ctx, f.campaign, testUserID, f.actor, view) == nil {
		t.Fatal("old eye source still authorized")
	}
}
