//go:build integration

package handlers_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationI03MeasuredAmmunitionPouch(t *testing.T) {
	table := newResourceTable(t, "fighter", 5, 10)
	f := &coinFixture{t: t, ctx: context.Background(), campaign: table.campaign, actor: table.actor}
	f.must(testPool.QueryRow(t.Context(), `SELECT current_location_id FROM player_characters WHERE id=$1`, f.actor).Scan(&f.market))
	f.pouch = f.item("Coin pouch", "misc", `{"srd521_gold":40,"srd521_sp":10,"srd521_cp":40}`, false, 1)
	f.bindCoinRoutes()
	buy := func(identity, paid string) uuid.UUID {
		t.Helper()
		offer := f.rule("offers", `{"location_id":%q,"direction":"sells","identity":%q}`, f.market, identity)
		req := f.request(f.ready(coinQuery(srd521.TradeBuy, offer.String(), "paid", paid)), uuid.Nil)
		f.confirm(req)
		var id uuid.UUID
		f.must(testPool.QueryRow(t.Context(), `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties->>'srd521_item'=$3 AND properties#>>'{srd521_acquisition,receipt}'=$4`, f.campaign, f.actor, identity, req.ActionID.String()).Scan(&id))
		return id
	}
	pouch := buy(srd521.PouchIdentity, "5sp")
	firearm := buy(srd521.AmmunitionVariantPrefix+"bullets-firearm", "3gp")
	sling := buy(srd521.AmmunitionVariantPrefix+"bullets-sling", "4cp")
	sling2 := buy(srd521.AmmunitionVariantPrefix+"bullets-sling", "4cp")
	needles := buy(srd521.AmmunitionVariantPrefix+"needles", "1gp")
	extra := buy(srd521.AmmunitionVariantPrefix+"bullets-firearm", "3gp")
	legacy := table.ammunition("bullets-firearm", "Unqualified old stack", 10)
	measure := func(router http.Handler, item uuid.UUID, volume, want int) {
		t.Helper()
		res := f.call(router, http.MethodPost, "/rulings/backpack-volume", fmt.Sprintf(`{"actor_id":%q,"item_id":%q,"unit_volume_milli_cuft":%d}`, f.actor, item, volume))
		if res.Code != want {
			t.Fatalf("per-piece measure wanted %d got %d (%s)", want, res.Code, res.Body)
		}
	}
	intent := func(item, store uuid.UUID) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.AmmoStoreAction, EntryID: item.String() + ":" + store.String()}
	}

	table.refused(intent(firearm, pouch), "measured volume")
	table.refused(intent(legacy, pouch), "measured volume")
	table.refused(intent(firearm, uuid.New()), "owned Pouch")
	measure(f.stranger, firearm, 3, 404)
	measure(f.router, firearm, 3, 204)
	bag := f.item("Backpack", "misc", bought(srd521.BackpackIdentity), false, 1)
	measure(f.router, pouch, 200, 409) // A container is as large as what it holds.
	pack := func(ids ...uuid.UUID) {
		p := f.ready(backpackQuery(bag, ids...))
		f.confirm(f.request(p, uuid.Nil))
	}
	pack(pouch)
	table.refused(intent(firearm, pouch), "owned Pouch")
	pack()
	measure(f.router, sling, 3, 204)
	measure(f.router, sling2, 3, 204)
	measure(f.router, needles, 2, 204)
	measure(f.router, extra, 1, 204)
	put := func(item uuid.UUID) {
		t.Helper()
		table.act(srd521.AmmoStoreAction, intent(item, pouch).EntryID, uuid.Nil)
	}
	put(firearm)
	measure(f.router, firearm, 1, 409)
	if p := f.preview(backpackQuery(bag, pouch)); p.Available || p.Reason != "Empty this ammunition store first." {
		t.Fatal(p)
	}
	if p := f.preview(backpackQuery(bag, firearm)); p.Available || p.Reason != "Remove this ammunition from its store first." {
		t.Fatal(p)
	}
	put(sling)
	put(sling2)
	// The other rows use 5 lb. and .15 cubic feet. Fifty needles at
	// .002 cubic feet exceed volume despite hitting exactly 6 lb.
	table.refused(intent(needles, pouch), "one fifth cubic foot")
	measure(f.router, needles, 1, 204)
	stale := table.request(table.previewIntent(intent(needles, pouch)), uuid.Nil)
	// Extra firearm is only .01 cubic feet, but crosses 6 lb. at the
	// same blocker while the needles aren't placed yet.
	table.refused(intent(extra, pouch), "6 lb.")
	measure(f.router, needles, 2, 204)
	if _, err := table.featureEngine().ConfirmAction(t.Context(), table.campaign, stale); err == nil {
		t.Fatal("stale measured volume accepted")
	}
	measure(f.router, needles, 1, 204)
	req := table.request(table.previewIntent(intent(needles, pouch)), uuid.Nil)
	table.rollsBack(req, nil, [2]string{"items", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	req, turn := table.races(req)
	table.replays(req, turn)
	receipt := receiptAs[srd521.AmmoStoreReceipt](t, turn)
	if !receipt.Stored || receipt.StoreID != pouch.String() || receipt.Quantity != 50 {
		t.Fatal(receipt)
	}
	// Exact mixed boundary: 6 lb., .20 cubic feet. Extra ammo is refused.
	table.refused(intent(extra, pouch), "6 lb.")
	table.monkWolfFoe(30)
	table.exec(`UPDATE npcs SET hp=9 WHERE id=$1`, table.target)
	weapon := table.equip("sling", "Sling")
	table.act(combat.EncounterStart, "", table.target, 18, 1)
	table.act(srd521.MartialAttack, weapon.String(), table.target, 15, 4)
	table.act(srd521.MartialAttack, weapon.String(), table.target, 15, 4)
	if table.encounter().Status == "active" {
		t.Fatal("fight did not end")
	}
	q1, _, sp1 := table.itemState(sling)
	q2, _, sp2 := table.itemState(sling2)
	if q1+q2 != 38 || sp1+sp2 != 2 {
		t.Fatal(q1, q2, sp1, sp2)
	}
	recover := game.ActionIntent{Kind: srd521.AmmoRecoverAction}
	req = table.request(table.previewIntent(recover), uuid.Nil)
	table.rollsBack(req, nil, [2]string{"items", "UPDATE"}, [2]string{"campaign_time", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	req, turn = table.races(req)
	table.replays(req, turn)
	recovery := receiptAs[srd521.AmmoRecoveryReceipt](t, turn)
	if len(recovery.Lines) != 1 || recovery.Lines[0].Slug != "bullets-sling" || recovery.Lines[0].Spent != 2 || recovery.Lines[0].Recovered != 1 || recovery.TimeAfter-recovery.TimeBefore != 60 {
		t.Fatal(recovery)
	}
	table.refused(recover, "No spent ammunition")
	q1, _, sp1 = table.itemState(sling)
	q2, _, sp2 = table.itemState(sling2)
	if q1+q2 != 39 || sp1+sp2 != 0 {
		t.Fatal(q1, q2, sp1, sp2)
	}
}
