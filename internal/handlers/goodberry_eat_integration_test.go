//go:build integration

package handlers_test

import (
	"context"

	"errors"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"sync"
	"testing"
)

func TestIntegrationGoodberryEatTransferNutrition(t *testing.T) {
	ctx := context.Background()
	e := newRangerEnv(t, "Actual Goodberry consumption", "goodberry")
	e.setClock(28800)
	cast := e.request(e.spell("goodberry", 1), e.mira)
	e.confirm(cast)
	var id, second uuid.UUID
	e.must(testPool.QueryRow(ctx, `SELECT id FROM items WHERE campaign_id=$1 AND properties?'srd521_goodberry' ORDER BY id LIMIT 1`, e.campaign).Scan(&id))
	e.must(testPool.QueryRow(ctx, `SELECT id FROM items WHERE campaign_id=$1 AND properties?'srd521_goodberry' ORDER BY id LIMIT 1 OFFSET 1`, e.campaign).Scan(&second))
	if e.scalar(`SELECT count(*)::text FROM srd521_goodberry_sources WHERE campaign_id=$1 AND cast_id=$2`, e.campaign, cast.ActionID) != "10" {
		t.Fatal("creation did not bind actual items")
	}
	var copied uuid.UUID
	e.must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) SELECT campaign_id,player_character_id,name,item_type,rarity,quantity,properties FROM items WHERE id=$1 RETURNING id`, id).Scan(&copied))
	intent := func(actor, item uuid.UUID, suffix string) game.ActionIntent {
		return game.ActionIntent{ActorID: actor, Kind: srd521.ItemUse, EntryID: item.String() + suffix}
	}
	if e.prepare(intent(e.mira, copied, ":eat")).Available {
		t.Fatal("copied item qualified")
	}
	if e.prepare(intent(e.bram, id, ":eat")).Available {
		t.Fatal("unowned berry qualified")
	}
	if e.prepare(intent(e.mira, id, ":eat:give")).Available {
		t.Fatal("compound entry qualified")
	}
	if e.prepare(intent(e.mira, id, "")).Available {
		t.Fatal("nonbonus generic item action qualified")
	}
	transfer := e.request(intent(e.mira, id, ":give"), e.bram)
	refuse := func(r engine.PreparedAction) {
		t.Helper()
		before := campaignSnapshot(t, e.campaign)
		if _, err := e.engine().ConfirmAction(ctx, e.campaign, r); err == nil {
			t.Fatal("invalid confirmation accepted", r)
		}
		if before != campaignSnapshot(t, e.campaign) {
			t.Fatal("rejected operation mutated")
		}
	}
	bad := transfer
	bad.TargetID = uuid.New()
	refuse(bad)
	for _, stage := range [][2]string{{"srd521_goodberry_sources", "UPDATE"}, {"items", "UPDATE"}, {"session_logs", "INSERT"}} {
		restore := rejectWrite(t, stage[0], stage[1])
		refuse(transfer)
		restore()
		if e.scalar(`SELECT holder_id::text FROM srd521_goodberry_sources WHERE item_id=$1`, id) != e.mira.String() {
			t.Fatal("partial holder")
		}
	}
	got := receiptAs[srd521.ItemReceipt](t, e.confirm(transfer))
	if got.Goodberry == nil || !got.Goodberry.Transferred || got.Action != "hand-over" || !sameTurnResult(e.confirm(transfer), e.confirm(transfer)) {
		t.Fatal("transfer", got)
	}
	if e.scalar(`SELECT holder_id::text FROM srd521_goodberry_sources WHERE item_id=$1`, id) != e.bram.String() || e.scalar(`SELECT expires_at::text FROM srd521_goodberry_sources WHERE item_id=$1`, id) != "115200" {
		t.Fatal("actual transfer altered expiry")
	}
	if e.prepare(intent(e.mira, id, ":eat")).Available {
		t.Fatal("former owner retained access")
	}
	// At exact day-two start, the berry is still unexpired, but its consumed
	// nourishment runs independently to the end of day two (not cast expiry).
	e.setClock(86400)
	e.exec(`UPDATE player_characters SET hp=9,stats=jsonb_set(stats,'{srd521_size}','"medium"'::jsonb) WHERE id=$1`, e.bram)
	eat := e.request(intent(e.bram, id, ":eat"))
	if e.dice.calls != 0 {
		t.Fatal("eat preview rolled")
	}
	bad = eat
	bad.TargetID = e.mira
	refuse(bad)
	for _, stage := range [][2]string{{"srd521_goodberry_sources", "UPDATE"}, {"items", "DELETE"}, {"player_characters", "UPDATE"}, {"session_logs", "INSERT"}} {
		restore := rejectWrite(t, stage[0], stage[1])
		refuse(eat)
		restore()
		if e.scalar(`SELECT count(*)::text FROM srd521_goodberry_sources WHERE item_id=$1 AND consumed_at IS NULL`, id) != "1" {
			t.Fatal("partial consumed interval")
		}
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); _, err := e.engine().ConfirmAction(ctx, e.campaign, eat); results <- err }()
	}
	wg.Wait()
	close(results)
	wins := 0
	for err := range results {
		if err == nil {
			wins++
		} else if !errors.Is(err, engine.ErrTurnInProgress) {
			e.must(err)
		}
	}
	if wins == 0 {
		t.Fatal("no eat commit")
	}
	rec := receiptAs[srd521.ItemReceipt](t, e.confirm(eat))
	if rec.Goodberry == nil || rec.Action != "bonus" || rec.Goodberry.HPBefore != 9 || rec.Goodberry.HPAfter != 10 || rec.Goodberry.NourishedUntil != 172800 || e.scalar(`SELECT count(*)::text FROM items WHERE id=$1`, id) != "0" || e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, e.bram) != "10" {
		t.Fatalf("actual eat %+v", rec)
	}
	if !sameTurnResult(e.confirm(eat), e.confirm(eat)) {
		t.Fatal("receipt replay")
	}
	if e.prepare(intent(e.bram, id, ":eat")).Available {
		t.Fatal("eaten berry available")
	}
	var leaked bool
	e.must(testPool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND (tool_calls::text LIKE '%'||$2::text||'%' OR tool_calls::text LIKE '%'||$3::text||'%'))`, e.campaign, id, second).Scan(&leaked))
	if leaked {
		t.Fatal("private generated/consumed berry UUID leaked to public history")
	}

	covered, partial, err := game.GoodberryDayCoverage(ctx, testPool, e.campaign, e.bram, 2)
	e.must(err)
	if !covered || partial {
		t.Fatal("actual full day not covered")
	}
	covered, partial, err = game.GoodberryDayCoverage(ctx, testPool, e.campaign, e.mira, 2)
	e.must(err)
	if covered || partial {
		t.Fatal("caster got consumer nourishment")
	}
	eng := e.engine()
	scene, err := eng.RulingScene(ctx, e.campaign, testUserID, e.bram)
	e.must(err)
	if scene.Nutrition == nil || !scene.Nutrition.GoodberryCovered {
		t.Fatalf("food owner did not consume interval %+v", scene.Nutrition)
	}
	yes := true
	q := 4
	settle := game.NutritionDeclaration{Actor: e.bram, Location: *scene.Location, Revision: scene.Nutrition.Revision, WholeDay: &yes, Quarters: &q, GoodberryNourished: true}
	nutrition, err := eng.DeclareNutritionDay(ctx, e.campaign, testUserID, settle)
	e.must(err)
	if !nutrition.GoodberryNourished || nutrition.RationID != nil || nutrition.Check != nil || nutrition.Exhaustion != nil || nutrition.TimeAfter != 172800 {
		t.Fatal("nourished day settled wrong", nutrition)
	}
	// At the original berry creation expiry, unconsumed items remain unavailable;
	// eating was actual day-one duration, never renewed by handover.
	if e.prepare(intent(e.mira, second, ":eat")).Available {
		t.Fatal("expired berry qualified")
	}
	scene, err = eng.RulingScene(ctx, e.campaign, testUserID, e.bram)
	e.must(err)
	if scene.Nutrition == nil || scene.Nutrition.GoodberryCovered {
		t.Fatal("stale nourishment extended into another day")
	}
}

