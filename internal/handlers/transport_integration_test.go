//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func itemVariant(slug, variant string) string {
	return "srd-5.2.1:content/items/" + slug + "/variant/" + variant
}

// bought is the properties of a record that is one listed row per unit.
func bought(identity string) string { return `{"srd521_item":"` + identity + `"}` }

// declare records one GM-declared animal or vehicle and returns its ID.
func (f *coinFixture) declare(collection, name, row string, actor uuid.UUID) uuid.UUID {
	f.t.Helper()
	body := fmt.Sprintf(`{"name":%q,"row":%q}`, name, row)
	if actor != uuid.Nil {
		body = fmt.Sprintf(`{"actor_id":%q,"name":%q,"row":%q}`, actor, name, row)
	}
	recorder := f.call(f.router, http.MethodPost, "/transport/"+collection, body)
	if recorder.Code != http.StatusOK {
		f.t.Fatalf("declare %s %s: %d %s", collection, name, recorder.Code, recorder.Body)
	}
	var transport game.Transport
	f.must(json.Unmarshal(recorder.Body.Bytes(), &transport))
	return transport.ID
}

// refuseTransport requires a refused transport ruling that writes nothing.
func (f *coinFixture) refuseTransport(router http.Handler, method, path, body string, code int, reason string) {
	f.t.Helper()
	before := f.snapshot()
	recorder := f.call(router, method, "/transport/"+path, body)
	if recorder.Code != code || !strings.Contains(recorder.Body.String(), reason) {
		f.t.Fatalf("%s %s %s: want %d %q, got %d %s", method, path, body, code, reason, recorder.Code, recorder.Body)
	}
	if after := f.snapshot(); after != before {
		f.t.Fatalf("refused ruling wrote:\n%s\n%s", before, after)
	}
}

func joinIDs(ids []uuid.UUID) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = id.String()
	}
	return strings.Join(parts, ",")
}

func loadQuery(animal uuid.UUID, items ...uuid.UUID) string {
	return coinQuery(srd521.AnimalLoad, animal.String(), "items", joinIDs(items))
}

func hitchQuery(vehicle uuid.UUID, team []uuid.UUID, items ...uuid.UUID) string {
	return coinQuery(srd521.VehicleHitch, vehicle.String(), "animals", joinIDs(team), "items", joinIDs(items))
}

// loadReady requires an inert, available load preview with no cost.
func (f *coinFixture) loadReady(query string) engine.PreparedAction {
	f.t.Helper()
	p := f.ready(query)
	if p.CostStatus != srd521.LoadCostStatus {
		f.t.Fatalf("load cost status: %+v", p)
	}
	return f.request(p, uuid.Nil)
}

func (f *coinFixture) setQuantity(item uuid.UUID, quantity int) {
	f.t.Helper()
	_, err := testPool.Exec(f.ctx, `UPDATE items SET quantity=$2 WHERE id=$1`, item, quantity)
	f.must(err)
}

var loadStages = []string{"UPDATE srd521_transports", "INSERT turn_attempts", "INSERT session_logs", "UPDATE campaigns"}

