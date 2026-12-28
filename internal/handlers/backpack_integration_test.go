//go:build integration

package handlers_test

import (
	"encoding/json"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"net/http"
	"strings"
	"testing"
)

func backpackQuery(bag uuid.UUID, ids ...uuid.UUID) string {
	return coinQuery(srd521.BackpackStore, bag.String(), "items", joinIDs(ids))
}
func TestIntegrationBackpackCapacity1725(t *testing.T) {
	f := newCoinFixture(t, fighterStats(t), `{"srd521_gold":20}`)
	bag := f.item("Backpack", "misc", bought(srd521.BackpackIdentity), false, 1)
	otherBag := f.item("Other Backpack", "misc", bought(srd521.BackpackIdentity), false, 1)
	a := f.item("First stack", "misc", bought(itemVariant("torch", "standard")), false, 20)
	b := f.item("Second stack", "misc", bought(itemVariant("torch", "standard")), false, 10)
	c := f.item("Extra torch", "misc", bought(itemVariant("torch", "standard")), false, 1)
	volumeOnly := f.item("Large torch", "misc", bought(itemVariant("torch", "standard")), false, 1)
	unmeasured := f.item("Unmeasured torch", "misc", bought(itemVariant("torch", "standard")), false, 1)
	noWeight := f.item("Unknown artifact", "misc", "{}", false, 1)
	measure := func(router http.Handler, item uuid.UUID, volume int, code int) {
		body := fmt.Sprintf(`{"actor_id":%q,"item_id":%q,"unit_volume_milli_cuft":%d}`, f.actor, item, volume)
		res := f.call(router, http.MethodPost, "/rulings/backpack-volume", body)
		if res.Code != code {
			t.Fatalf("measure wanted %d got %d %s", code, res.Code, res.Body)
		}
	}
	measure(f.stranger, a, 25, 404)
	measure(f.router, a, 0, 422)
	measure(f.router, uuid.New(), 25, 409)
	measure(f.router, noWeight, 25, 409)
	measure(f.router, otherBag, 25, 409)
	measure(f.router, a, 25, 204)
	measure(f.router, b, 50, 204)
	measure(f.router, c, 1, 204)
	measure(f.router, volumeOnly, 1100, 204)
	unavailable := func(query, want string) {
		p := f.preview(query)
		if p.Available || !strings.Contains(p.Reason, want) {
			t.Fatal(p, want)
		}
	}
	unavailable(backpackQuery(bag, a, b, c), "30 lb")
	unavailable(backpackQuery(bag, volumeOnly), "1 cubic foot")
	unavailable(backpackQuery(bag, noWeight), "Unknown artifact: ")
	// Gear nobody measured takes a cubic foot for every 30 pounds, and an empty bag folds up.
	if p := f.preview(backpackQuery(bag, unmeasured, otherBag)); !p.Available {
		t.Fatal(p)
	}
	unavailable(backpackQuery(bag, bag), "itself")
	unavailable(backpackQuery(bag, uuid.New()), "owned items")
	state := func() *game.BackpackState {
		res := f.call(f.router, http.MethodGet, "/character/backpacks?actor_id="+f.actor.String(), "")
		if res.Code != 200 {
			t.Fatal(res.Code, res.Body)
		}
		var state game.BackpackState
		f.must(json.Unmarshal(res.Body.Bytes(), &state))
		return &state
	}
	get := func(state *game.BackpackState) game.BackpackSummary {
		for _, v := range state.Bags {
			if v.ID == bag {
				return v
			}
		}
		t.Fatal("missing bag")
		return game.BackpackSummary{}
	}
	if res := f.call(f.stranger, http.MethodGet, "/character/backpacks?actor_id="+f.actor.String(), ""); res.Code != 404 {
		t.Fatal(res.Code, res.Body)
	}
	before := f.snapshot()
	p := f.preview(backpackQuery(bag, a, b))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "30 lb.") || !strings.Contains(strings.Join(p.Options, " "), "1000 thousandths of a cubic foot. It holds 30 lb. and 1 cubic foot.") || f.snapshot() != before {
		t.Fatal(p)
	}
	req := f.request(p, uuid.Nil)
	f.rollsBack(req, "UPDATE items", "INSERT turn_attempts", "INSERT session_logs", "UPDATE campaigns")
	other := req
	other.ActionID = uuid.New()
	results, errs := f.race(req, other)
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatal(errs)
	}
	n := 0
	if errs[1] == nil {
		n = 1
		req = other
	}
	r := receiptAs[srd521.BackpackReceipt](t, results[n])
	if r.Count != 2 {
		t.Fatal(r)
	}
	committed := f.snapshot()
	f.confirm(req)
	if f.snapshot() != committed {
		t.Fatal("replay wrote")
	}
	packed := get(state())
	if packed.Weight != "30 lb." || packed.Volume != 1000 || len(packed.Contents) != 2 {
		t.Fatal(packed)
	}
	measure(f.router, a, 26, 409)
	unavailable(backpackQuery(otherBag, a), "is in another container")
	unavailable(backpackQuery(otherBag, bag), "Empty the Backpack before you pack it")
	unavailable(backpackQuery(bag, a, b), "changes nothing")
	// The same exact bag becomes the owned animal's saddlebag. Actual cargo
	// weight is five pounds empty plus the thirty pounds of actual contents.
	mule := f.declare("animals", "Riding horse", "horse-riding", f.actor)
	unavailable(loadQuery(mule, a), "is packed")
	p = f.preview(loadQuery(mule, bag))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "35 lb.") {
		t.Fatal(p)
	}
	f.confirm(f.request(p, uuid.Nil))
	all, err := game.ReadTransports(f.ctx, testPool, f.campaign, false)
	f.must(err)
	load := game.TransportByID(all, mule)
	if load.State.Arrangement.Total != srd521.WholePounds(35) || len(load.State.Arrangement.Cargo) != 1 || len(load.State.Arrangement.Cargo[0].Contents) != 2 {
		t.Fatal(load)
	}
	sheet, err := game.ReadSheetTransports(f.ctx, testPool, f.campaign, f.actor)
	f.must(err)
	for _, item := range sheet.Gear {
		if item.ItemID == a.String() && item.LoadedOn != mule.String() {
			t.Fatal(item)
		}
	}
	unavailable(backpackQuery(bag, a), "Unload the Backpack")
	f.confirm(f.loadReady(loadQuery(mule)))
	f.confirm(f.request(f.preview(backpackQuery(bag)), uuid.Nil))
	packed = get(state())
	if packed.Weight != "0 lb." || packed.Volume != 0 || len(packed.Contents) != 0 {
		t.Fatal(packed)
	}
	f.confirm(f.loadReady(loadQuery(mule, bag)))
	all, err = game.ReadTransports(f.ctx, testPool, f.campaign, false)
	f.must(err)
	if game.TransportByID(all, mule).State.Arrangement.Total != srd521.WholePounds(5) {
		t.Fatal(all)
	}
	// The actual capacity isn't used as contents weight.
}
func TestIntegrationBackpackStaleVolume(t *testing.T) {
	f := newCoinFixture(t, fighterStats(t), `{"srd521_gold":20}`)
	bag := f.item("Backpack", "misc", bought(srd521.BackpackIdentity), false, 1)
	item := f.item("Torch", "misc", bought(itemVariant("torch", "standard")), false, 1)
	f.must(f.engine().DeclareBackpackVolume(f.ctx, f.campaign, testUserID, f.actor, item, 100))
	req := f.request(f.preview(backpackQuery(bag, item)), uuid.Nil)
	f.must(f.engine().DeclareBackpackVolume(f.ctx, f.campaign, testUserID, f.actor, item, 200))
	f.refused(req, engine.ErrActionRefresh)
}

