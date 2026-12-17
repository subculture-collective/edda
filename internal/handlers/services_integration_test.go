//go:build integration

package handlers_test

import (
	"fmt"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationServiceAgreement(t *testing.T) {
	f := newCoinFixture(t, fighterStats(t), `{"srd521_gold":20}`)
	terms := func(row string) string {
		return fmt.Sprintf(`{"actor_id":%q,"service":{"location_id":%q,%s}}`, f.actor, f.market, row)
	}
	expert := terms(`"kind":"skilled","proficient":true,"units":3,"rate_cp":500`)
	f.refuseRule(f.stranger, "charges", expert, 404, "")
	for _, bad := range []string{
		`"kind":"skilled","proficient":true,"units":3,"rate_cp":100`,
		`"kind":"untrained","proficient":true,"units":5,"rate_cp":20`,
		`"kind":"messenger","units":1.25,"rate_cp":2`,
		`"kind":"messenger","units":0,"rate_cp":2`,
		`"kind":"messenger","units":-1,"rate_cp":2`,
		`"kind":"messenger","units":25,"rate_cp":2,"settlement":"city"`,
	} {
		f.refuseRule(f.router, "charges", terms(bad), 422, "")
	}
	open := func() uuid.UUID { return f.rule("charges", "%s", expert) }
	pay := func(id uuid.UUID) string { return coinQuery(srd521.CoinPayment, id.String(), "paid", "15gp") }
	id := open()
	p := f.ready(pay(id))
	ctx := engine.WithActor(f.ctx, f.actor)
	intent := p.Intent
	intent.EntryID = ""
	tui, err := f.engine().PreviewCoinAction(ctx, f.campaign, intent)
	f.must(err)
	if tui.ExpectedRevision != p.ExpectedRevision || !strings.Contains(strings.Join(tui.Options, " "), "skilled") || f.sheet().Economy.Charge.PriceCP != 1500 {
		t.Fatal("service preview")
	}
	req := f.request(p, uuid.Nil)
	move := func(loc uuid.UUID) {
		_, err := testPool.Exec(f.ctx, `UPDATE player_characters SET current_location_id=$1 WHERE id=$2`, loc, f.actor)
		f.must(err)
	}
	move(f.location("Away"))
	f.refused(req, engine.ErrActionRefresh)
	if f.sheet().Economy.Charge != nil {
		t.Fatal("foreign scene offer")
	}
	move(f.market)
	f.withdraw(id)
	f.refused(req, engine.ErrActionRefresh)
	id = open()
	req = f.request(f.ready(pay(id)), uuid.Nil)
	f.rollsBack(req, coinStages...)
	other := req
	other.ActionID = uuid.New()
	_, errs := f.race(req, other)
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatal(errs)
	}
	if errs[0] != nil {
		req = other
	}
	before := f.snapshot()
	if result := f.confirm(req); result.Narrative != "Mira paid for a hireling agreement." || before != f.snapshot() {
		t.Fatal("agreement replay")
	}
	req.Intent.EntryID = uuid.NewString()
	f.refused(req, engine.ErrActionIDConflict)
	f.wantHolding(srd521.Coins{GP: 5})
	if f.count(`SELECT count(*) FROM srd521_coin_receipts WHERE campaign_id=$1 AND operands->'records'->0->'facts'->'service'->>'kind'='skilled' AND operands->>'price_cp'='1500'`, f.campaign) != 1 {
		t.Fatal("missing private agreement")
	}
	f.omits(f.history(), "rate_cp", "1500", id.String(), "skilled", f.market.String(), "holding_before")
	id = open()
	f.unavailable(pay(id), "Cannot pay")
	f.wantHolding(srd521.Coins{GP: 5})
}