// TestIntegrationPackLoadsAndHitches covers #2075.
func TestIntegrationPackLoadsAndHitches(t *testing.T) {
	f := newCoinFixture(t, fighterStats(t), `{"srd521_gold":29}`)
	other := f.character(f.campaign, "Bren", fighterStats(t))

	// Only a GM declaration of a table row brings an animal or vehicle in.
	mule := f.declare("animals", "Brownie", "mule", f.actor)
	draft := f.declare("animals", "Duke", "horse-draft", f.actor)
	draft2 := f.declare("animals", "Earl", itemVariant("horse-draft", "standard"), f.actor)
	pony := f.declare("animals", "Pip", "pony", f.actor)
	warhorse := f.declare("animals", "Valor", "warhorse", f.actor)
	foreign := f.declare("animals", "Bren's mule", "mule", other)
	wagon := f.declare("drawn-vehicles", "Big wagon", "wagon", f.actor)
	cart := f.declare("drawn-vehicles", "Small cart", "cart", f.actor)
	rowboat := f.declare("vessels", "Dinghy", "rowboat", f.actor)
	body := `{"actor_id":"` + f.actor.String() + `","name":%q,"row":%q}`
	f.refuseTransport(f.router, http.MethodPost, "animals", fmt.Sprintf(body, "Bess", "ox"), http.StatusUnprocessableEntity, "eight Mounts")
	f.refuseTransport(f.router, http.MethodPost, "animals", fmt.Sprintf(body, "Bess", "wagon"), http.StatusUnprocessableEntity, "eight Mounts")
	f.refuseTransport(f.router, http.MethodPost, "drawn-vehicles", fmt.Sprintf(body, "Boat", "rowboat"), http.StatusUnprocessableEntity, "carriage")
	f.refuseTransport(f.router, http.MethodPost, "drawn-vehicles", fmt.Sprintf(body, "Feed", "feed-per-day"), http.StatusUnprocessableEntity, "carriage")
	f.refuseTransport(f.router, http.MethodPost, "animals", fmt.Sprintf(body, "bROWNIE", "mule"), http.StatusConflict, "already declared")
	f.refuseTransport(f.router, http.MethodPost, "animals", `{"name":"Stray","row":"mule"}`, http.StatusUnprocessableEntity, "actor_id")
	f.refuseTransport(f.router, http.MethodPost, "animals", `{"actor_id":"`+uuid.NewString()+`","name":"Ghost","row":"mule"}`, http.StatusNotFound, "not found")
	f.refuseTransport(f.stranger, http.MethodPost, "animals", fmt.Sprintf(body, "Theft", "mule"), http.StatusNotFound, "campaign not found")
	// None of them can be bought.
	f.rule("magic-item-policy", `{}`)
	for _, identity := range []string{itemVariant("mule", "standard"), itemVariant("wagon", "standard"), itemVariant("sailing-ship", "standard")} {
		f.refuseRule(f.router, "offers", `{"location_id":"`+f.market.String()+`","direction":"sells","identity":"`+identity+`"}`, http.StatusUnprocessableEntity, "can be bought or sold")
	}

	pouches := f.item("Pouches", "misc", bought(itemVariant("pouch", "standard")), false, 420)
	extra := f.item("Spare pouch", "misc", bought(itemVariant("pouch", "standard")), false, 1)
	rock := f.item("Secret idol", "misc", `{"note":"weighs 1 lb."}`, false, 1)
	sling := f.item("Sling", "weapon", `{"srd521_id":"sling"}`, false, 1)
	waterskin := f.item("Waterskin", "misc", bought(itemVariant("waterskin", "standard")), false, 1)
	worn := f.item("Worn mail", "armor", `{"srd521_id":"chain-mail"}`, true, 1)

	// The Mule's 420 lb. is used as written.
	f.unavailable(coinQuery(srd521.AnimalLoad, mule.String()), "Choose the whole load")
	f.unavailable(loadQuery(mule), "changes nothing")
	f.unavailable(loadQuery(mule, pouches, extra), "421 lb. exceeds the Mule carrying capacity of 420 lb.")
	for _, unknown := range []uuid.UUID{rock, sling, waterskin} {
		f.unavailable(loadQuery(mule, unknown), "weight is unknown")
	}
	f.unavailable(loadQuery(mule, worn), "Unequip it")
	f.unavailable(loadQuery(mule, f.pouch), "coin record cannot be loaded")
	f.unavailable(loadQuery(mule, uuid.New()), "Only items you own")
	f.unavailable(loadQuery(mule, extra, extra), "once")
	f.unavailable(loadQuery(foreign, extra), "your own animals")
	f.unavailable(loadQuery(wagon, extra), "your own animals")
	f.unavailable(coinQuery(srd521.AnimalLoad, mule.String(), "items", extra.String(), "animals", pony.String()), "items only")
	f.unavailable(loadQuery(mule, extra)+"&quantity=2", "supported load")
	f.unavailable(loadQuery(mule, extra)+"&paid=1gp", "supported load")
	for _, bad := range []string{"items=nope", "items=" + uuid.Nil.String(), "weight=1", "items=a&items=b"} {
		recorder := f.call(f.router, http.MethodGet, "/character/action-preview?actor_id="+f.actor.String()+"&kind=animal-load&entry_id="+mule.String()+"&"+bad, "")
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", bad, recorder.Code, recorder.Body)
		}
	}

	request := f.loadReady(loadQuery(mule, pouches))
	forged := request
	forged.TargetID = pouches
	f.refused(forged, engine.ErrActionRefresh)
	f.rollsBack(request, loadStages...)
	response := f.confirm(request)
	if response.Narrative != "Mira loaded a Mule." || len(response.ResolutionEvents) != 1 || response.ResolutionEvents[0].Type != "srd_transport" {
		t.Fatalf("load response: %+v", response)
	}
	f.omits(f.history(), "Pouches", pouches.String(), mule.String(), "Brownie", "420 lb.")
	saved := f.snapshot()
	if replay := f.confirm(request); replay.Narrative != response.Narrative || f.snapshot() != saved {
		t.Fatalf("replay loaded again: %+v", replay)
	}
	conflicting := request
	conflicting.Intent.Load = &game.LoadSelection{Items: []uuid.UUID{extra}, Animals: []uuid.UUID{}}
	f.refused(conflicting, engine.ErrActionIDConflict)
	// The saved load survives a reload.
	read := func() *srd521.SheetTransports {
		t.Helper()
		state, err := game.ReadSheetTransports(f.ctx, testPool, f.campaign, f.actor)
		f.must(err)
		return state
	}
	// The owner's sheet carries it; Bren's, the newest character, shows only
	// Bren's mule.
	if theirs := f.sheet().Transports; theirs == nil || len(theirs.Animals) != 1 || theirs.Animals[0].ID != foreign.String() || len(theirs.Vehicles)+len(theirs.Vessels) != 0 {
		t.Fatalf("another owner's sheet: %+v", theirs)
	}
	sheet := read()
	if sheet == nil || len(sheet.Animals) != 5 || len(sheet.Vehicles) != 2 || len(sheet.Vessels) != 1 {
		t.Fatalf("sheet transports: %+v", sheet)
	}
	find := func(list []srd521.SheetCarrier, id uuid.UUID) srd521.SheetCarrier {
		for _, c := range list {
			if c.ID == id.String() {
				return c
			}
		}
		t.Fatalf("no carrier %s", id)
		return srd521.SheetCarrier{}
	}
	if got := find(sheet.Animals, mule); got.Total != "420 lb." || got.Limit != "420 lb." || len(got.Cargo) != 1 || got.OutOfDate != "" {
		t.Fatalf("mule: %+v", got)
	}
	// A loaded record is on one carrier only, and cannot be sold from under it.
	f.unavailable(loadQuery(pony, pouches), "already loaded on Brownie (Mule)")
	offer := f.rule("offers", `{"location_id":%q,"direction":"buys","identity":%q}`, f.market, itemVariant("pouch", "standard"))
	sale := f.preview(coinQuery(srd521.TradeSell, offer.String(), "received", "2sp,5cp"))
	for _, target := range sale.Targets {
		if target.ID == pouches && !strings.Contains(target.UnavailableReason, "Unload it from Brownie") {
			t.Fatalf("loaded item sale: %+v", target)
		}
	}
	f.refuseTransport(f.router, http.MethodDelete, "records/"+mule.String(), "", http.StatusConflict, "unload and unhitch")
	// A record that changed makes the saved load out of date.
	f.setQuantity(pouches, 419)
	if got := find(read().Animals, mule); !strings.Contains(got.OutOfDate, "changed after it was loaded") {
		t.Fatalf("stale load not reported: %+v", got)
	}
	f.setQuantity(pouches, 420)

	// A stale load revision is refused, and racing confirmations commit once.
	unload := f.loadReady(loadQuery(mule))
	stale := f.loadReady(loadQuery(mule, extra))
	second := unload
	second.ActionID = uuid.New()
	_, errs := f.race(unload, second)
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("racing unloads: %v / %v", errs[0], errs[1])
	}
	for _, err := range errs {
		if err != nil && !errors.Is(err, engine.ErrActionRefresh) && !errors.Is(err, engine.ErrTurnInProgress) {
			t.Fatalf("race error: %v", err)
		}
	}
	f.refused(stale, engine.ErrActionRefresh)

	// One Draft Horse and a Wagon: 2,700 lb. including the wagon.
	f.setQuantity(pouches, 2300)
	f.unavailable(hitchQuery(wagon, []uuid.UUID{draft}, pouches, extra), "2701 lb. with the Wagon's own weight exceeds the pull limit of 2700 lb.")
	f.confirm(f.loadReady(hitchQuery(wagon, []uuid.UUID{draft}, pouches)))
	if got := find(read().Vehicles, wagon); got.Total != "2700 lb." || got.Limit != "2700 lb." {
		t.Fatalf("wagon: %+v", got)
	}
	// Two Draft Horses: capacities add before the multiplication.
	f.confirm(f.loadReady(hitchQuery(wagon, nil)))
	f.setQuantity(pouches, 5000)
	f.unavailable(hitchQuery(wagon, []uuid.UUID{draft, draft2}, pouches, extra), "exceeds the pull limit of 5400 lb.")
	f.confirm(f.loadReady(hitchQuery(wagon, []uuid.UUID{draft, draft2}, pouches)))
	if got := find(read().Animals, draft); got.HitchedTo != wagon.String() {
		t.Fatalf("hitched horse: %+v", got)
	}
	// One animal, one arrangement.
	f.unavailable(hitchQuery(cart, []uuid.UUID{draft}), "already hitched to Big wagon")
	f.unavailable(loadQuery(draft, extra), "either carries or pulls")
	f.confirm(f.loadReady(loadQuery(warhorse, extra)))
	f.unavailable(hitchQuery(cart, []uuid.UUID{warhorse}), "carries a pack load")
	f.refuseTransport(f.router, http.MethodDelete, "records/"+draft.String(), "", http.StatusConflict, "unhitch it first")
	// The pull limit belongs to drawn vehicles, and teams to owned table animals.
	f.unavailable(hitchQuery(rowboat, []uuid.UUID{pony}), "carriage, cart, chariot, sled or wagon")
	f.unavailable(hitchQuery(mule, []uuid.UUID{pony}), "carriage, cart, chariot, sled or wagon")
	f.unavailable(hitchQuery(cart, []uuid.UUID{foreign}), "your own animals")
	f.unavailable(hitchQuery(cart, []uuid.UUID{wagon}), "your own animals")
	f.unavailable(hitchQuery(cart, []uuid.UUID{uuid.New()}), "your own animals")
	f.unavailable(hitchQuery(cart, nil, rock), "needs at least one hitched animal")
	// A Mule and a Pony on a Cart: 3,225 lb. including the cart.
	f.confirm(f.loadReady(hitchQuery(wagon, nil)))
	f.setQuantity(pouches, 3025)
	f.confirm(f.loadReady(loadQuery(warhorse)))
	f.unavailable(hitchQuery(cart, []uuid.UUID{mule, pony}, pouches, extra), "exceeds the pull limit of 3225 lb.")
	f.confirm(f.loadReady(hitchQuery(cart, []uuid.UUID{mule, pony}, pouches)))
	f.confirm(f.loadReady(hitchQuery(cart, nil)))

	// An owned animal is no encounter participant.
	if p := f.preview(coinQuery(srd521.MartialAttack, worn.String())); p.Available {
		t.Fatalf("owned animal became a target: %+v", p)
	}
	for _, target := range f.preview(coinQuery("combat-start", worn.String())).Targets {
		if target.ID == warhorse {
			t.Fatalf("owned animal offered as a foe or mount: %+v", target)
		}
	}

	// Chain Mail barding weighs 110 lb. and leaves a Warhorse 430 lb.
	declare := func(armor string) string { return `{"actor_id":"` + f.actor.String() + `","armor":"` + armor + `"}` }
	for _, armor := range []string{itemVariant("shield", "standard"), itemVariant("longsword", "standard"), itemVariant("armor-1-2-or-3", "plus-1"), "chain-mail", ""} {
		f.refuseTransport(f.router, http.MethodPost, "barding", declare(armor), http.StatusUnprocessableEntity, "barding")
	}
	recorder := f.call(f.router, http.MethodPost, "/transport/barding", declare(itemVariant("chain-mail", "standard")))
	var barding engine.DeclaredBarding
	f.must(json.Unmarshal(recorder.Body.Bytes(), &barding))
	if recorder.Code != http.StatusOK || barding.PriceCP != 30000 || barding.Weight != srd521.WholePounds(110) || barding.Name != "Chain Mail barding" {
		t.Fatalf("barding: %d %s", recorder.Code, recorder.Body)
	}
	f.setQuantity(pouches, 430)
	f.unavailable(loadQuery(warhorse, barding.ItemID, pouches, extra), "541 lb. exceeds the Warhorse carrying capacity of 540 lb.")
	f.confirm(f.loadReady(loadQuery(warhorse, barding.ItemID, pouches)))
	// Barding is never worn, and no price record makes it a valuable.
	if p := f.preview(coinQuery("equipment-equip", barding.ItemID.String())); p.Available {
		t.Fatalf("barding was wearable: %+v", p)
	}
	f.refuseRule(f.router, "valuables", fmt.Sprintf(`{"actor_id":%q,"item_id":%q,"class":"gem","value_cp":1}`, f.actor, barding.ItemID), http.StatusConflict, "not SRD Equipment")
	// A carried Rowboat weighs 100 lb.
	boat := f.item("Rowboat", "misc", bought(itemVariant("rowboat", "standard")), false, 1)
	if p := f.ready(loadQuery(pony, boat)); !strings.Contains(strings.Join(p.Options, " "), "would carry 100 lb. of its 225 lb. capacity") {
		t.Fatalf("rowboat load: %v", p.Options)
	}
	f.omits(f.history(), "Secret idol", barding.ItemID.String(), "Valor", "540 lb.")
}

