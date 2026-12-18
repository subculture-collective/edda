//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func lampIntent(id uuid.UUID, ignite bool) game.ActionIntent {
	mode := "extinguish"
	if ignite {
		mode = "ignite"
	}
	return game.ActionIntent{Kind: srd521.ItemUse, EntryID: id.String() + ":lamp-" + mode}
}
func TestIntegrationLampFuel(t *testing.T) {
	c := newClassTable(t, "fighter1.json", 1, 12, 0, nil)
	lamp := c.item("Lamp", "misc", `{"srd521_id":"lamp"}`, false)
	q := lampIntent(lamp, true)
	if p := c.prepare(q); p.Available || !strings.Contains(p.Reason, "Tinderbox") {
		t.Fatalf("missing tinderbox %+v", p)
	}
	c.item("Tinderbox", "misc", `{"srd521_id":"tinderbox"}`, false)
	if p := c.prepare(q); p.Available || !strings.Contains(p.Reason, "Oil") {
		t.Fatalf("missing oil %+v", p)
	}
	oil := c.item("Oil", "misc", `{"srd521_id":"oil"}`, false)
	clock := func(hour int) {
		c.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,1,$2,0,0) ON CONFLICT(campaign_id) DO UPDATE SET day=1,hour=EXCLUDED.hour,minute=0,second=0`, c.campaign, hour)
	}
	clock(8)
	req := c.request(q, uuid.Nil)
	c.rollsBack(req, nil, [2]string{"items", "DELETE"}, [2]string{"items", "UPDATE"}, [2]string{"session_logs", "INSERT"}, [2]string{"turn_attempts", "INSERT"})
	pre := campaignSnapshot(t, c.campaign)
	ctx := engine.WithActor(context.Background(), c.actor)
	tui, err := c.engine().PreviewLamp(ctx, c.campaign, lamp, true)
	c.must(err)
	if !tui.Available || tui.ExpectedRevision != req.ExpectedRevision || campaignSnapshot(t, c.campaign) != pre {
		t.Fatalf("TUI %+v", tui)
	}
	httpCall := movementHTTP(t, c)
	raw := httpCall("GET", "/character/action-preview?kind=item-use&entry_id="+q.EntryID+"&actor_id="+c.actor.String(), "", 200)
	var web game.ActionPreview
	c.must(json.Unmarshal([]byte(raw), &web))
	if !web.Available || web.ExpectedRevision != tui.ExpectedRevision {
		t.Fatalf("web/TUI mismatch %+v", web)
	}

	// Competing confirmations on distinct engines consume a single flask.
	var results [2]*engine.TurnResult
	var errs [2]error
	engines := []*engine.Engine{c.engine(), c.engine()}
	var wg sync.WaitGroup
	for i, e := range engines {
		wg.Add(1)
		go func(i int, e *engine.Engine) {
			defer wg.Done()
			results[i], errs[i] = e.ConfirmAction(ctx, c.campaign, req)
		}(i, e)
	}
	wg.Wait()
	if errs[0] != nil && errs[1] != nil {
		t.Fatal(errs)
	}
	for i, err := range errs {
		if errors.Is(err, engine.ErrTurnInProgress) {
			results[i], errs[i] = c.engine().ConfirmAction(ctx, c.campaign, req)
		}
		c.must(errs[i])
	}
	if !sameTurnResult(results[0], results[1]) {
		t.Fatal("competing receipt")
	}
	result := results[0]
	call := movementHTTP(t, c)
	history := call("GET", "/history", "", 200)
	if strings.Contains(history, "remaining_seconds") || strings.Contains(history, "oil_flask_used") {
		t.Fatal("private fuel leaked")
	}
	r := receiptAs[srd521.ItemReceipt](t, result)
	if r.Lamp == nil || !r.Lamp.OilFlaskUsed || r.Lamp.After.Remaining != 21600 || r.Action != "bonus" {
		t.Fatal(r)
	}
	if !sameTurnResult(result, c.confirm(req)) {
		t.Fatal("replay changed")
	}
	read := func(now int) *game.LightEmitter {
		_, pc, err := game.ReadActionSnapshot(ctx, testPool, c.campaign, c.actor, testUserID, false)
		c.must(err)
		e, err := game.ReadCarriedIllumination(ctx, testPool, c.campaign, pc, now, false)
		c.must(err)
		return e
	}
	if e := read(28800); e == nil || !e.Lamp || e.BrightFeet != 15 || e.DimFeet != 30 {
		t.Fatalf("emitter %+v", e)
	}
	// Use the actual shared sight resolver: brighten only at known distance.
	f := &spatialFixture{t: t, actor: c.actor, campaign: c.campaign, target: c.foe(15, "none"), dice: &spatialDice{}}
	f.senses(`{"darkvision_feet":0}`)
	for _, dist := range []int{15, 30, 45, 46} {
		f.facts(fmt.Sprintf(`"distance_feet":%d,"line_of_sight":true,"cover":"none","light":"dark","obscurement":"none"`, dist))
		p := f.sight(f.target)
		if dist == 46 {
			if p.Available {
				t.Fatal("beyond 45 feet lit")
			}
			continue
		}
		if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Lamp") {
			t.Fatalf("light %d: %+v", dist, p)
		}
		if (dist > 15) != strings.Contains(strings.Join(p.Options, " "), "Disadvantage") {
			t.Fatalf("brightness %d %+v", dist, p)
		}
	}
	clock(10)
	off := c.request(lampIntent(lamp, false), uuid.Nil)
	c.rollsBack(off, nil, [2]string{"items", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	extinguished := receiptAs[srd521.ItemReceipt](t, c.confirm(off))
	if extinguished.Lamp.After.Remaining != 14400 || extinguished.Lamp.After.LitAt != nil || extinguished.Action != "utilize" || read(36000) != nil {
		t.Fatal(extinguished)
	}
	clock(12)
	relight := receiptAs[srd521.ItemReceipt](t, c.confirm(c.request(q, uuid.Nil)))
	if relight.Lamp.OilFlaskUsed || relight.Lamp.After.Remaining != 14400 {
		t.Fatal(relight)
	}
	if read(57599) == nil || read(57600) != nil {
		t.Fatal("fuel boundary")
	}
	clock(16)
	if p := c.prepare(q); p.Available || !strings.Contains(p.Reason, "Oil") {
		t.Fatal(p)
	}
	if p := c.prepare(lampIntent(lamp, false)); p.Available {
		t.Fatal("free extinguish")
	}
	var n int
	c.must(testPool.QueryRow(ctx, `SELECT count(*) FROM items WHERE id=$1`, oil).Scan(&n))
	if n != 0 {
		t.Fatal("oil not consumed")
	}
}
func TestIntegrationLampEncounterBudget(t *testing.T) {
	f := newThiefTable(t, 9, false)
	lamp := f.item("Lamp", `{"srd521_id":"lamp"}`, false)
	another := f.item("Lamp", `{"srd521_id":"lamp"}`, false)
	f.item("Tinderbox", `{"srd521_id":"tinderbox"}`, false)
	f.item("Oil", `{"srd521_id":"oil"}`, false)
	f.item("Oil", `{"srd521_id":"oil"}`, false)
	f.exec(`UPDATE items SET rarity='common' WHERE campaign_id=$1 AND properties->>'srd521_id' IN ('lamp','tinderbox','oil')`, f.campaign)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	q := lampIntent(lamp, true)
	f.act(q.Kind, q.EntryID, uuid.Nil)
	if f.encounter().Budget.BonusAction || !f.encounter().Budget.Action {
		t.Fatal("wrong ignition cost")
	}
	f.refused(lampIntent(another, true), "bonus action")
	off := lampIntent(lamp, false)
	f.act(off.Kind, off.EntryID, uuid.Nil)
	if f.encounter().Budget.Action {
		t.Fatal("free extinguish")
	}
}

func TestIntegrationWarlockStartingLampConsumesUnpackedOil(t *testing.T) {
	c := newChoiceTable(t, "warlock", 1, 10, 0)
	a := game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}
	confirmChoiceOnce(t, c, a, [2]string{"items", "INSERT"})
	item := func(slug string, quantity int) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		c.must(testPool.QueryRow(t.Context(), `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties->>'srd521_id'=$3 AND quantity=$4`, c.campaign, c.actor, slug, quantity).Scan(&id))
		return id
	}
	pack := item("scholars-pack", 1)
	c.confirm(c.request(game.ActionIntent{Kind: srd521.ItemUse, EntryID: pack.String() + ":unpack"}, uuid.Nil))
	lamp := item("lamp", 1)
	oil := item("oil", 10)
	tinderbox := item("tinderbox", 1)
	intent := lampIntent(lamp, true)
	c.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,1,8,0,0) ON CONFLICT(campaign_id) DO UPDATE SET day=1,hour=8,minute=0,second=0`, c.campaign)
	req := c.request(intent, uuid.Nil)
	c.rollsBack(req, nil, [2]string{"items", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	first := receiptAs[srd521.ItemReceipt](t, c.confirm(req))
	second := receiptAs[srd521.ItemReceipt](t, c.confirm(req))
	if first.Lamp == nil || second.Lamp == nil || !first.Lamp.OilFlaskUsed || !second.Lamp.OilFlaskUsed || first.Lamp.After.Remaining != 21600 || item("oil", 9) != oil || item("tinderbox", 1) != tinderbox {
		t.Fatalf("bad creation-to-lamp receipt: %+v %+v", first, second)
	}
	var gold int
	c.must(testPool.QueryRow(t.Context(), `SELECT COALESCE(sum((properties->>'srd521_gold')::int),0) FROM items WHERE campaign_id=$1 AND player_character_id=$2`, c.campaign, c.actor).Scan(&gold))
	if gold != 15 {
		t.Fatalf("using granted Lamp charged coins: %d", gold)
	}
}

func TestIntegrationTinderboxExposedCandleAndTorch(t *testing.T) {
	for _, tc := range []struct {
		id          string
		bright, dim int
	}{{"candle", 5, 5}, {"torch", 20, 20}} {
		t.Run(tc.id, func(t *testing.T) {
			c := newClassTable(t, "fighter1.json", 1, 12, 0, nil)
			c.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,1,8,0,0) ON CONFLICT(campaign_id) DO UPDATE SET day=1,hour=8,minute=0,second=0`, c.campaign)
			item := c.item("Source flame", "misc", `{"srd521_id":"`+tc.id+`"}`, false)
			intent := lampIntent(item, true)
			if p := c.prepare(intent); p.Available || !strings.Contains(p.Reason, "Tinderbox") {
				t.Fatal(p)
			}
			c.item("Tinderbox", "misc", `{"srd521_id":"tinderbox"}`, false)
			read := func(now int) *game.LightEmitter {
				_, pc, err := game.ReadActionSnapshot(t.Context(), testPool, c.campaign, c.actor, testUserID, false)
				c.must(err)
				emitter, err := game.ReadCarriedIllumination(t.Context(), testPool, c.campaign, pc, now, false)
				c.must(err)
				return emitter
			}
			req := c.request(intent, uuid.Nil)
			if read(28800) != nil {
				t.Fatal("preview lit flame")
			}
			c.rollsBack(req, nil, [2]string{"items", "UPDATE"}, [2]string{"session_logs", "INSERT"})
			a := receiptAs[srd521.ItemReceipt](t, c.confirm(req))
			b := receiptAs[srd521.ItemReceipt](t, c.confirm(req))
			if a.Lamp == nil || b.Lamp == nil || a.Lamp.After.Remaining != 3600 || b.Lamp.After.Remaining != 3600 || a.Lamp.OilFlaskUsed || a.Action != "bonus" {
				t.Fatalf("non-atomic ignition: %+v %+v", a, b)
			}
			emitter := read(32399)
			if emitter == nil || emitter.BrightFeet != tc.bright || emitter.DimFeet != tc.dim || !slices.Contains(emitter.CarriedSources, srd521.EquipmentIdentityForSlug(tc.id)) || read(32400) != nil {
				t.Fatalf("wrong light or one-hour boundary: %+v", emitter)
			}
			c.exec("UPDATE campaign_time SET hour=9 WHERE campaign_id=$1", c.campaign)
			if c.prepare(intent).Available || c.prepare(lampIntent(item, false)).Available {
				t.Fatal("spent fuel reset or unsupported snuffing")
			}
		})
	}
}

func TestIntegrationHoodedLanternFuel(t *testing.T) {
	c := newClassTable(t, "fighter1.json", 1, 12, 0, nil)
	lamp := c.item("Hooded Lantern", "misc", `{"srd521_id":"hooded-lantern"}`, false)
	q := lampIntent(lamp, true)
	if p := c.prepare(q); p.Available || !strings.Contains(p.Reason, "Tinderbox") {
		t.Fatalf("missing tinderbox %+v", p)
	}
	c.item("Tinderbox", "misc", `{"srd521_id":"tinderbox"}`, false)
	if p := c.prepare(q); p.Available || !strings.Contains(p.Reason, "Oil") {
		t.Fatalf("missing oil %+v", p)
	}
	oil := c.item("Oil", "misc", `{"srd521_id":"oil"}`, false)
	clock := func(hour int) {
		c.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,1,$2,0,0) ON CONFLICT(campaign_id) DO UPDATE SET day=1,hour=EXCLUDED.hour,minute=0,second=0`, c.campaign, hour)
	}
	clock(8)
	req := c.request(q, uuid.Nil)
	c.rollsBack(req, nil, [2]string{"items", "DELETE"}, [2]string{"items", "UPDATE"}, [2]string{"session_logs", "INSERT"}, [2]string{"turn_attempts", "INSERT"})
	pre := campaignSnapshot(t, c.campaign)
	ctx := engine.WithActor(context.Background(), c.actor)
	tui, err := c.engine().PreviewLamp(ctx, c.campaign, lamp, true)
	c.must(err)
	if !tui.Available || tui.ExpectedRevision != req.ExpectedRevision || campaignSnapshot(t, c.campaign) != pre {
		t.Fatalf("TUI %+v", tui)
	}
	httpCall := movementHTTP(t, c)
	raw := httpCall("GET", "/character/action-preview?kind=item-use&entry_id="+q.EntryID+"&actor_id="+c.actor.String(), "", 200)
	var web game.ActionPreview
	c.must(json.Unmarshal([]byte(raw), &web))
	if !web.Available || web.ExpectedRevision != tui.ExpectedRevision {
		t.Fatalf("web/TUI mismatch %+v", web)
	}

	// Competing confirmations on distinct engines consume a single flask.
	var results [2]*engine.TurnResult
	var errs [2]error
	engines := []*engine.Engine{c.engine(), c.engine()}
	var wg sync.WaitGroup
	for i, e := range engines {
		wg.Add(1)
		go func(i int, e *engine.Engine) {
			defer wg.Done()
			results[i], errs[i] = e.ConfirmAction(ctx, c.campaign, req)
		}(i, e)
	}
	wg.Wait()
	if errs[0] != nil && errs[1] != nil {
		t.Fatal(errs)
	}
	for i, err := range errs {
		if errors.Is(err, engine.ErrTurnInProgress) {
			results[i], errs[i] = c.engine().ConfirmAction(ctx, c.campaign, req)
		}
		c.must(errs[i])
	}
	if !sameTurnResult(results[0], results[1]) {
		t.Fatal("competing receipt")
	}
	result := results[0]
	call := movementHTTP(t, c)
	history := call("GET", "/history", "", 200)
	if strings.Contains(history, "remaining_seconds") || strings.Contains(history, "oil_flask_used") {
		t.Fatal("private fuel leaked")
	}
	r := receiptAs[srd521.ItemReceipt](t, result)
	if r.Lamp == nil || !r.Lamp.OilFlaskUsed || r.Lamp.After.Remaining != 21600 || r.Action != "bonus" {
		t.Fatal(r)
	}
	if !sameTurnResult(result, c.confirm(req)) {
		t.Fatal("replay changed")
	}
	read := func(now int) *game.LightEmitter {
		_, pc, err := game.ReadActionSnapshot(ctx, testPool, c.campaign, c.actor, testUserID, false)
		c.must(err)
		e, err := game.ReadCarriedIllumination(ctx, testPool, c.campaign, pc, now, false)
		c.must(err)
		return e
	}
	if e := read(28800); e == nil || !e.Lamp || e.BrightFeet != 30 || e.DimFeet != 30 {
		t.Fatalf("emitter %+v", e)
	}
	// Use the actual shared sight resolver: brighten only at known distance.
	f := &spatialFixture{t: t, actor: c.actor, campaign: c.campaign, target: c.foe(15, "none"), dice: &spatialDice{}}
	f.senses(`{"darkvision_feet":0}`)
	for _, dist := range []int{30, 31, 60, 61} {
		f.facts(fmt.Sprintf(`"distance_feet":%d,"line_of_sight":true,"cover":"none","light":"dark","obscurement":"none"`, dist))
		p := f.sight(f.target)
		if dist == 61 {
			if p.Available {
				t.Fatal("beyond 60 feet lit")
			}
			continue
		}
		if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Hooded Lantern") {
			t.Fatalf("light %d: %+v", dist, p)
		}
		if (dist > 30) != strings.Contains(strings.Join(p.Options, " "), "Disadvantage") {
			t.Fatalf("brightness %d %+v", dist, p)
		}
	}
	clock(10)
	off := c.request(lampIntent(lamp, false), uuid.Nil)
	c.rollsBack(off, nil, [2]string{"items", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	extinguished := receiptAs[srd521.ItemReceipt](t, c.confirm(off))
	if extinguished.Lamp.After.Remaining != 14400 || extinguished.Lamp.After.LitAt != nil || extinguished.Action != "utilize" || read(36000) != nil {
		t.Fatal(extinguished)
	}
	clock(12)
	relight := receiptAs[srd521.ItemReceipt](t, c.confirm(c.request(q, uuid.Nil)))
	if relight.Lamp.OilFlaskUsed || relight.Lamp.After.Remaining != 14400 {
		t.Fatal(relight)
	}
	if read(57599) == nil || read(57600) != nil {
		t.Fatal("fuel boundary")
	}
	clock(16)
	if p := c.prepare(q); p.Available || !strings.Contains(p.Reason, "Oil") {
		t.Fatal(p)
	}
	if p := c.prepare(lampIntent(lamp, false)); p.Available {
		t.Fatal("free extinguish")
	}
	var n int
	c.must(testPool.QueryRow(ctx, `SELECT count(*) FROM items WHERE id=$1`, oil).Scan(&n))
	if n != 0 {
		t.Fatal("oil not consumed")
	}
}