func TestIntegrationMountedBackpackNutrition(t *testing.T) {
	table, ration, _ := nutritionFixture(t, "small")
	e := table.featureEngine()
	f := &coinFixture{ctx: t.Context(), t: t, actor: table.actor, campaign: table.campaign}
	f.bindCoinRoutes()
	scene := func() *game.RulingScene {
		s, err := e.RulingScene(f.ctx, f.campaign, testUserID, f.actor)
		f.must(err)
		if s.Nutrition == nil {
			t.Fatal("missing nutrition")
		}
		return s
	}
	s := scene()
	skin := s.Nutrition.Waterskins[0].ID
	bag := f.item("Backpack", "misc", bought(srd521.BackpackIdentity), false, 1)
	horse := f.declare("animals", "Riding horse", "horse-riding", f.actor)
	f.confirm(f.loadReady(loadQuery(horse, bag)))
	// The catalogue does not give unpacked supplies exact cargo weights.
	// Even a stale saved manifest must prevent using its nested supplies.
	ids, err := json.Marshal([]uuid.UUID{ration, skin})
	f.must(err)
	table.exec(`UPDATE srd521_transports SET state=jsonb_set(state,'{arrangement,cargo,0,contents}',$2::jsonb),revision=revision+1 WHERE id=$1`, horse, string(ids))
	s = scene()
	if len(s.Nutrition.Rations)+len(s.Nutrition.Waterskins) != 0 {
		t.Fatal("mounted supplies still offered")
	}
	yes, n := true, 4
	d := game.NutritionDeclaration{Actor: f.actor, Location: *s.Location, Revision: s.Nutrition.Revision, WholeDay: &yes, Quarters: &n, Item: &ration}
	before := campaignSnapshot(t, f.campaign)
	if _, err := e.DeclareNutritionDay(f.ctx, f.campaign, testUserID, d); err == nil {
		t.Fatal("ate mounted ration")
	}
	d.Item = nil
	d.Quarters = nil
	d.Water = &game.WaterDeclaration{Pints: &n, Source: "spring", Available: n, Waterskin: &skin, Empty: &yes, Fills: []int{4}}
	if _, err := e.DeclareNutritionDay(f.ctx, f.campaign, testUserID, d); err == nil {
		t.Fatal("drank from mounted skin")
	}
	if campaignSnapshot(t, f.campaign) != before {
		t.Fatal("refusal mutated campaign")
	}
	f.confirm(f.loadReady(loadQuery(horse)))
	s = scene()
	if len(s.Nutrition.Rations) != 1 || len(s.Nutrition.Waterskins) != 1 {
		t.Fatal("unloaded supplies unavailable")
	}
}