func (f *coinFixture) damage(vessel, event uuid.UUID, amount int, kind, ruling string) (int, engine.VesselDamageReceipt, string) {
	f.t.Helper()
	body, err := json.Marshal(engine.VesselDamageDeclaration{EventID: event, VesselDamage: srd521.VesselDamage{Amount: amount, Type: kind, Ruling: ruling}})
	f.must(err)
	recorder := f.call(f.router, http.MethodPost, "/transport/vessels/"+vessel.String()+"/damage", string(body))
	var receipt engine.VesselDamageReceipt
	if recorder.Code == http.StatusOK {
		f.must(json.Unmarshal(recorder.Body.Bytes(), &receipt))
	}
	return recorder.Code, receipt, recorder.Body.String()
}

func (f *coinFixture) berth(vessel uuid.UUID, body string) {
	f.t.Helper()
	if recorder := f.call(f.router, http.MethodPost, "/transport/vessels/"+vessel.String()+"/berth", body); recorder.Code != http.StatusOK {
		f.t.Fatalf("berth %s: %d %s", body, recorder.Code, recorder.Body)
	}
}

func (f *coinFixture) hitPoints(vessel uuid.UUID) int {
	f.t.Helper()
	return f.count(`SELECT (state->>'hit_points')::int FROM srd521_transports WHERE id=$1`, vessel)
}