func TestIntegrationServiceCasterRefusal(t *testing.T) {
	f := newCoinFixture(t, fighterStats(t), `{"srd521_gold":900}`)
	var npc uuid.UUID
	f.must(testPool.QueryRow(f.ctx, `INSERT INTO npcs(campaign_id,name,location_id,hp,alive) VALUES($1,'Private cleric',$2,20,true) RETURNING id`, f.campaign, f.market).Scan(&npc))
	offer := func(cp int) string {
		return fmt.Sprintf(`{"actor_id":%q,"service":{"location_id":%q,"kind":"spellcasting","caster_id":%q,"spell":"revivify","component_cp":%d}}`, f.actor, f.market, npc, cp)
	}
	rule := func(place string) {
		r := f.call(f.router, "PUT", "/economy/settlement", fmt.Sprintf(`{"location_id":%q,"class":%q}`, f.market, place))
		if r.Code != 204 {
			t.Fatal(r.Code, r.Body.String())
		}
	}
	f.refuseRule(f.router, "charges", offer(30000), 422, "")
	if r := f.call(f.stranger, "PUT", "/economy/settlement", fmt.Sprintf(`{"location_id":%q,"class":"town"}`, f.market)); r.Code != 404 {
		t.Fatal("foreign settlement", r.Code)
	}
	if r := f.call(f.router, "PUT", "/economy/settlement", fmt.Sprintf(`{"location_id":%q,"class":"unknown"}`, f.market)); r.Code != 422 {
		t.Fatal("unknown settlement", r.Code)
	}
	rule("village")
	f.refuseRule(f.router, "charges", offer(30000), 422, "")
	rule("town")
	f.refuseRule(f.router, "charges", strings.Replace(offer(30000), npc.String(), uuid.NewString(), 1), 422, "")
	f.refuseRule(f.router, "charges", strings.Replace(offer(30000), `"component_cp"`, `"slot_level":4,"component_cp"`, 1), 422, "")
	f.refuseRule(f.router, "charges", offer(0), 422, "")
	f.refuseRule(f.router, "charges", strings.Replace(offer(30000), "revivify", "identify", 1), 422, "")
	for _, cp := range []int{30000, 50000} {
		id := f.rule("charges", "%s", offer(cp))
		q := coinQuery(srd521.CoinPayment, id.String(), "paid", fmt.Sprintf("%dgp", 300+cp/100))
		if f.sheet().Economy.Charge.PriceCP != 30000+int64(cp) {
			t.Fatal("diamond charge")
		}
		f.unavailable(q, "hired caster")
		p := f.preview(q)
		tui, err := f.engine().PreviewCoinAction(engine.WithActor(f.ctx, f.actor), f.campaign, p.Intent)
		f.must(err)
		if tui.Available || tui.Reason != p.Reason {
			t.Fatal("TUI mismatch")
		}
		req := f.request(p, uuid.Nil)
		req.ExpectedRevision = "forged"
		f.refused(req, engine.ErrActionRefresh)
		f.wantHolding(srd521.Coins{GP: 900})
		f.omits(f.history(), npc.String(), "Private cleric", "component_cp")
		rule("village")
		f.unavailable(q, "Service unavailable")
		f.withdraw(id)
		rule("town")
	}
}

func TestIntegrationServiceOtherRows(t *testing.T) {
	f := newCoinFixture(t, fighterStats(t), `{"srd521_gold":0,"srd521_sp":10,"srd521_cp":50}`)
	for _, x := range []struct {
		kind        string
		units, rate int
		coins       string
	}{{"untrained", 5, 20, "10sp"}, {"messenger", 25, 2, "50cp"}} {
		id := f.rule("charges", `{"actor_id":%q,"service":{"kind":%q,"units":%d,"rate_cp":%d,"location_id":%q}}`, f.actor, x.kind, x.units, x.rate, f.market)
		req := f.request(f.ready(coinQuery(srd521.CoinPayment, id.String(), "paid", x.coins)), uuid.Nil)
		f.confirm(req)
		f.confirm(req)
	}
	f.wantHolding(srd521.Coins{})
	if f.count(`SELECT count(*) FROM npcs WHERE campaign_id=$1`, f.campaign) != 0 {
		t.Fatal("hiring created an actor")
	}
}
