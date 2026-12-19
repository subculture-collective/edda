//go:build integration

package handlers_test

import (
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"slices"
	"strings"
	"testing"
)

func TestIntegrationMistyVisions(t *testing.T) {
	entry := srd521.SilentImageSpell + ":" + srd521.CohortMistyVisions
	f1 := newWarlockTable(t, 1, map[string]any{}, "eldritch-blast")
	f1.refused(warlockChoice("invocation/"+srd521.FeatureMistyVisions), "Warlock level 2")
	f := newWarlockTable(t, 2, map[string]any{}, "eldritch-blast")
	f.refused(castIntent(entry, 0), "not available")
	f.roll(f.request(f.previewIntent(warlockChoice("invocation/"+srd521.FeatureMistyVisions)), uuid.Nil))
	if !slices.ContainsFunc(f.sheet().Spellcasting.Spells, func(s srd521.Spell) bool {
		return s.ID == srd521.SilentImageSpell && s.SourceID == srd521.MistyVisionsSource && s.ChoiceRequired && len(s.SlotLevels) == 0 && len(s.Choices) == 2 && s.Choices[0].Slotless
	}) {
		t.Fatal("slotless source projection")
	}
	f.refused(castIntent(entry, 1), "no slot")
	build, err := srd521.SupportedBuildForConcept("Human Cleric", "Acolyte")
	f.must(err)
	stats, err := build.Stats()
	f.must(err)
	var observer uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,status,abilities,current_location_id)VALUES($1,$2,'Independent observer',$3,10,10,1,'active','[]',$4) RETURNING id`, f.campaign, testUserID, stats, f.location()).Scan(&observer))
	en := f.featureEngine()
	yes := true
	n := 60
	d := srd521.MajorImageRuling{Spell: srd521.SilentImageSpell, Scene: f.location(), Point: "North alcove", Distance: &n, ClearPath: &yes, Visible: &yes, Kind: "object", Dimensions: []int{15, 15, 15}, Appearance: "A theatrical paper tree", Observers: []uuid.UUID{observer}, TouchObservers: []uuid.UUID{observer}}
	bad := d
	bad.Sound = "A crash"
	if en.SetSilentImageRuling(t.Context(), f.campaign, testUserID, f.actor, bad) == nil {
		t.Fatal("audible object")
	}
	f.must(en.SetSilentImageRuling(t.Context(), f.campaign, testUserID, f.actor, d))
	for _, field := range []string{"verbal", "somatic", "focus"} {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2],'false') WHERE id=$1`, f.actor, field)
		if f.previewIntent(castIntent(entry, 0)).Available {
			t.Fatalf("missing component %s accepted", field)
		}
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2],'true') WHERE id=$1`, f.actor, field)
	}
	p := f.cast(entry, 0)
	if !slices.Contains(p.SourceIDs, srd521.MistyVisionsSource) || len(p.Costs) != 1 || p.Costs[0].ResourceID != "magic-action" {
		t.Fatalf("preview %+v", p)
	}
	req := f.request(p, f.actor)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	one := receiptAs[srd521.CohortCastReceipt](t, result)
	if one.SilentImage == nil || one.After == nil || one.After.ExpiresAt-one.After.StartedAt != 600 || one.SlotLevel != 1 || one.SlotsAfter != one.SlotsBefore {
		t.Fatalf("first %+v", one)
	}
	view := func() string {
		v, e := en.PreviewMajorObservation(t.Context(), f.campaign, observer, srd521.SilentImageObserve)
		f.must(e)
		return strings.Join(v.Options, " ")
	}
	if !strings.Contains(view(), d.Appearance) {
		t.Fatal("real observer initial")
	}
	move := d
	move.Point = "South alcove"
	move.Appearance = "A painted paper tree"
	f.must(en.SetSilentImageMoveRuling(t.Context(), f.campaign, testUserID, f.actor, srd521.MajorImageMoveRuling{Cast: one.SilentImage.Cast, FromAction: one.SilentImage.Cast, PriorPoint: d.Point, Destination: move}))
	moved := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(srd521.SilentImageSpell+":"+srd521.SilentImageMove, 0), f.actor)))
	if moved.SilentImage == nil || moved.SilentImage.Cast != one.SilentImage.Cast || moved.SilentImage.Latest == nil || moved.SlotsAfter != one.SlotsBefore || !strings.Contains(view(), move.Appearance) {
		t.Fatalf("actual move %+v", moved)
	}
	touch, err := en.PreviewMajorObservation(t.Context(), f.campaign, observer, srd521.SilentImageTouch)
	f.must(err)
	if r := receiptAs[srd521.MajorImageTouchReceipt](t, f.roll(f.request(touch, uuid.Nil))); !r.Discerned {
		t.Fatal("image treated as real object")
	}
	two := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(entry, 0), f.actor)))
	if two.SilentImage == nil || two.SilentImage.Cast == one.SilentImage.Cast || two.SlotsAfter != one.SlotsBefore || !strings.Contains(view(), d.Appearance) {
		t.Fatalf("repeat %+v", two)
	}
	dismiss := f.previewIntent(game.ActionIntent{Kind: srd521.EndConcentration})
	if !dismiss.Available {
		t.Fatalf("dismiss %+v", dismiss)
	}
	f.roll(f.request(dismiss, uuid.Nil))
	if view() != "" {
		t.Fatal("image outlived concentration")
	}
}
