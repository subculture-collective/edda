//go:build integration

package handlers_test

import (
	"context"
	"errors"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"strings"
	"sync"
	"testing"
)

func TestIntegrationDehydration(t *testing.T) {
	ctx := context.Background()
	f, ration, _ := nutritionFixture(t, "small")
	e := f.featureEngine()
	yes := true
	scene := func() *game.RulingScene {
		s, err := e.RulingScene(ctx, f.campaign, testUserID, f.actor)
		f.must(err)
		if s.Nutrition == nil || len(s.Nutrition.Waterskins) != 1 {
			t.Fatal("known source skin unavailable", s.Nutrition)
		}
		return s
	}
	s := scene()
	skin := s.Nutrition.Waterskins[0].ID
	var fake uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) SELECT campaign_id,player_character_id,'Copied skin',item_type,rarity,1,properties FROM items WHERE id=$1 RETURNING id`, skin).Scan(&fake))
	dec := func(p int, fills ...int) game.NutritionDeclaration {
		s := scene()
		d := game.NutritionDeclaration{Actor: f.actor, Location: *s.Location, Revision: s.Nutrition.Revision, WholeDay: &yes, Water: &game.WaterDeclaration{Pints: &p}}
		if p > 0 {
			d.Water.Source = "GM adjudicated potable spring"
			d.Water.Available = p
			d.Water.Waterskin = &skin
			d.Water.Empty = &yes
			d.Water.Fills = fills
		}
		return d
	}
	refuse := func(d game.NutritionDeclaration) {
		t.Helper()
		before := campaignSnapshot(t, f.campaign)
		if _, err := e.DeclareNutritionDay(ctx, f.campaign, testUserID, d); err == nil {
			t.Fatal("invalid water day accepted", d)
		}
		if campaignSnapshot(t, f.campaign) != before {
			t.Fatal("refusal mutated")
		}
	}
	settle := func(d game.NutritionDeclaration) *game.NutritionReceipt {
		t.Helper()
		f.faces.faces = nil
		f.faces.calls = 0
		r, err := e.DeclareNutritionDay(ctx, f.campaign, testUserID, d)
		f.must(err)
		if f.faces.calls != 0 {
			t.Fatal("dehydration unexpectedly rolled")
		}
		before := campaignSnapshot(t, f.campaign)
		again, err := e.DeclareNutritionDay(ctx, f.campaign, testUserID, d)
		f.must(err)
		if !jsonEqual(t, r, again) || before != campaignSnapshot(t, f.campaign) {
			t.Fatal("water duplicate mutated")
		}
		return r
	}
	wrong := dec(3, 3)
	wrong.Water.Waterskin = &fake
	refuse(wrong)
	wrong = dec(5, 5)
	refuse(wrong)
	wrong = dec(4, 4)
	wrong.Water.Available = 3
	refuse(wrong)
	wrong = dec(3, 2)
	refuse(wrong)
	wrong = dec(0)
	wrong.Water.Pints = nil
	refuse(wrong)
	wrong = dec(4, 4)
	wrong.Revision = "stale"
	refuse(wrong)
	d := dec(3, 3)
	r := settle(d)
	if r.Day != 1 || r.Water.Exhaustion == nil || r.Water.Exhaustion.After != 1 || r.Water.WaterskinSource == nil {
		t.Fatalf("below half %+v", r.Water)
	}
	if _, err := testPool.Exec(ctx, `UPDATE campaign_time SET day=3 WHERE campaign_id=$1`, f.campaign); err == nil {
		t.Fatal("skipped tracked water")
	}
	if _, err := testPool.Exec(ctx, `DELETE FROM campaign_time WHERE campaign_id=$1`, f.campaign); err == nil {
		t.Fatal("deleted tracked water clock")
	}
	half := dec(4, 4)
	r = settle(half)
	if r.Day != 2 || r.Water.Exhaustion != nil || len(r.Water.Unlocked) != 0 {
		t.Fatalf("half %+v", r.Water)
	}
	// Introduce food tracking by closing both in the same real transaction.
	full := dec(8, 4, 4)
	q := 2
	full.Quarters = &q
	full.Item = &ration
	full.Discard = &yes
	for _, stage := range [][2]string{{"items", "UPDATE"}, {"player_characters", "UPDATE"}, {"session_logs", "INSERT"}, {"campaign_time", "UPDATE"}} {
		restore := rejectWrite(t, stage[0], stage[1])
		refuse(full)
		restore()
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := e.DeclareNutritionDay(ctx, f.campaign, testUserID, full)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	wins := 0
	for err := range results {
		if err == nil {
			wins++
		} else if !errors.Is(err, engine.ErrTurnInProgress) {
			f.must(err)
		}
	}
	if wins == 0 {
		t.Fatal("no racing combined day commit")
	}
	if f.number(`SELECT quantity FROM items WHERE id=$1`, ration) != 9 {
		t.Fatal("racing combined day consumed more than one ration")
	}

	r = settle(full)
	if r.Day != 3 || len(r.Water.Unlocked) != 1 || r.Check != nil || r.Quarters != 2 {
		t.Fatalf("both %+v", r)
	}
	missingFood := dec(0)
	refuse(missingFood)
	missingWater := dec(0)
	missingWater.Water = nil
	missingWater.Quarters = &q
	missingWater.Item = &ration
	missingWater.Discard = &yes
	refuse(missingWater)
	// A foreign owner cannot replay a private water receipt.
	if _, err := e.DeclareNutritionDay(ctx, f.campaign, uuid.New(), full); err == nil {
		t.Fatal("foreign owner replay")
	}
	r = settle(func() game.NutritionDeclaration {
		x := dec(0)
		x.Quarters = &q
		x.Item = &ration
		x.Discard = &yes
		return x
	}())
	if r.Day != 4 || r.Water.Exhaustion == nil || r.Water.Exhaustion.After != 2 {
		t.Fatalf("zero %+v", r)
	}
	var stats []byte
	f.must(testPool.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&stats))
	ex, err := srd521.DecodeExhaustion(stats)
	f.must(err)
	if len(ex.Levels) != 2 || ex.Levels[0].Source != srd521.DehydrationSource || ex.Levels[0].NonRemovable || !ex.Levels[1].NonRemovable {
		t.Fatalf("source lock %+v", ex)
	}
	h, err := game.ReadWaterHistory(stats)
	f.must(err)
	if h == nil || h.LastDay != 4 || len(h.Days) != 4 {
		t.Fatalf("water history %+v", h)
	}
	food, err := game.ReadNutritionHistory(stats)
	f.must(err)
	if food == nil || food.LastDay != 4 || len(food.Days) != 2 {
		t.Fatalf("food history %+v", food)
	}
	if strings.Contains(f.characterBody(), game.WaterKey) || strings.Contains(f.characterBody(), "GM adjudicated potable spring") {
		t.Fatal("water private source disclosed")
	}
	var leaked bool
	f.must(testPool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND tool_calls->0->>'Tool'=$2 AND (tool_calls::text LIKE '%waterskin_id%' OR tool_calls::text LIKE '%available_pints%' OR tool_calls::text LIKE '%potable spring%'))`, f.campaign, game.NutritionTool).Scan(&leaked))
	if leaked {
		t.Fatal("private water proof leaked")
	}
	// Completing a normal rest only removes the prior now-unlocked source.
	f.act(srd521.LongRest, "", uuid.Nil)
	f.must(testPool.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&stats))
	ex, err = srd521.DecodeExhaustion(stats)
	f.must(err)
	if len(ex.Levels) != 1 || !ex.Levels[0].NonRemovable {
		t.Fatal("ordinary rest did not preserve locked new dehydration", ex)
	}

	// Establish independent actual malnutrition and recover only water while food is still inadequate.
	low := dec(8, 4, 4)
	quarter := 1
	low.Quarters = &quarter
	low.Item = &ration
	low.Discard = &yes
	mod, _, err := srd521.CheckModifier(f.sheet(), srd521.Check{Kind: srd521.SavingThrow, Ability: "constitution"})
	f.must(err)
	f.faces.faces = []int{9 - mod.Value}
	f.faces.calls = 0
	r, err = e.DeclareNutritionDay(ctx, f.campaign, testUserID, low)
	f.must(err)
	if r.Check == nil || r.Check.Outcome != "failure" || r.Exhaustion == nil || len(r.Water.Unlocked) != 1 || f.faces.calls != 1 {
		t.Fatal("combined independent sources", r)
	}
	f.must(testPool.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&stats))
	ex, err = srd521.DecodeExhaustion(stats)
	f.must(err)
	if len(ex.Levels) != 2 || ex.Levels[0].NonRemovable || ex.Levels[1].Source != srd521.MalnutritionSource || !ex.Levels[1].NonRemovable {
		t.Fatal("full water unlocked food or failed to unlock water", ex)
	}

}
