//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// #2088: follow the actual private operands from one action to the next.
// Every preview comes from HTTP and the trusted TUI prepares the same action.
func TestIntegrationEconomyComposition(t *testing.T) {
	f := newCoinFixture(t, fighterStats(t), `{"srd521_pp":2,"srd521_gold":3,"srd521_ep":4,"srd521_sp":5,"srd521_cp":6}`)
	holding, _ := f.holding()
	start, err := holding.ValueCP()
	f.must(err)
	if start != 2556 {
		t.Fatal(start)
	}
	step := func(query string, price int64, writes ...string) {
		t.Helper()
		p := f.ready(query)
		tui, err := f.engine().PreviewCoinAction(engine.WithActor(f.ctx, f.actor), f.campaign, p.Intent)
		f.must(err)
		if !tui.Available || tui.ExpectedRevision != p.ExpectedRevision {
			t.Fatal("coin preview mismatch")
		}
		a := f.request(p, uuid.Nil)
		f.rollsBack(a, append(writes, "INSERT srd521_coin_receipts", "INSERT turn_attempts", "INSERT session_logs", "UPDATE campaigns")...)
		b := a
		b.ActionID = uuid.New()
		_, errs := f.race(a, b)
		if (errs[0] == nil) == (errs[1] == nil) {
			t.Fatal(errs)
		}
		loser := errs[1]
		if errs[0] != nil {
			a = b
			loser = errs[0]
		}
		if !errors.Is(loser, engine.ErrActionRefresh) && !errors.Is(loser, engine.ErrTurnInProgress) {
			t.Fatal(errs)
		}
		saved := f.snapshot()
		f.confirm(a)
		if saved != f.snapshot() {
			t.Fatal("replay changed state")
		}
		bad := a
		bad.Intent.Coins = nil
		f.refused(bad, engine.ErrActionIDConflict)
		var raw []byte
		f.must(testPool.QueryRow(f.ctx, `SELECT operands FROM srd521_coin_receipts WHERE action_id=$1`, a.ActionID).Scan(&raw))
		var r struct {
			Before srd521.Coins      `json:"holding_before"`
			After  srd521.Coins      `json:"holding_after"`
			Tender srd521.CoinTender `json:"tender"`
			Pouch  uuid.UUID         `json:"coin_record_item_id"`
			Price  int64             `json:"price_cp"`
		}
		f.must(json.Unmarshal(raw, &r))
		next, err := holding.Pay(price, r.Tender.Paid, r.Tender.Change)
		f.must(err)
		if r.Before != holding || r.After != next || r.Price != price || r.Pouch != f.pouch {
			t.Fatal("receipt mismatch", r)
		}
		holding = next
		f.wantHolding(next)
	}
	sword := f.rule("offers", `{"location_id":%q,"direction":"sells","identity":"srd-5.2.1:content/items/longsword/variant/standard"}`, f.market)
	step(coinQuery(srd521.TradeBuy, sword.String(), "paid", "2pp", "change", "5gp"), 1500, "UPDATE items", "UPDATE srd521_economy_records", "INSERT items")
	f.rule("lifestyle-periods", `{"unit":"week","days":7}`)
	step(coinQuery(srd521.LifestyleChoose, "modest", "paid", "7gp"), 700, "UPDATE items", "INSERT srd521_economy_records")
	step(coinQuery(srd521.ProvisionBuy, "ale", "quantity", "1", "paid", "4cp"), 4, "UPDATE items")
	job := f.rule("charges", `{"actor_id":%q,"service":{"location_id":%q,"kind":"skilled","proficient":true,"units":1,"rate_cp":200}}`, f.actor, f.market)
	step(coinQuery(srd521.CoinPayment, job.String(), "paid", "4ep"), 200, "UPDATE items", "UPDATE srd521_economy_records")
	left, err := holding.ValueCP()
	f.must(err)
	if left != 152 || start-left != 2404 || f.count(`SELECT count(*) FROM srd521_coin_receipts WHERE campaign_id=$1`, f.campaign) != 4 {
		t.Fatal(left)
	}
	f.omits(f.history(), job.String(), sword.String(), f.pouch.String(), "holding_after", "rate_cp")
}

func TestIntegrationEconomyCompositionCreation(t *testing.T) {
	c := newChoiceTable(t, "barbarian", 1, 14, 0)
	receipt := confirmChoiceOnce(t, c, game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "b"}, [2]string{"items", "INSERT"})
	if receipt.GoldPieces != 75 {
		t.Fatal(receipt)
	}
	// Use the ordinary HTTP test router against the creation campaign.
	f := &coinFixture{t: t, ctx: context.Background(), actor: c.actor, campaign: c.campaign}
	f.bindCoinRoutes()
	f.must(testPool.QueryRow(f.ctx, `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties?'srd521_gold'`, c.campaign, c.actor).Scan(&f.pouch))
	f.wantHolding(srd521.Coins{GP: 75})
	id := f.rule("charges", `{"actor_id":%q,"label":"Toll","price_cp":1500}`, c.actor)
	f.confirm(f.request(f.ready(coinQuery(srd521.CoinPayment, id.String(), "paid", "15gp")), uuid.Nil))
	f.wantHolding(srd521.Coins{GP: 60})
	if f.count(`SELECT count(*) FROM items WHERE campaign_id=$1 AND id=$2 AND properties->>'srd521_gold'='60'`, f.campaign, f.pouch) != 1 {
		t.Fatal("different holding")
	}
}