func (f *coinFixture) clock() int {
	f.t.Helper()
	now, err := game.ReadSpellClock(f.ctx, testPool, f.campaign)
	f.must(err)
	return now
}

func repairQuery(vessel uuid.UUID, hp int, coins ...string) string {
	return coinQuery(srd521.ShipRepair, vessel.String(), append([]string{"quantity", fmt.Sprint(hp)}, coins...)...)
}

// TestIntegrationVesselDamageAndRepair covers #2078.
func TestIntegrationVesselDamageAndRepair(t *testing.T) {
	f := newCoinFixture(t, fighterStats(t), `{"srd521_gold":299}`)
	other := f.character(f.campaign, "Bren", fighterStats(t))
	ship := f.declare("vessels", "Sea Wife", "sailing-ship", f.actor)
	keelboat := f.declare("vessels", "Eel", "keelboat", uuid.Nil)
	rowboat := f.declare("vessels", "Pea", "rowboat", f.actor)
	airship := f.declare("vessels", "Gull", "airship", f.actor)
	theirs := f.declare("vessels", "Bren's galley", "galley", other)
	if f.hitPoints(ship) != 300 {
		t.Fatalf("new ship HP %d", f.hitPoints(ship))
	}
	body := `{"actor_id":"` + f.actor.String() + `","name":%q,"row":%q}`
	f.refuseTransport(f.router, http.MethodPost, "vessels", fmt.Sprintf(body, "Sea Wife", "sailing-ship"), http.StatusConflict, "already declared")
	f.refuseTransport(f.router, http.MethodPost, "vessels", fmt.Sprintf(body, "Raft", "wagon"), http.StatusUnprocessableEntity, "seven large vehicles")
	foreignFixture := newCoinFixture(t, fighterStats(t), "")
	foreignShip := foreignFixture.declare("vessels", "Elsewhere", "warship", uuid.Nil)
	event := fmt.Sprintf(`{"event_id":%q,"amount":20,"type":"slashing"}`, uuid.New())
	f.refuseTransport(f.router, http.MethodPost, "vessels/"+foreignShip.String()+"/damage", event, http.StatusNotFound, "vessel not found")
	f.refuseTransport(f.router, http.MethodPost, "vessels/"+foreignShip.String()+"/berth", `{"berthed":true}`, http.StatusNotFound, "vessel not found")
	f.refuseTransport(f.stranger, http.MethodPost, "vessels/"+ship.String()+"/damage", event, http.StatusNotFound, "campaign not found")

	// Each instance is compared with the threshold on its own.
	apply := func(vessel uuid.UUID, amount int, kind, ruling string, want int) engine.VesselDamageReceipt {
		t.Helper()
		code, receipt, text := f.damage(vessel, uuid.New(), amount, kind, ruling)
		if code != http.StatusOK || receipt.After != want || f.hitPoints(vessel) != want {
			t.Fatalf("%d %s: %d %s, HP %d want %d", amount, kind, code, text, f.hitPoints(vessel), want)
		}
		return receipt
	}
	apply(ship, 14, "slashing", "", 300)
	apply(ship, 10, "fire", "", 300)
	apply(ship, 10, "fire", "", 300)

	damageEvent := uuid.New()
	for _, stage := range []string{"UPDATE srd521_transports", "INSERT srd521_vessel_damage", "INSERT session_logs", "UPDATE campaigns"} {
		f.failStage(stage, func() {
			if code, _, text := f.damage(ship, damageEvent, 15, "bludgeoning", ""); code != http.StatusInternalServerError {
				t.Fatalf("%s: %d %s", stage, code, text)
			}
		})
	}
	code, first, text := f.damage(ship, damageEvent, 15, "bludgeoning", "")
	if code != http.StatusOK || first.Taken != 15 || first.After != 285 {
		t.Fatalf("threshold damage: %d %s", code, text)
	}
	saved := f.snapshot()
	code, replay, _ := f.damage(ship, damageEvent, 15, "bludgeoning", "")
	if code != http.StatusOK || replay.After != 285 || f.snapshot() != saved {
		t.Fatalf("replayed damage: %d %+v", code, replay)
	}
	if code, _, text := f.damage(ship, damageEvent, 16, "bludgeoning", ""); code != http.StatusConflict || f.snapshot() != saved {
		t.Fatalf("conflicting damage: %d %s", code, text)
	}
	apply(keelboat, 9, "piercing", "", 100)
	apply(keelboat, 11, "piercing", "", 89)
	apply(rowboat, 1, "cold", "", 49)
	apply(airship, 1, "force", "", 299)
	// Poison and Psychic damage need the GM's ruling; nothing is assumed.
	for _, bad := range []struct {
		amount       int
		kind, ruling string
	}{{20, "poison", ""}, {20, "psychic", ""}, {20, "slashing", "no-effect"}, {0, "fire", ""}, {-3, "fire", ""}, {5, "sonic", ""}, {20, "poison", "half"}} {
		before := f.snapshot()
		if code, _, text := f.damage(ship, uuid.New(), bad.amount, bad.kind, bad.ruling); code != http.StatusUnprocessableEntity || f.snapshot() != before {
			t.Fatalf("%+v: %d %s", bad, code, text)
		}
	}
	apply(rowboat, 5, "poison", srd521.VesselDamageNoEffect, 49)
	apply(rowboat, 5, "psychic", srd521.VesselDamageAffects, 44)
	// Hit Points stop at 0, and nothing sinks.
	apply(rowboat, 500, "thunder", "", 0)
	if f.count(`SELECT count(*) FROM srd521_transports WHERE id=$1 AND status='open'`, rowboat) != 1 {
		t.Fatal("a vessel at 0 Hit Points was removed")
	}

	// Repair needs a berth the GM declared.
	f.unavailable(repairQuery(ship, 15, "paid", "299gp"), "has not said where")
	f.berth(ship, `{"berthed":false}`)
	f.unavailable(repairQuery(ship, 15), "at sea")
	f.refuseTransport(f.router, http.MethodPost, "vessels/"+ship.String()+"/berth", `{"berthed":false,"abundant":true}`, http.StatusUnprocessableEntity, "Only a berthed vessel")
	f.refuseTransport(f.router, http.MethodPost, "vessels/"+ship.String()+"/berth", `{}`, http.StatusUnprocessableEntity, "berthed is required")
	f.berth(ship, `{"berthed":true}`)
	f.unavailable(repairQuery(ship, 16, "paid", "320gp"), "only 15 Hit Points are missing")
	f.unavailable(repairQuery(ship, 15, "paid", "299gp"), "must equal the price")
	f.unavailable(repairQuery(ship, 15, "paid", "300gp"), "the holding has 299 GP")
	f.unavailable(repairQuery(ship, 15, "paid", "150gp"), "must equal the price")
	f.unavailable(repairQuery(theirs, 1, "paid", "20gp"), "you or your party own")
	f.unavailable(coinQuery(srd521.ShipRepair, ship.String()), "whole number of Hit Points")
	for _, bad := range []string{"quantity=1.5", "quantity=0", "quantity=-1", "quantity=501"} {
		recorder := f.call(f.router, http.MethodGet, "/character/action-preview?actor_id="+f.actor.String()+"&kind=ship-repair&entry_id="+ship.String()+"&"+bad, "")
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", bad, recorder.Code, recorder.Body)
		}
	}
	fractional := fmt.Sprintf(`{"action_id":%q,"expected_revision":"r","intent":{"actor_id":%q,"kind":"ship-repair","entry_id":%q,"quantity":1.5}}`, uuid.New(), f.actor, ship)
	if recorder := f.call(f.router, http.MethodPost, "/action/confirm", fractional); recorder.Code != http.StatusBadRequest {
		t.Fatalf("fractional repair: %d %s", recorder.Code, recorder.Body)
	}

	f.setPouch(`{"srd521_gold":1000}`)
	before := f.clock()
	p := f.ready(repairQuery(ship, 15, "paid", "300gp"))
	if options := strings.Join(p.Options, " "); !strings.Contains(options, "takes 15 days and costs 300 GP") {
		t.Fatalf("repair options: %s", options)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, "UPDATE items", "UPDATE srd521_transports", "INSERT campaign_time", "INSERT srd521_coin_receipts", "INSERT turn_attempts", "INSERT session_logs", "UPDATE campaigns")
	second := request
	second.ActionID = uuid.New()
	results, errs := f.race(request, second)
	winner := 0
	if errs[0] != nil {
		winner = 1
		request = second
	}
	if (errs[0] == nil) == (errs[1] == nil) || results[winner] == nil {
		t.Fatalf("racing repairs: %v / %v", errs[0], errs[1])
	}
	f.wantHolding(srd521.Coins{GP: 700})
	if f.hitPoints(ship) != 300 || f.clock() != before+15*86400 {
		t.Fatalf("repair: HP %d, clock +%d", f.hitPoints(ship), f.clock()-before)
	}
	repaired := f.snapshot()
	if again := f.confirm(request); again.Narrative != results[winner].Narrative || f.snapshot() != repaired {
		t.Fatalf("replayed repair: %+v", again)
	}
	f.omits(f.history(), "Sea Wife", ship.String(), "holding", "700 GP", "attacker")
	f.unavailable(repairQuery(ship, 1, "paid", "20gp"), "no Hit Points are missing")

	// Abundant supplies halve both; the half day is kept exact.
	apply(ship, 15, "slashing", "", 285)
	f.berth(ship, `{"berthed":true,"abundant":true}`)
	f.unavailable(repairQuery(ship, 15, "paid", "300gp"), "must equal the price")
	before = f.clock()
	shipyard := f.confirm(f.request(f.ready(repairQuery(ship, 15, "paid", "150gp")), uuid.Nil))
	f.wantHolding(srd521.Coins{GP: 550})
	if f.clock() != before+15*43200 || !strings.Contains(shipyard.Narrative, "over 7 1/2 days") {
		t.Fatalf("shipyard repair: clock +%d, %s", f.clock()-before, shipyard.Narrative)
	}
	apply(ship, 15, "slashing", "", 285)
	before = f.clock()
	one := f.confirm(f.request(f.ready(repairQuery(ship, 1, "paid", "10gp")), uuid.Nil))
	if f.clock() != before+43200 || f.hitPoints(ship) != 286 || !strings.Contains(one.Narrative, "over half a day") {
		t.Fatalf("one point: clock +%d, %s", f.clock()-before, one.Narrative)
	}
	// Damage after a preview makes it stale.
	stale := f.request(f.ready(repairQuery(ship, 1, "paid", "10gp")), uuid.Nil)
	apply(ship, 20, "slashing", "", 266)
	f.refused(stale, engine.ErrActionRefresh)
	// Any character may pay to repair the party's vessel.
	f.berth(keelboat, `{"berthed":true}`)
	mine, pouch := f.actor, f.pouch
	f.actor = other
	f.pouch = f.item("Coin Pouch (29 GP)", "misc", `{"srd521_gold":29}`, false, 1)
	f.confirm(f.request(f.ready(repairQuery(keelboat, 1, "paid", "20gp")), uuid.Nil))
	f.wantHolding(srd521.Coins{GP: 9})
	f.actor, f.pouch = mine, pouch
	if f.hitPoints(keelboat) != 90 {
		t.Fatalf("party repair HP %d", f.hitPoints(keelboat))
	}
}