func TestIntegrationGoodberryEncounterBonus(t *testing.T) {
	ctx := context.Background()
	e := newRangerEnv(t, "Berry encounter bonus owner", "goodberry")
	e.setClock(28800)
	e.cast("goodberry", 1, e.mira)
	var one, two uuid.UUID
	e.must(testPool.QueryRow(ctx, `SELECT id FROM items WHERE campaign_id=$1 AND properties?'srd521_goodberry' ORDER BY id LIMIT 1`, e.campaign).Scan(&one))
	e.must(testPool.QueryRow(ctx, `SELECT id FROM items WHERE campaign_id=$1 AND properties?'srd521_goodberry' ORDER BY id LIMIT 1 OFFSET 1`, e.campaign).Scan(&two))
	e.exec(`UPDATE player_characters SET hp=50 WHERE id=$1`, e.mira)
	startWaveEncounter(t, e, true)
	intent := func(id uuid.UUID, entry string) game.ActionIntent {
		return game.ActionIntent{ActorID: e.mira, Kind: srd521.ItemUse, EntryID: id.String() + entry}
	}
	if e.prepare(intent(two, ":give")).Available {
		t.Fatal("encounter transfer exposed")
	}
	hp := e.encounter().Active().HP
	req := e.request(intent(one, ":eat"))
	r := receiptAs[srd521.ItemReceipt](t, e.confirm(req))
	turn := e.encounter()
	if r.Goodberry == nil || r.Goodberry.HPAfter != hp+1 || turn.Active().HP != hp+1 || turn.Budget.BonusAction || !turn.Budget.Action {
		t.Fatalf("not actual bonus only: %+v %+v", r, turn.Budget)
	}
	if e.prepare(intent(two, ":eat")).Available {
		t.Fatal("second bonus action accepted")
	}
	if !sameTurnResult(e.confirm(req), e.confirm(req)) {
		t.Fatal("receipt replay")
	}
	if e.scalar(`SELECT count(*)::text FROM srd521_goodberry_sources WHERE campaign_id=$1 AND consumed_at IS NOT NULL`, e.campaign) != "1" {
		t.Fatal("duplicate consumed")
	}
}
