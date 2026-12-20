//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationMajorImagePermanentSlotFour(t *testing.T) {
	ctx := t.Context()
	f := newSorcererTable(t, 13)
	f.entitleCasting([]string{srd521.MajorImageSpell, "blur"}, nil)
	source, scene := f.actor, f.location()
	paladin := newResourceTable(t, "paladin", 13, 16)
	paladin.entitlePaladinCasting(srd521.DispelMagicLow)
	var dispeller, otherObserver uuid.UUID
	clone := func(name string, to *uuid.UUID) {
		f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id)
            SELECT $2,user_id,$3,stats,hp,max_hp,experience,level,status,abilities,$4 FROM player_characters WHERE id=$1 RETURNING id`, paladin.actor, f.campaign, name, scene).Scan(to))
	}
	clone("Discerns first image", &dispeller)
	clone("Observes second image", &otherObserver)
	en := f.featureEngine()
	yes := true
	n := 120
	draft := func(observer uuid.UUID, point string) srd521.MajorImageRuling {
		return srd521.MajorImageRuling{Scene: scene, Point: point, Distance: &n, ClearPath: &yes, Visible: &yes, Kind: "phenomenon", Dimensions: []int{20, 20, 20}, Appearance: "Bounded golden light", Sound: "Crackling", Smell: "Cedar", Temperature: "warm", Observers: []uuid.UUID{observer}, TouchObservers: []uuid.UUID{observer}}
	}
	blur := f.request(f.previewIntent(castIntent("blur", 2)), source)
	old := receiptAs[srd521.CohortCastReceipt](t, f.roll(blur))
	if old.After == nil || old.After.ID != blur.ActionID.String() {
		t.Fatal("actual concentration was not started")
	}
	firstRule := draft(dispeller, "North doorway")
	invalid := firstRule
	invalid.Dimensions = []int{21, 20, 20}
	if err := en.SetMajorImageRuling(ctx, f.campaign, testUserID, source, invalid); err == nil {
		t.Fatal("upcast accepted oversized image")
	}
	f.must(en.SetMajorImageRuling(ctx, f.campaign, testUserID, source, firstRule))
	p := f.previewIntent(castIntent(srd521.MajorImageSpell, 4))
	req := f.request(p, source)
	f.rollsBack(req, nil, actionStages...)
	req, res := f.races(req)
	f.replays(req, res)
	first := receiptAs[srd521.CohortCastReceipt](t, res)
	if first.MajorImage == nil || !first.MajorImage.UntilDispelled || first.MajorImage.End != 0 || first.SlotLevel != 4 || first.After == nil || first.After.ID != blur.ActionID.String() || first.SlotsBefore-first.SlotsAfter != 1 {
		t.Fatalf("slot4 %+v", first)
	}
	term, err := en.PreviewSpellCohort(engine.WithActor(ctx, source), f.campaign, srd521.MajorImageSpell, 6)
	f.must(err)
	if !term.Available {
		t.Fatalf("slot6 preview %+v", term)
	}
	f.must(en.SetMajorImageRuling(ctx, f.campaign, testUserID, source, draft(otherObserver, "South doorway")))
	other := f.request(f.previewIntent(castIntent(srd521.MajorImageSpell, 6)), source)
	second := receiptAs[srd521.CohortCastReceipt](t, f.roll(other))
	if second.MajorImage == nil || !second.MajorImage.UntilDispelled || second.MajorImage.Cast == first.MajorImage.Cast {
		t.Fatal("second actual ongoing source missing")
	}

	// The ordinary transient slot 3 still replaces existing Concentration and
	// expires at 600 seconds; both permanent casts remain after the boundary.
	f.must(en.SetMajorImageRuling(ctx, f.campaign, testUserID, source, draft(otherObserver, "West doorway")))
	transient := f.request(f.previewIntent(castIntent(srd521.MajorImageSpell, 3)), source)
	third := receiptAs[srd521.CohortCastReceipt](t, f.roll(transient))
	if third.After == nil || third.MajorImage == nil || third.MajorImage.UntilDispelled || third.MajorImage.End != third.TimeAfter+600 {
		t.Fatal("incorrect original duration")
	}
	now := third.MajorImage.End
	f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,$2,$3,$4,$5) ON CONFLICT(campaign_id) DO UPDATE SET day=EXCLUDED.day,hour=EXCLUDED.hour,minute=EXCLUDED.minute,second=EXCLUDED.second`, f.campaign, now/86400+1, now/3600%24, now/60%60, now%60)
	c, pc, err := game.ReadActionSnapshot(ctx, testPool, f.campaign, source, testUserID, false)
	f.must(err)
	if game.ReadLiveMajorImageCast(ctx, testPool, c.ID, pc, now, transient.ActionID) != nil || game.ReadLiveMajorImageCast(ctx, testPool, c.ID, pc, now, req.ActionID) == nil || game.ReadLiveMajorImageCast(ctx, testPool, c.ID, pc, now, other.ActionID) == nil {
		t.Fatal("actual duration boundary failed")
	}
	feet := 120
	move := srd521.MajorImageMoveRuling{Cast: req.ActionID, FromAction: req.ActionID, PriorPoint: firstRule.Point, CurrentDistance: &feet, Destination: draft(dispeller, "North stair")}
	feet = 121
	if err = en.SetMajorImageMoveRuling(ctx, f.campaign, testUserID, source, move); err == nil {
		t.Fatal("motion from 121 feet")
	}
	feet = 120
	f.must(en.SetMajorImageMoveRuling(ctx, f.campaign, testUserID, source, move))
	moving := f.request(f.previewIntent(castIntent("major-image:"+srd521.MajorImageMove, 0)), source)
	moved := receiptAs[srd521.CohortCastReceipt](t, f.roll(moving))
	if moved.MajorImage == nil || !moved.MajorImage.UntilDispelled || moved.MajorImage.Cast != req.ActionID || moved.MajorImage.Latest == nil || *moved.MajorImage.Latest != moving.ActionID || moved.SlotsBefore != moved.SlotsAfter {
		t.Fatalf("permanent move %+v", moved)
	}

	// The image needs no continuing caster condition or position.
	f.exec(`UPDATE player_characters SET hp=0 WHERE id=$1`, source)
	// Confirmed interaction recognizes only the first image. Failed level-3
	// Dispel check leaves it; level 4 then auto-ends just that cast.
	f.actor = dispeller
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.MajorImageTouch}), uuid.Nil))
	rule := game.DispelDepictionRuling{Actor: dispeller, Source: source, Cast: req.ActionID, Scene: scene, Feet: &feet, Clear: &yes}
	f.must(en.DeclareDispelDepiction(ctx, f.campaign, testUserID, rule))
	low := f.request(f.previewIntent(castIntent(srd521.DispelMagicLow, 3)), req.ActionID)
	failed := receiptAs[srd521.CohortCastReceipt](t, f.roll(low, 10))
	if len(failed.DispelChecks) != 1 || failed.DispelChecks[0].Check.Total != 13 || len(failed.Dispelled) != 0 {
		t.Fatalf("actual DC14 false positive %+v", failed)
	}
	f.must(en.DeclareDispelDepiction(ctx, f.campaign, testUserID, rule))
	high := f.request(f.previewIntent(castIntent(srd521.DispelMagicLow, 4)), req.ActionID)
	f.rollsBack(high, nil, actionStages...)
	high, done := f.races(high)
	f.replays(high, done)
	removed := receiptAs[srd521.CohortCastReceipt](t, done)
	if len(removed.Dispelled) != 1 || removed.Dispelled[0].CastID != req.ActionID.String() || len(removed.DispelChecks) != 0 {
		t.Fatalf("actual level 4 auto-end %+v", removed)
	}
	var history string
	f.must(testPool.QueryRow(ctx, `SELECT to_jsonb(s)::text FROM session_logs s WHERE campaign_id=$1 AND turn_number=$2`, f.campaign, done.TurnNumber).Scan(&history))
	if strings.Contains(history, req.ActionID.String()) || strings.Contains(history, "Known Major Image") {
		t.Fatal("private source leaked")
	}
	c, pc, err = game.ReadActionSnapshot(ctx, testPool, f.campaign, source, testUserID, false)
	f.must(err)
	// Copying a permanent mark to the transient key cannot give it a second source.
	f.exec(`UPDATE player_characters SET hp=1,stats=jsonb_set(stats,ARRAY[$2::text],stats#>ARRAY[$3::text,$4::text]) WHERE id=$1`, source, srd521.MajorImageMarkKey, srd521.MajorImagePermanentKey, other.ActionID.String())
	c, pc, err = game.ReadActionSnapshot(ctx, testPool, f.campaign, source, testUserID, false)
	f.must(err)
	if game.ReadLiveMajorImage(ctx, testPool, c.ID, pc, now) != nil || game.ReadLiveMajorImageCast(ctx, testPool, c.ID, pc, now, req.ActionID) != nil || game.ReadLiveMajorImageCast(ctx, testPool, c.ID, pc, now, other.ActionID) == nil {
		t.Fatal("Dispel ended wrong number of actual images")
	}
}