// TestIntegrationShipRepairEndsExpiredConcentration covers the clock side of a
// repair: concentration that ends during it is removed.
func TestIntegrationShipRepairEndsExpiredConcentration(t *testing.T) {
	build, err := srd521.SupportedBuildForConcept("Human Cleric", "Acolyte")
	if err != nil {
		t.Fatal(err)
	}
	stats, err := build.Stats()
	if err != nil {
		t.Fatal(err)
	}
	f := newCoinFixture(t, stats, `{"srd521_gold":100}`)
	cast, err := json.Marshal(srd521.Concentration{ID: uuid.NewString(), Spell: srd521.DetectMagicID, StartedAt: 28800, ExpiresAt: 29400})
	f.must(err)
	_, err = testPool.Exec(f.ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,concentration}',$2::jsonb) WHERE id=$1`, f.actor, cast)
	f.must(err)
	boat := f.declare("vessels", "Eel", "keelboat", f.actor)
	if code, _, text := f.damage(boat, uuid.New(), 10, "fire", ""); code != http.StatusOK {
		t.Fatal(text)
	}
	f.berth(boat, `{"berthed":true,"abundant":true}`)
	response := f.confirm(f.request(f.ready(repairQuery(boat, 1, "paid", "10gp")), uuid.Nil))
	if !strings.Contains(response.Narrative, "expired") || f.count(`SELECT count(*) FROM player_characters WHERE id=$1 AND stats#>>'{srd521,casting,concentration}' IS NOT NULL`, f.actor) != 0 {
		t.Fatalf("concentration survived the repair: %s", response.Narrative)
	}
}

// failStage runs attempt with one write failing and requires no trace of it.
func (f *coinFixture) failStage(stage string, attempt func()) {
	f.t.Helper()
	event, table, _ := strings.Cut(stage, " ")
	_, err := testPool.Exec(f.ctx, fmt.Sprintf(`CREATE FUNCTION fail_coin_stage() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected coin stage failure'; END $$; CREATE TRIGGER fail_coin_stage BEFORE %s ON %s FOR EACH ROW EXECUTE FUNCTION fail_coin_stage()`, event, table))
	f.must(err)
	before := f.snapshot()
	attempt()
	_, err = testPool.Exec(f.ctx, fmt.Sprintf(`DROP TRIGGER fail_coin_stage ON %s; DROP FUNCTION fail_coin_stage()`, table))
	f.must(err)
	if after := f.snapshot(); after != before {
		f.t.Fatalf("%s: partial commit:\n%s\n%s", stage, before, after)
	}
}
