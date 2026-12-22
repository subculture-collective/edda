//go:build integration

package handlers_test

import (
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"slices"
	"strings"
	"testing"
)

func TestIntegrationMaskOfManyFaces(t *testing.T) {
	entry := srd521.DisguiseSelfSpell + ":" + srd521.CohortMaskOfManyFaces
	f1 := newWarlockTable(t, 1, map[string]any{}, "eldritch-blast")
	f1.refused(warlockChoice("invocation/"+srd521.FeatureMaskOfManyFaces), "Warlock level 2")
	f1.refused(castIntent(entry, 0), "not available")
	f := newWarlockTable(t, 2, map[string]any{}, "eldritch-blast")
	f.refused(castIntent(entry, 0), "not available")
	p := f.previewIntent(warlockChoice("invocation/" + srd521.FeatureMaskOfManyFaces))
	if !p.Available {
		t.Fatalf("invocation choice %+v", p)
	}
	chosen := receiptAs[srd521.CreationChoiceReceipt](t, f.roll(f.request(p, uuid.Nil)))
	if chosen.Warlock == nil || len(chosen.Warlock.Added) != 2 {
		t.Fatalf("source grants %+v", chosen.Warlock)
	}
	sheet := f.sheet()
	if !slices.ContainsFunc(sheet.Spellcasting.Spells, func(s srd521.Spell) bool {
		return s.ID == srd521.DisguiseSelfSpell && s.SourceID == srd521.MaskOfManyFacesSource && !s.Prepared && s.ChoiceRequired && len(s.SlotLevels) == 0 && len(s.Choices) == 1 && s.Choices[0].Slotless
	}) {
		t.Fatalf("source projection %+v", sheet.Spellcasting.Spells)
	}
	f.refused(castIntent(entry, 1), "without one")
	f.refused(castIntent(srd521.DisguiseSelfSpell, 1), "Mask of Many Faces")
	build, err := srd521.SupportedBuildForConcept("Human Cleric", "Acolyte")
	f.must(err)
	stats, err := build.Stats()
	f.must(err)
	var observer uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,status,abilities,current_location_id)VALUES($1,$2,'Independent observer',$3,10,10,1,'active','[]',$4) RETURNING id`, f.campaign, testUserID, stats, f.location()).Scan(&observer))
	en := f.featureEngine()
	d := srd521.DisguiseRuling{Scene: f.location(), Actual: srd521.DisguiseBody{HeightInches: 66, Arrangement: "two-arms-two-legs"}, Apparent: srd521.DisguiseBody{HeightInches: 78, Arrangement: "two-arms-two-legs"}, Appearance: "A tall traveling merchant", Build: "heavier", Observers: []uuid.UUID{observer}, TouchObservers: []uuid.UUID{observer}}
	f.must(en.SetDisguiseSelfRuling(t.Context(), f.campaign, testUserID, f.actor, d))
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,verbal}','false') WHERE id=$1`, f.actor)
	f.refused(castIntent(entry, 0), "verbal component")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,verbal}','true') WHERE id=$1`, f.actor)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,somatic}','false') WHERE id=$1`, f.actor)
	f.refused(castIntent(entry, 0), "somatic component")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,somatic}','true') WHERE id=$1`, f.actor)
	before := campaignSnapshot(t, f.campaign)
	p = f.cast(entry, 0)
	if campaignSnapshot(t, f.campaign) != before || !slices.Contains(p.SourceIDs, srd521.MaskOfManyFacesSource) || len(p.Costs) != 1 || p.Costs[0].ResourceID != "magic-action" {
		t.Fatalf("preview %+v", p)
	}
	req := f.request(p, f.actor)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	one := receiptAs[srd521.CohortCastReceipt](t, result)
	if one.DisguiseSelf == nil || one.SlotLevel != 1 || one.SlotsAfter != one.SlotsBefore || !slices.Contains(one.SourceIDs, srd521.MaskOfManyFacesSource) {
		t.Fatalf("first %+v", one)
	}
	view := func() string {
		v, e := en.PreviewMajorObservation(t.Context(), f.campaign, observer, srd521.DisguiseObserve)
		f.must(e)
		return strings.Join(v.Options, " ")
	}
	if !strings.Contains(view(), "tall traveling merchant") {
		t.Fatal("actual observer could not see first mask")
	}
	touch, err := en.PreviewMajorObservation(t.Context(), f.campaign, observer, srd521.DisguiseTouch)
	f.must(err)
	contact := receiptAs[srd521.MajorImageTouchReceipt](t, f.roll(f.request(touch, uuid.Nil)))
	if !contact.Discerned {
		t.Fatal("ordinary source touch did not work")
	}
	d.Appearance = "A tall traveling singer"
	f.must(en.SetDisguiseSelfRuling(t.Context(), f.campaign, testUserID, f.actor, d))
	two := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(entry, 0), f.actor)))
	if two.DisguiseSelf == nil || two.DisguiseSelf.Cast == one.DisguiseSelf.Cast || two.SlotsBefore != one.SlotsBefore || two.SlotsAfter != two.SlotsBefore || !strings.Contains(view(), "tall traveling singer") {
		t.Fatalf("repeat %+v", two)
	}
	f.roll(f.request(f.previewIntent(warlockChoice("replace-invocation/"+srd521.FeatureMaskOfManyFaces+"/"+srd521.FeatureArmorOfShadows)), uuid.Nil))
	f.refused(castIntent(entry, 0), "not available")
	if !strings.Contains(view(), "tall traveling singer") {
		t.Fatal("already-cast source was retroactively lost")
	}
}
