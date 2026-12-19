//go:build integration

package handlers_test

import (
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"strings"
	"testing"
)

func TestIntegrationGazeOfTwoMindsConnection(t *testing.T) {
	f4 := newWarlockTable(t, 4, map[string]any{}, "eldritch-blast")
	f4.refused(warlockChoice("invocation/"+srd521.FeatureGazeTwoMinds), "Warlock level 5")
	f := newWarlockTable(t, 5, map[string]any{}, "eldritch-blast")
	f.roll(f.request(f.previewIntent(warlockChoice("invocation/"+srd521.FeatureGazeTwoMinds)), uuid.Nil))
	g := newSorcererTable(t, 3)
	g.entitleCasting([]string{srd521.DarkvisionSpell}, nil)
	var recipient uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,experience,status,abilities,current_location_id) SELECT $1,user_id,'Known willing recipient',stats,hp,max_hp,level,experience,status,abilities,$2 FROM player_characters WHERE id=$3 RETURNING id`, f.campaign, f.location(), g.actor).Scan(&recipient))
	en, ctx := f.featureEngine(), t.Context()
	previewAs := func(actor uuid.UUID, i game.ActionIntent) *game.ActionPreview {
		c, pc, e := game.ReadActionSnapshot(ctx, testPool, f.campaign, actor, testUserID, false)
		f.must(e)
		i.ActorID = actor
		p, e := game.PrepareStoredAction(ctx, testPool, c, pc, i, false)
		f.must(e)
		return p.Preview
	}
	cast := castIntent(srd521.DarkvisionSpell, 2)
	real := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(previewAs(recipient, cast), recipient)))
	if real.Spell != srd521.DarkvisionSpell {
		t.Fatal("no actual special sense")
	}
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	gaze := func(mode string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.FeatureGazeTwoMinds, EntryID: mode}
	}
	yes, no := true, false
	distance := 150
	view := &game.GazeView{Space: combat.Space{DistanceFeet: &distance, LineOfSight: &yes, Cover: "none", Light: "dark", Obscurement: "none"}, Visual: "PRIVATE known painted switch"}
	rule := game.GazeRuling{Recipient: recipient, CasterLocation: f.location(), RecipientLocation: f.location(), SamePlane: &yes, Willing: &yes, Touch: &yes, View: view}
	set := func(r game.GazeRuling) { f.must(en.SetGazeRuling(ctx, f.campaign, testUserID, f.actor, r)) }
	if en.SetGazeRuling(ctx, f.campaign, uuid.New(), f.actor, rule) == nil {
		t.Fatal("foreign")
	}
	bad := rule
	bad.Willing = &no
	set(bad)
	f.refused(gaze(game.GazeConnect), "willing")
	bad = rule
	bad.Touch = &no
	set(bad)
	f.refused(gaze(game.GazeConnect), "touching")
	set(rule)
	p := f.previewIntent(gaze(game.GazeConnect))
	if !p.Available || len(p.Costs) != 1 || p.Costs[0].ResourceID != "bonus-action" || strings.Contains(encodeJSON(t, p), view.Visual) {
		t.Fatalf("initial private preview %+v", p)
	}
	req := f.request(p, uuid.Nil)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	original := receiptAs[game.GazeReceipt](t, result)
	if original.Link.ID != req.ActionID || original.Link.EndRound != 2 || original.Link.Recipient != recipient || f.encounter().Budget.BonusAction {
		t.Fatalf("connection %+v", original)
	}
	perceive := func() string {
		p, err := en.PreviewGaze(ctx, f.campaign, f.actor, game.GazePerceive)
		f.must(err)
		return strings.Join(p.Options, " ")
	}
	if got := perceive(); !strings.Contains(got, view.Visual) || !strings.Contains(got, "creature's Darkvision") {
		t.Fatalf("no true recipient sense %q", got)
	}
	distance = 151
	set(rule)
	if perceive() != "" {
		t.Fatal("darkvision beyond 150ft")
	}
	distance = 150
	view.Space.Obscurement = "heavy"
	set(rule)
	if perceive() != "" {
		t.Fatal("see through heavy fog")
	}
	view.Space.Obscurement = "none"
	set(rule)
	f.refused(gaze(game.GazeMaintain), "unspent Bonus Action")
	f.endTurnAnyway()
	bad = rule
	bad.SamePlane = &no
	bad.Touch = &no
	set(bad)
	f.refused(gaze(game.GazeMaintain), "same-plane")
	rule.Touch = &no
	set(rule)
	p = f.previewIntent(gaze(game.GazeMaintain))
	req = f.request(p, uuid.Nil)
	next := receiptAs[game.GazeReceipt](t, f.roll(req))
	if next.Link.ID != original.Link.ID || next.Link.Latest != req.ActionID || next.Link.EndRound != 3 || f.encounter().Budget.BonusAction {
		t.Fatalf("maintenance %+v", next)
	}
	f.endTurnAnyway()
	if perceive() == "" {
		t.Fatal("ended before own next turn")
	}
	f.endTurnAnyway()
	if perceive() != "" {
		t.Fatal("missed maintenance did not end")
	}
	f.refused(gaze(game.GazeMaintain), "before it ends")
	if f.number(`SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND (llm_response LIKE '%PRIVATE%' OR tool_calls::text LIKE '%PRIVATE%')`, f.campaign) != 0 {
		t.Fatal("private sight leaked")
	}
}
