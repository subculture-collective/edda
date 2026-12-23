//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// coinFixture is one owned SRD campaign with a character at a market, its coin
// record, and the owner's HTTP routes.
type coinFixture struct {
	t        *testing.T
	ctx      context.Context
	campaign uuid.UUID
	actor    uuid.UUID
	market   uuid.UUID
	pouch    uuid.UUID
	router   http.Handler
	stranger http.Handler
}

func newCoinFixture(t *testing.T, stats []byte, pouch string) *coinFixture {
	t.Helper()
	f := &coinFixture{t: t, ctx: context.Background()}
	q := statedb.New(testPool)
	c, err := q.CreateCampaign(f.ctx, statedb.CreateCampaignParams{Name: "Coin fixture", RulesVersion: "srd-5.2.1", Status: "active", CreatedBy: dbutil.ToPgtype(testUserID)})
	f.must(err)
	f.campaign = dbutil.FromPgtype(c.ID)
	t.Cleanup(func() {
		_, _ = testPool.Exec(f.ctx, `DELETE FROM items WHERE campaign_id=$1`, f.campaign)
		_, _ = testPool.Exec(f.ctx, `DELETE FROM campaigns WHERE id=$1`, f.campaign)
	})
	f.market = f.location("Market")
	f.actor = f.character(f.campaign, "Mira", stats)
	if pouch != "" {
		f.pouch = f.item("Coin Pouch (29 GP)", "misc", pouch, false, 1)
	}
	f.bindCoinRoutes()
	return f
}

func (f *coinFixture) bindCoinRoutes() {
	q := statedb.New(testPool)
	e, err := engine.New(testPool, nil, config.LLMConfig{})
	f.must(err)
	logger := log.New(io.Discard)
	routes := func(user uuid.UUID) http.Handler {
		owner := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		actions := &handlers.ActionHandlers{Engine: e, Queries: q, Logger: logger}
		characters := &handlers.CharacterHandlers{Queries: q, Pool: testPool, Logger: logger}
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(user).Authenticate)
		router.Route("/campaigns/{id}", func(r chi.Router) {
			campaignRoutes := owner.CampaignRoutes(r)
			campaignRoutes.Get("/character", characters.GetCharacter)
			campaignRoutes.Get("/character/backpacks", characters.ReadBackpacks)
			campaignRoutes.Post("/rulings/backpack-volume", handlers.AnyRulesWrite, actions.DeclareBackpackVolume)
			campaignRoutes.Get("/character/action-preview", characters.PreviewAction)
			campaignRoutes.Post("/action/confirm", handlers.AnyRulesWrite, actions.ConfirmAction)
			campaignRoutes.Post("/economy/charges", handlers.AnyRulesWrite, actions.OpenCharge)
			campaignRoutes.Put("/economy/settlement", handlers.AnyRulesWrite, actions.SetSettlement)
			campaignRoutes.Post("/economy/offers", handlers.AnyRulesWrite, actions.OpenOffer)
			campaignRoutes.Post("/economy/valuables", handlers.AnyRulesWrite, actions.OpenValuable)
			campaignRoutes.Post("/economy/lifestyle-periods", handlers.AnyRulesWrite, actions.OpenLifestylePeriod)
			campaignRoutes.Post("/economy/inclusion-marks", handlers.AnyRulesWrite, actions.MarkInclusion)
			campaignRoutes.Delete("/economy/records/{record}", handlers.AnyRulesWrite, actions.WithdrawEconomyRecord)
			campaignRoutes.Post("/economy/magic-item-policy", handlers.AnyRulesWrite, actions.OpenMagicPolicy)
			campaignRoutes.Get("/economy/magic-item-guide", actions.MagicItemGuide)
			campaignRoutes.Post("/transport/animals", handlers.AnyRulesWrite, actions.DeclareTransport(srd521.TransportAnimal))
			campaignRoutes.Post("/transport/drawn-vehicles", handlers.AnyRulesWrite, actions.DeclareTransport(srd521.TransportDrawnVehicle))
			campaignRoutes.Post("/transport/vessels", handlers.AnyRulesWrite, actions.DeclareTransport(srd521.TransportVessel))
			campaignRoutes.Post("/transport/barding", handlers.AnyRulesWrite, actions.DeclareBarding)
			campaignRoutes.Post("/transport/vessels/{vessel}/berth", handlers.AnyRulesWrite, actions.SetVesselBerth)
			campaignRoutes.Post("/transport/vessels/{vessel}/damage", handlers.AnyRulesWrite, actions.DamageVessel)
			campaignRoutes.Delete("/transport/records/{record}", handlers.AnyRulesWrite, actions.WithdrawTransport)
			campaignRoutes.Get("/crafting/rulings", actions.ListCraftRulings)
			campaignRoutes.Post("/crafting/rulings", handlers.AnyRulesWrite, actions.RecordCraftRuling)
			campaignRoutes.Post("/crafting/rulings/{ruling}/disclose", handlers.AnyRulesWrite, actions.DiscloseCraftRuling)
			campaignRoutes.Delete("/crafting/rulings/{ruling}", handlers.AnyRulesWrite, actions.WithdrawCraftRuling)
		})
		return router
	}
	f.router, f.stranger = routes(testUserID), routes(uuid.New())
}

func fighterStats(t *testing.T) []byte {
	t.Helper()
	build, err := srd521.SupportedBuildForConcept("Human Fighter", "Soldier")
	if err != nil {
		t.Fatal(err)
	}
	stats, err := build.Stats()
	if err != nil {
		t.Fatal(err)
	}
	return stats
}

func (f *coinFixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *coinFixture) location(name string) uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	f.must(testPool.QueryRow(f.ctx, `INSERT INTO locations(campaign_id,name)VALUES($1,$2)RETURNING id`, f.campaign, name).Scan(&id))
	return id
}

func (f *coinFixture) character(campaign uuid.UUID, name string, stats []byte) uuid.UUID {
	f.t.Helper()
	pc, err := statedb.New(testPool).CreatePlayerCharacter(f.ctx, statedb.CreatePlayerCharacterParams{CampaignID: dbutil.ToPgtype(campaign), UserID: dbutil.ToPgtype(testUserID), Name: name, Stats: stats, Hp: 12, MaxHp: 12, Level: 1, Status: "active", Abilities: []byte(`[]`), CurrentLocationID: dbutil.ToPgtype(f.market)})
	f.must(err)
	return dbutil.FromPgtype(pc.ID)
}

func (f *coinFixture) item(name, kind, properties string, equipped bool, quantity int) uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	f.must(testPool.QueryRow(f.ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,quantity,properties)VALUES($1,$2,$3,$4,'common',$5,$6,$7)RETURNING id`, f.campaign, f.actor, name, kind, equipped, quantity, properties).Scan(&id))
	return id
}

func (f *coinFixture) setPouch(properties string) {
	f.t.Helper()
	_, err := testPool.Exec(f.ctx, `UPDATE items SET properties=$2 WHERE id=$1`, f.pouch, properties)
	f.must(err)
}

// holding reads the coin record's counts and the whole record.
func (f *coinFixture) holding() (srd521.Coins, map[string]any) {
	f.t.Helper()
	h, reason, err := game.ReadCoinHolding(f.ctx, testPool, f.campaign, f.actor, false)
	f.must(err)
	if h == nil {
		f.t.Fatal(reason)
	}
	var properties map[string]any
	f.must(json.Unmarshal(h.Properties, &properties))
	return h.Coins, properties
}

func (f *coinFixture) wantHolding(want srd521.Coins) {
	f.t.Helper()
	if got, _ := f.holding(); got != want {
		f.t.Fatalf("holding %v, want %v", got, want)
	}
}

// snapshot is everything a coin action may write.
func (f *coinFixture) snapshot() string {
	f.t.Helper()
	var s string
	f.must(testPool.QueryRow(f.ctx, `SELECT concat_ws(E'\n',
 (SELECT string_agg(concat_ws('|',id,player_character_id,name,quantity,equipped,properties,updated_at),';' ORDER BY id) FROM items WHERE campaign_id=$1),
 (SELECT string_agg(concat_ws('|',id,kind,status,facts,updated_at),';' ORDER BY id) FROM srd521_economy_records WHERE campaign_id=$1),
 (SELECT count(*) FROM srd521_coin_receipts WHERE campaign_id=$1),
 (SELECT count(*) FROM turn_attempts WHERE campaign_id=$1),
 (SELECT count(*) FROM session_logs WHERE campaign_id=$1),
 (SELECT updated_at FROM campaigns WHERE id=$1),
 (SELECT string_agg(concat_ws('|',id,status,revision,state),';' ORDER BY id) FROM srd521_transports WHERE campaign_id=$1),
 (SELECT count(*) FROM srd521_vessel_damage WHERE campaign_id=$1),
 (SELECT concat_ws('|',day,hour,minute,second) FROM campaign_time WHERE campaign_id=$1),
 (SELECT string_agg(concat_ws('|',id,hp,stats,updated_at),';' ORDER BY id) FROM player_characters WHERE campaign_id=$1),
 (SELECT string_agg(concat_ws('|',id,status,revision,item_id,updated_at),';' ORDER BY id) FROM srd521_crafting_projects WHERE campaign_id=$1),
 (SELECT string_agg(concat_ws('|',project_id,character_id,day,hours,action_id),';' ORDER BY project_id,day,character_id) FROM srd521_crafting_workdays WHERE campaign_id=$1),
 (SELECT string_agg(concat_ws('|',id,status,disclosed,project_id,value,updated_at),';' ORDER BY id) FROM srd521_crafting_rulings WHERE campaign_id=$1))`, f.campaign).Scan(&s))
	return s
}

func (f *coinFixture) call(router http.Handler, method, path, body string) *httptest.ResponseRecorder {
	f.t.Helper()
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body)))
	return recorder
}

// rule declares one GM fact and returns its record ID.
func (f *coinFixture) rule(collection, format string, args ...any) uuid.UUID {
	f.t.Helper()
	recorder := f.call(f.router, http.MethodPost, "/economy/"+collection, fmt.Sprintf(format, args...))
	if recorder.Code != http.StatusOK {
		f.t.Fatalf("ruling %s: %d %s", collection, recorder.Code, recorder.Body)
	}
	var record game.EconomyRecord
	f.must(json.Unmarshal(recorder.Body.Bytes(), &record))
	return record.ID
}

// refuseRule requires a refused ruling that writes nothing.
func (f *coinFixture) refuseRule(router http.Handler, collection, body string, code int, reason string) {
	f.t.Helper()
	before := f.snapshot()
	recorder := f.call(router, http.MethodPost, "/economy/"+collection, body)
	if recorder.Code != code || !strings.Contains(recorder.Body.String(), reason) {
		f.t.Fatalf("ruling %s %s: want %d %q, got %d %s", collection, body, code, reason, recorder.Code, recorder.Body)
	}
	if after := f.snapshot(); after != before {
		f.t.Fatalf("refused ruling wrote:\n%s\n%s", before, after)
	}
}

func (f *coinFixture) withdraw(record uuid.UUID) *httptest.ResponseRecorder {
	f.t.Helper()
	return f.call(f.router, http.MethodDelete, "/economy/records/"+record.String(), "")
}

// preview uses the web client's GET route. query is "kind=…&paid=15gp".
func (f *coinFixture) preview(query string) *game.ActionPreview {
	f.t.Helper()
	recorder := f.call(f.router, http.MethodGet, "/character/action-preview?actor_id="+f.actor.String()+"&"+query, "")
	if recorder.Code != http.StatusOK {
		f.t.Fatalf("preview %s: %d %s", query, recorder.Code, recorder.Body)
	}
	var preview game.ActionPreview
	f.must(json.Unmarshal(recorder.Body.Bytes(), &preview))
	return &preview
}

func coinQuery(kind, entry string, extra ...string) string {
	values := url.Values{"kind": {kind}, "entry_id": {entry}}
	for i := 0; i < len(extra); i += 2 {
		values.Set(extra[i], extra[i+1])
	}
	return values.Encode()
}

// unavailable requires an inert, unavailable preview with this reason.
func (f *coinFixture) unavailable(query, reason string) {
	f.t.Helper()
	before := f.snapshot()
	p := f.preview(query)
	if p.Available || p.ExpectedRevision != "" || !strings.Contains(p.Reason, reason) {
		f.t.Fatalf("%s: want unavailable %q, got %+v", query, reason, p)
	}
	if after := f.snapshot(); after != before {
		f.t.Fatalf("preview wrote:\n%s\n%s", before, after)
	}
}

// ready requires an inert, available preview.
func (f *coinFixture) ready(query string) *game.ActionPreview {
	f.t.Helper()
	before := f.snapshot()
	p := f.preview(query)
	if !p.Available || p.ExpectedRevision == "" || len(p.Costs) != 0 {
		f.t.Fatalf("%s: %+v", query, p)
	}
	if after := f.snapshot(); after != before {
		f.t.Fatalf("preview wrote:\n%s\n%s", before, after)
	}
	return p
}

func (f *coinFixture) engine() *engine.Engine {
	f.t.Helper()
	e, err := engine.New(testPool, nil, config.LLMConfig{})
	f.must(err)
	return e
}

func (f *coinFixture) request(p *game.ActionPreview, target uuid.UUID) engine.PreparedAction {
	return engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: target}
}

// confirm posts the confirmation the way the web client does.
func (f *coinFixture) confirm(request engine.PreparedAction) api.TurnResponse {
	f.t.Helper()
	body, err := json.Marshal(request)
	f.must(err)
	recorder := f.call(f.router, http.MethodPost, "/action/confirm", string(body))
	if recorder.Code != http.StatusOK {
		f.t.Fatalf("confirm: %d %s", recorder.Code, recorder.Body)
	}
	var response api.TurnResponse
	f.must(json.Unmarshal(recorder.Body.Bytes(), &response))
	return response
}

// refused requires a confirmation that changes nothing.
func (f *coinFixture) refused(request engine.PreparedAction, want error) {
	f.t.Helper()
	before := f.snapshot()
	if _, err := f.engine().ConfirmAction(f.ctx, f.campaign, request); !errors.Is(err, want) {
		f.t.Fatalf("want %v, got %v", want, err)
	}
	if after := f.snapshot(); after != before {
		f.t.Fatalf("refused confirmation wrote:\n%s\n%s", before, after)
	}
}

// rollsBack injects a failure at each stage of the commit in turn. Every one
// must leave nothing behind.
func (f *coinFixture) rollsBack(request engine.PreparedAction, stages ...string) {
	f.t.Helper()
	for _, stage := range stages {
		event, table, _ := strings.Cut(stage, " ")
		_, err := testPool.Exec(f.ctx, fmt.Sprintf(`CREATE FUNCTION fail_coin_stage() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected coin stage failure'; END $$; CREATE TRIGGER fail_coin_stage BEFORE %s ON %s FOR EACH ROW EXECUTE FUNCTION fail_coin_stage()`, event, table))
		f.must(err)
		before := f.snapshot()
		_, confirmErr := f.engine().ConfirmAction(f.ctx, f.campaign, request)
		_, err = testPool.Exec(f.ctx, fmt.Sprintf(`DROP TRIGGER fail_coin_stage ON %s; DROP FUNCTION fail_coin_stage()`, table))
		f.must(err)
		if confirmErr == nil || !strings.Contains(confirmErr.Error(), "injected coin stage failure") {
			f.t.Fatalf("%s: injected failure did not surface: %v", stage, confirmErr)
		}
		if after := f.snapshot(); after != before {
			f.t.Fatalf("%s: partial commit:\n%s\n%s", stage, before, after)
		}
	}
}

// race confirms the requests at once on separate engines and reports each error.
func (f *coinFixture) race(requests ...engine.PreparedAction) ([]*engine.TurnResult, []error) {
	f.t.Helper()
	results, errs := make([]*engine.TurnResult, len(requests)), make([]error, len(requests))
	engines := make([]*engine.Engine, len(requests))
	for i := range engines {
		engines[i] = f.engine()
	}
	var wg sync.WaitGroup
	for i := range requests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = engines[i].ConfirmAction(f.ctx, f.campaign, requests[i])
		}()
	}
	wg.Wait()
	return results, errs
}

func (f *coinFixture) count(sql string, args ...any) int {
	f.t.Helper()
	var n int
	f.must(testPool.QueryRow(f.ctx, sql, args...).Scan(&n))
	return n
}

// history is the campaign's public history, as saved.
func (f *coinFixture) history() string {
	f.t.Helper()
	var s string
	f.must(testPool.QueryRow(f.ctx, `SELECT COALESCE(string_agg(concat_ws('|',player_input,llm_response,tool_calls),E'\n' ORDER BY turn_number),'') FROM session_logs WHERE campaign_id=$1`, f.campaign).Scan(&s))
	return s
}

func (f *coinFixture) omits(history string, private ...string) {
	f.t.Helper()
	for _, secret := range private {
		if strings.Contains(history, secret) {
			f.t.Fatalf("public history discloses %q:\n%s", secret, history)
		}
	}
}

func (f *coinFixture) sheet() *srd521.CharacterSheet {
	f.t.Helper()
	recorder := f.call(f.router, http.MethodGet, "/character", "")
	var response api.CharacterResponse
	f.must(json.Unmarshal(recorder.Body.Bytes(), &response))
	if response.Sheet == nil {
		f.t.Fatalf("sheet unavailable: %d %s", recorder.Code, recorder.Body)
	}
	return response.Sheet
}

var coinStages = []string{"UPDATE items", "UPDATE srd521_economy_records", "INSERT srd521_coin_receipts", "INSERT turn_attempts", "INSERT session_logs", "UPDATE campaigns"}

// TestIntegrationCoinHoldingAndChargePayment covers #2083.
func TestIntegrationCoinHoldingAndChargePayment(t *testing.T) {
	f := newCoinFixture(t, fighterStats(t), `{"srd521_gold":20,"srd521_pp":2,"keepsake":{"note":"unchanged","n":1.5}}`)
	charge := func(price int) uuid.UUID {
		return f.rule("charges", `{"actor_id":%q,"price_cp":%d,"label":"Secret ferry toll"}`, f.actor, price)
	}
	pay := func(record uuid.UUID, coins ...string) string {
		return coinQuery(srd521.CoinPayment, record.String(), coins...)
	}

	// No charge, a malformed charge, and a charge by or for a stranger.
	f.unavailable(pay(uuid.New(), "paid", "15gp"), "No open GM charge")
	for _, body := range []string{`{"actor_id":%q,"price_cp":0,"label":"x"}`, `{"actor_id":%q,"price_cp":-5,"label":"x"}`, `{"actor_id":%q,"price_cp":1.5,"label":"x"}`, `{"actor_id":%q,"price_cp":true,"label":"x"}`, `{"actor_id":%q,"price_cp":99999999999999999999,"label":"x"}`, `{"actor_id":%q,"price_cp":1,"label":" "}`, `{"actor_id":%q,"price_cp":1,"label":"x","paid":true}`} {
		f.refuseRule(f.router, "charges", fmt.Sprintf(body, f.actor), http.StatusUnprocessableEntity, "")
	}
	f.refuseRule(f.router, "charges", `{"actor_id":"`+uuid.NewString()+`","price_cp":1,"label":"x"}`, http.StatusNotFound, "not found")
	f.refuseRule(f.stranger, "charges", `{"actor_id":"`+f.actor.String()+`","price_cp":1,"label":"x"}`, http.StatusNotFound, "campaign not found")

	first := charge(1500)
	f.refuseRule(f.router, "charges", fmt.Sprintf(`{"actor_id":%q,"price_cp":1,"label":"second"}`, f.actor), http.StatusConflict, "already open")
	sheet := f.sheet()
	if sheet.Economy == nil || sheet.Economy.Charge == nil || sheet.Economy.Charge.PriceCP != 1500 || sheet.Economy.Purse.Coins != (srd521.Coins{GP: 20, PP: 2}) || sheet.Economy.Purse.ValueCP != 4000 || sheet.Economy.Purse.Count != 22 || sheet.Economy.Purse.WeightNumerator != 11 || sheet.Economy.Purse.WeightDenominator != 25 {
		t.Fatalf("sheet coin state: %+v", sheet.Economy)
	}

	// Naming no coins gets the coins that pay it with the least change.
	if p := f.ready(pay(first)); *p.Intent.Coins != (srd521.CoinTender{Paid: srd521.Coins{PP: 1, GP: 5}}) {
		t.Fatalf("suggested payment: %+v", p.Intent.Coins)
	}
	f.unavailable(pay(first, "paid", "14gp"), "must equal the price")
	f.unavailable(pay(first, "paid", "2pp"), "must equal the price")
	f.unavailable(pay(first, "paid", "3pp", "change", "15gp"), "the holding has 2 PP")
	f.unavailable(pay(first, "paid", "150sp"), "no denomination is exchanged")
	f.unavailable(pay(first, "received", "15gp"), "not coins received")
	f.unavailable(pay(uuid.New(), "paid", "15gp"), "No open GM charge")
	f.unavailable(pay(first, "paid", "15gp")+"&quantity=2", "supported coin action")
	for _, bad := range []string{"paid=-1gp", "paid=1.5gp", "paid=truegp", "paid=1zz", "paid=99999999999gp", "paid=1gp,1gp", "paid=15gp&paid=1gp", "price_cp=1"} {
		recorder := f.call(f.router, http.MethodGet, "/character/action-preview?actor_id="+f.actor.String()+"&kind=coin-payment&entry_id="+first.String()+"&"+bad, "")
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", bad, recorder.Code, recorder.Body)
		}
	}
	for _, coins := range []string{`{"gp":-15}`, `{"gp":15.5}`, `{"gp":true}`, `{"gp":"15"}`, `{"gp":99999999999}`, `{"bp":15}`, `{"GP":15}`} {
		body := fmt.Sprintf(`{"action_id":%q,"expected_revision":"r","intent":{"actor_id":%q,"kind":"coin-payment","entry_id":%q,"coins":{"paid":%s}}}`, uuid.New(), f.actor, first, coins)
		if recorder := f.call(f.router, http.MethodPost, "/action/confirm", body); recorder.Code != http.StatusBadRequest {
			t.Fatalf("confirmed coins %s: %d %s", coins, recorder.Code, recorder.Body)
		}
	}
	// A foreign payer cannot be previewed, and cannot pay another's charge.
	other := f.character(f.campaign, "Bren", fighterStats(t))
	mine := f.actor
	f.actor = other
	f.unavailable(pay(first, "paid", "15gp"), "No open GM charge")
	f.actor = mine
	foreign := f.call(f.router, http.MethodGet, "/character/action-preview?actor_id="+uuid.NewString()+"&kind=coin-payment", "")
	if foreign.Code != http.StatusNotFound {
		t.Fatalf("foreign payer: %d %s", foreign.Code, foreign.Body)
	}

	p := f.ready(pay(first, "paid", "15gp"))
	if options := strings.Join(p.Options, " "); !strings.Contains(options, "Secret ferry toll") || !strings.Contains(options, "You will then hold 2 PP, 5 GP") {
		t.Fatalf("preview options: %s", options)
	}
	request := f.request(p, uuid.Nil)
	tampered := request
	tampered.Intent.Coins = &srd521.CoinTender{Paid: srd521.Coins{PP: 2}, Change: srd521.Coins{GP: 5}}
	f.refused(tampered, engine.ErrActionRefresh)
	targeted := request
	targeted.TargetID = f.pouch
	f.refused(targeted, engine.ErrActionRefresh)
	forged := request
	forged.Intent.ActorID = uuid.New()
	f.refused(forged, engine.ErrActionRefresh)

	f.rollsBack(request, coinStages...)
	response := f.confirm(request)
	if response.Narrative != "Mira paid a GM charge." || len(response.ResolutionEvents) != 1 || response.ResolutionEvents[0].Type != "srd_coins" {
		t.Fatalf("response: %+v", response)
	}
	f.wantHolding(srd521.Coins{GP: 5, PP: 2})
	if _, record := f.holding(); fmt.Sprint(record["keepsake"]) != "map[n:1.5 note:unchanged]" {
		t.Fatalf("unrelated JSON changed: %v", record)
	}
	paid := f.snapshot()
	if replay := f.confirm(request); replay.Narrative != response.Narrative || f.snapshot() != paid {
		t.Fatalf("replay paid again: %+v", replay)
	}
	conflicting := tampered
	f.refused(conflicting, engine.ErrActionIDConflict)
	again := request
	again.ActionID = uuid.New()
	f.refused(again, engine.ErrActionRefresh)
	f.unavailable(pay(first, "paid", "5gp"), "No open GM charge")

	var operands string
	f.must(testPool.QueryRow(f.ctx, `SELECT operands::text FROM srd521_coin_receipts WHERE action_id=$1`, request.ActionID).Scan(&operands))
	for _, want := range []string{`"holding_before"`, `"holding_after"`, `"price_cp": 1500`, `Secret ferry toll`} {
		if !strings.Contains(operands, want) {
			t.Fatalf("saved operands lack %s: %s", want, operands)
		}
	}
	f.omits(f.history(), "Secret ferry toll", "1500", "15 GP", "holding", "price_cp", first.String(), f.pouch.String(), `"gp"`)

	// 2 PP with 5 GP returned is also exact.
	f.setPouch(`{"srd521_gold":20,"srd521_pp":2}`)
	second := charge(1500)
	f.confirm(f.request(f.ready(pay(second, "paid", "2pp", "change", "5gp")), uuid.Nil))
	f.wantHolding(srd521.Coins{GP: 25})

	// A withdrawn or changed charge or holding invalidates an open preview.
	third := charge(100)
	stale := f.request(f.ready(pay(third, "paid", "1gp")), uuid.Nil)
	f.setPouch(`{"srd521_gold":24}`)
	f.refused(stale, engine.ErrActionRefresh)
	stale = f.request(f.ready(pay(third, "paid", "1gp")), uuid.Nil)
	if recorder := f.withdraw(third); recorder.Code != http.StatusNoContent {
		t.Fatalf("withdraw: %d %s", recorder.Code, recorder.Body)
	}
	f.refused(stale, engine.ErrActionRefresh)
	f.unavailable(pay(third, "paid", "1gp"), "No open GM charge")
	if recorder := f.withdraw(third); recorder.Code != http.StatusConflict {
		t.Fatalf("second withdrawal: %d %s", recorder.Code, recorder.Body)
	}

	// Racing confirmations commit once, with one action ID or two.
	fourth := charge(100)
	one := f.request(f.ready(pay(fourth, "paid", "1gp")), uuid.Nil)
	results, errs := f.race(one, one, one)
	for i := range errs {
		if errs[i] != nil && !errors.Is(errs[i], engine.ErrTurnInProgress) {
			t.Fatalf("same-ID race: %v", errs)
		}
		if errs[i] == nil && results[i].Narrative != "Mira paid a GM charge." {
			t.Fatalf("same-ID race result: %+v", results[i])
		}
	}
	f.wantHolding(srd521.Coins{GP: 23})
	fifth := charge(100)
	a := f.request(f.ready(pay(fifth, "paid", "1gp")), uuid.Nil)
	b := a
	b.ActionID = uuid.New()
	_, errs = f.race(a, b)
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("two-ID race must commit exactly once: %v", errs)
	}
	f.wantHolding(srd521.Coins{GP: 22})
	if n := f.count(`SELECT count(*) FROM srd521_coin_receipts WHERE campaign_id=$1`, f.campaign); n != 4 {
		t.Fatalf("receipts: %d", n)
	}

	// Two records, a damaged record, or none: the holding is unavailable.
	sixth := charge(100)
	extra := f.item("Second pouch", "misc", `{"srd521_gold":1}`, false, 1)
	f.unavailable(pay(sixth, "paid", "1gp"), "More than one record")
	_, err := testPool.Exec(f.ctx, `DELETE FROM items WHERE id=$1`, extra)
	f.must(err)
	for _, damaged := range []string{`{"srd521_gold":-1}`, `{"srd521_gold":1.5}`, `{"srd521_gold":true}`, `{"srd521_gold":"29"}`, `{"srd521_gold":99999999999}`, `{"srd521_gold":1,"srd521_cp":null}`} {
		f.setPouch(damaged)
		f.unavailable(pay(sixth, "paid", "1gp"), "does not hold whole coin counts")
	}
	_, err = testPool.Exec(f.ctx, `UPDATE items SET properties='{}' WHERE id=$1`, f.pouch)
	f.must(err)
	f.unavailable(pay(sixth, "paid", "1gp"), "no recorded coin holding")
}

// The fixed creation build's pouch and a class owner's starting Gold Pieces are
// each one holding, written back to the same record (#2083).
func TestIntegrationCoinStartingGoldIsOneRecord(t *testing.T) {
	cases := []struct {
		name, pouch  string
		stats        []byte
		before, left int64
	}{
		{"fixed build Coin Pouch", `{"srd521_gold":29}`, fighterStats(t), 29, 14},
		// An isolated fixture: no Barbarian build is admitted. Option B grants
		// 75 GP, saved on the same kind of record.
		{"Barbarian option B", `{"srd521_gold":75,"source_key":"srd-5.2.1:mechanic/equipment/gp"}`, []byte(`{}`), 75, 60},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newCoinFixture(t, tc.stats, tc.pouch)
			var unrelated map[string]any
			f.must(json.Unmarshal([]byte(tc.pouch), &unrelated))
			charge := f.rule("charges", `{"actor_id":%q,"price_cp":1500,"label":"Toll"}`, f.actor)
			f.wantHolding(srd521.Coins{GP: tc.before})
			f.confirm(f.request(f.ready(coinQuery(srd521.CoinPayment, charge.String(), "paid", "15gp")), uuid.Nil))
			f.wantHolding(srd521.Coins{GP: tc.left})
			_, record := f.holding()
			if record["srd521_gold"] != float64(tc.left) || record["source_key"] != unrelated["source_key"] || len(record) != 5+len(unrelated)-1 {
				t.Fatalf("record: %v", record)
			}
			if n := f.count(`SELECT count(*) FROM items WHERE campaign_id=$1 AND jsonb_exists(properties,'srd521_gold')`, f.campaign); n != 1 {
				t.Fatalf("coin records: %d", n)
			}
			var name string
			f.must(testPool.QueryRow(f.ctx, `SELECT name FROM items WHERE id=$1`, f.pouch).Scan(&name))
			if name != "Coin Pouch" {
				t.Fatalf("the record's name still restates the old balance: %q", name)
			}
			if n := f.count(`SELECT count(*) FROM player_characters WHERE id=$1 AND stats::text LIKE '%srd521_gold%'`, f.actor); n != 0 {
				t.Fatal("a second balance appeared")
			}
		})
	}
}

// TestIntegrationLifestyleAndProvisions covers #2086.
func TestIntegrationLifestyleAndProvisions(t *testing.T) {
	f := newCoinFixture(t, fighterStats(t), `{"srd521_gold":400,"srd521_sp":100,"srd521_cp":100}`)
	choose := func(name string, coins ...string) string { return coinQuery(srd521.LifestyleChoose, name, coins...) }
	buy := func(row string, quantity int, coins ...string) string {
		return coinQuery(srd521.ProvisionBuy, row, append([]string{"quantity", fmt.Sprint(quantity)}, coins...)...)
	}
	period := func(unit string, days int) uuid.UUID {
		return f.rule("lifestyle-periods", `{"unit":%q,"days":%d}`, unit, days)
	}
	f.unavailable(choose("modest", "paid", "7gp"), "No GM-recorded lifestyle period")
	for _, body := range []string{`{"unit":"week"}`, `{"unit":"week","days":0}`, `{"unit":"week","days":-7}`, `{"unit":"week","days":1.5}`, `{"unit":"fortnight","days":14}`, `{"unit":"month","days":367}`} {
		f.refuseRule(f.router, "lifestyle-periods", body, http.StatusUnprocessableEntity, "")
	}
	markBody := func(row string) string { return fmt.Sprintf(`{"actor_id":%q,"row":%q}`, f.actor, row) }
	f.refuseRule(f.router, "inclusion-marks", markBody("inn-stay-modest"), http.StatusConflict, "no recorded lifestyle")

	week := period("week", 7)
	f.refuseRule(f.router, "lifestyle-periods", `{"unit":"month","days":30}`, http.StatusConflict, "already open")
	f.refuseRule(f.router, "inclusion-marks", markBody("inn-stay-modest"), http.StatusConflict, "no recorded lifestyle")
	for name, want := range map[string]string{"modest": "7 GP", "squalid": "7 SP"} {
		if options := strings.Join(f.preview(choose(name)).Options, " "); !strings.Contains(options, "of 7 days: "+want+".") {
			t.Fatalf("%s: %s", name, options)
		}
	}
	f.unavailable(choose("lavish", "paid", "7gp"), "Choose Wretched")
	// There is no refund action.
	if p := f.preview("kind=lifestyle-refund&entry_id=modest"); p.Available {
		t.Fatalf("refund: %+v", p)
	}
	f.unavailable(choose("modest", "paid", "6gp"), "must equal the price")
	f.unavailable(choose("aristocratic", "paid", "500gp"), "must equal the price")
	f.unavailable(choose("modest", "paid", "7gp")+"&quantity=2", "supported coin action")
	sheetBefore := f.sheet()
	request := f.request(f.ready(choose("modest", "paid", "7gp")), uuid.Nil)
	f.rollsBack(request, "UPDATE items", "INSERT srd521_economy_records", "INSERT srd521_coin_receipts", "INSERT turn_attempts", "INSERT session_logs", "UPDATE campaigns")
	f.confirm(request)
	f.wantHolding(srd521.Coins{GP: 393, SP: 100, CP: 100})
	done := f.snapshot()
	f.confirm(request)
	if f.snapshot() != done {
		t.Fatal("replay charged again")
	}
	f.unavailable(choose("squalid", "paid", "7sp"), "already recorded")
	f.unavailable(choose("wretched"), "already recorded")
	choiceID := uuid.Nil
	f.must(testPool.QueryRow(f.ctx, `SELECT id FROM srd521_economy_records WHERE campaign_id=$1 AND kind='lifestyle-choice'`, f.campaign).Scan(&choiceID))
	if recorder := f.withdraw(choiceID); recorder.Code != http.StatusConflict {
		t.Fatalf("a refund was accepted: %d %s", recorder.Code, recorder.Body)
	}
	if got := f.sheet().Economy.Lifestyle; got == nil || got.Choice != "modest" || got.Days != 7 || got.Unit != "week" {
		t.Fatalf("sheet lifestyle: %+v", got)
	}

	// Inclusion is only what the GM marks.
	f.refuseRule(f.router, "inclusion-marks", markBody("ale"), http.StatusUnprocessableEntity, "Only an Inn Stay")
	f.refuseRule(f.router, "inclusion-marks", markBody("inn-stay-wretched"), http.StatusUnprocessableEntity, "Only an Inn Stay")
	f.refuseRule(f.stranger, "inclusion-marks", markBody("inn-stay-modest"), http.StatusNotFound, "campaign not found")
	for row, want := range map[string]string{"inn-stay-modest": "5 SP", "meal-modest": "1 SP", "inn-stay-wealthy": "2 GP", "ale": "4 CP", "wine-fine": "10 GP", "wine-common": "2 SP"} {
		if options := strings.Join(f.preview(buy(row, 1)).Options, " "); !strings.Contains(options, "1 × ") || !strings.Contains(options, ": "+want+".") {
			t.Fatalf("%s: %s", row, options)
		}
	}
	mark := f.rule("inclusion-marks", `{"actor_id":%q,"row":"inn-stay-modest"}`, f.actor)
	f.refuseRule(f.router, "inclusion-marks", markBody("inn-stay-modest"), http.StatusConflict, "already open")
	f.unavailable(buy("inn-stay-modest", 2), "quantity 1")
	f.unavailable(buy("inn-stay-modest", 1, "paid", "5sp"), "charges nothing")
	included := f.request(f.ready(buy("inn-stay-modest", 1)), uuid.Nil)
	f.rollsBack(included, "UPDATE srd521_economy_records", "INSERT srd521_coin_receipts", "INSERT turn_attempts", "INSERT session_logs", "UPDATE campaigns")
	response := f.confirm(included)
	receipt := fmt.Sprint(response.ResolutionEvents[0].Details["receipt"])
	if !strings.Contains(receipt, "included:true") || !strings.Contains(receipt, week.String()) || !strings.Contains(receipt, mark.String()) {
		t.Fatalf("included receipt: %s", receipt)
	}
	f.wantHolding(srd521.Coins{GP: 393, SP: 100, CP: 100})
	done = f.snapshot()
	f.confirm(included)
	if f.snapshot() != done {
		t.Fatal("a replayed marked purchase changed state")
	}
	duplicate := included
	duplicate.ActionID = uuid.New()
	f.refused(duplicate, engine.ErrActionRefresh)

	// Without a mark every row costs its table price.
	f.confirm(f.request(f.ready(buy("inn-stay-modest", 1, "paid", "5sp")), uuid.Nil))
	f.confirm(f.request(f.ready(buy("meal-modest", 1, "paid", "1sp")), uuid.Nil))
	f.confirm(f.request(f.ready(buy("inn-stay-wealthy", 1, "paid", "2gp")), uuid.Nil))
	f.confirm(f.request(f.ready(buy("ale", 1, "paid", "4cp")), uuid.Nil))
	f.confirm(f.request(f.ready(buy("wine-fine", 1, "paid", "10gp")), uuid.Nil))
	f.confirm(f.request(f.ready(buy("wine-common", 2, "paid", "4sp")), uuid.Nil))
	f.wantHolding(srd521.Coins{GP: 381, SP: 90, CP: 96})
	for _, row := range []string{"inn-stay-wretched", "meal-wretched", "rations"} {
		f.unavailable(buy(row, 1, "paid", "1cp"), "Food, Drink, and Lodging")
	}
	f.unavailable(coinQuery(srd521.ProvisionBuy, "ale", "paid", "4cp"), "whole quantity")
	for _, bad := range []string{"-1", "0", "1.5", "101", "true"} {
		recorder := f.call(f.router, http.MethodGet, "/character/action-preview?actor_id="+f.actor.String()+"&kind=provision-buy&entry_id=ale&quantity="+bad, "")
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("quantity %s: %d", bad, recorder.Code)
		}
	}

	// Closing the period withdraws its unused marks and charges nothing.
	unused := f.rule("inclusion-marks", `{"actor_id":%q,"row":"meal-poor"}`, f.actor)
	before, _ := f.holding()
	if recorder := f.withdraw(week); recorder.Code != http.StatusNoContent {
		t.Fatalf("close period: %d %s", recorder.Code, recorder.Body)
	}
	f.wantHolding(before)
	if n := f.count(`SELECT count(*) FROM srd521_economy_records WHERE id=$1 AND status='withdrawn'`, unused); n != 1 {
		t.Fatal("the closed period kept its mark")
	}
	f.unavailable(choose("modest", "paid", "7gp"), "No GM-recorded lifestyle period")

	month := period("month", 30)
	for name, want := range map[string]string{"poor": "6 GP", "aristocratic": "300 GP"} {
		if options := strings.Join(f.preview(choose(name)).Options, " "); !strings.Contains(options, "of 30 days: "+want+".") {
			t.Fatalf("%s: %s", name, options)
		}
	}
	// A choice the holding cannot cover records nothing: no debt or downgrade.
	f.setPouch(`{"srd521_gold":5}`)
	f.unavailable(choose("poor", "paid", "6gp"), "the holding has 5 GP")
	if n := f.count(`SELECT count(*) FROM srd521_economy_records WHERE campaign_id=$1 AND kind='lifestyle-choice' AND subject=$2`, f.campaign, month.String()); n != 0 {
		t.Fatal("an unpaid lifestyle was recorded")
	}
	f.setPouch(`{"srd521_gold":300}`)
	f.confirm(f.request(f.ready(choose("aristocratic", "paid", "300gp")), uuid.Nil))
	f.wantHolding(srd521.Coins{})
	unchanged := func() {
		t.Helper()
		after := f.sheet()
		after.Economy, sheetBefore.Economy = nil, nil
		got, err := json.Marshal(after)
		f.must(err)
		want, err := json.Marshal(sheetBefore)
		f.must(err)
		if string(got) != string(want) {
			t.Fatalf("a lifestyle changed the sheet:\n%s\n%s", want, got)
		}
	}
	unchanged()
	if recorder := f.withdraw(month); recorder.Code != http.StatusNoContent {
		t.Fatalf("close month: %d", recorder.Code)
	}
	period("week", 7)
	f.unavailable(choose("wretched", "paid", "1cp"), "name no coins")
	f.confirm(f.request(f.ready(choose("wretched")), uuid.Nil))
	f.wantHolding(srd521.Coins{})
	unchanged()
	// Public history names no lifestyle, price or holding.
	f.omits(f.history(), "Modest lifestyle", "Aristocratic", "aristocratic", "wretched", "Wretched", "holding", "price_cp", "300 GP", "7 GP")
}

// TestIntegrationEquipmentPurchaseAndSale covers #2084.
func TestIntegrationEquipmentPurchaseAndSale(t *testing.T) {
	const prefix = "srd-5.2.1:content/items/"
	longsword := prefix + "longsword/variant/standard"
	candle := prefix + "candle/variant/standard"
	potion := prefix + "potion-of-healing/variant/basic"
	f := newCoinFixture(t, fighterStats(t), `{"srd521_gold":20}`)
	offer := func(direction, identity string) uuid.UUID {
		return f.rule("offers", `{"location_id":%q,"direction":%q,"identity":%q}`, f.market, direction, identity)
	}
	buy := func(id uuid.UUID, coins ...string) string { return coinQuery(srd521.TradeBuy, id.String(), coins...) }
	sell := func(id uuid.UUID, coins ...string) string { return coinQuery(srd521.TradeSell, id.String(), coins...) }
	owned := func(identity string) int {
		return f.count(`SELECT count(*) FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 AND properties->>'srd521_item'=$3`, f.campaign, f.actor, identity)
	}

	f.unavailable(buy(uuid.New(), "paid", "15gp"), "No current GM offer")
	for _, identity := range []string{prefix + "longsword", "longsword"} {
		f.refuseRule(f.router, "offers", fmt.Sprintf(`{"location_id":%q,"direction":"sells","identity":%q}`, f.market, identity), http.StatusUnprocessableEntity, "can be bought or sold")
	}
	// Magic items need the GM's policy, which is off by default.
	for _, identity := range []string{potion, prefix + "amulet-of-health/variant/standard"} {
		f.refuseRule(f.router, "offers", fmt.Sprintf(`{"location_id":%q,"direction":"sells","identity":%q}`, f.market, identity), http.StatusConflict, "policy on")
	}
	f.refuseRule(f.router, "offers", fmt.Sprintf(`{"location_id":%q,"direction":"gives","identity":%q}`, f.market, longsword), http.StatusUnprocessableEntity, "sells or buys")
	f.refuseRule(f.router, "offers", fmt.Sprintf(`{"location_id":%q,"direction":"sells","identity":%q}`, uuid.New(), longsword), http.StatusNotFound, "not found")
	f.refuseRule(f.router, "offers", fmt.Sprintf(`{"location_id":%q,"direction":"sells","identity":%q,"price_cp":1}`, f.market, longsword), http.StatusUnprocessableEntity, "Only a magic-item offer")
	f.refuseRule(f.stranger, "offers", fmt.Sprintf(`{"location_id":%q,"direction":"sells","identity":%q}`, f.market, longsword), http.StatusNotFound, "campaign not found")

	// Purchase at exactly the listed price, once.
	selling := offer("sells", longsword)
	if got := f.sheet().Economy.Offers; len(got) != 1 || got[0].Name != "Longsword" || got[0].PriceCP != 1500 || got[0].Direction != "sells" {
		t.Fatalf("sheet offers: %+v", got)
	}
	f.unavailable(buy(selling, "paid", "14gp"), "must equal the price")
	f.unavailable(buy(selling, "paid", "1gp"), "must equal the price")
	f.unavailable(sell(selling, "received", "7gp,5sp"), "No current GM offer")
	elsewhere := f.location("Elsewhere")
	away := f.rule("offers", `{"location_id":%q,"direction":"sells","identity":%q}`, elsewhere, longsword)
	f.unavailable(buy(away, "paid", "15gp"), "No current GM offer")
	request := f.request(f.ready(buy(selling, "paid", "15gp")), uuid.Nil)
	priced := request
	priced.Intent.Coins = &srd521.CoinTender{Paid: srd521.Coins{GP: 1}}
	f.refused(priced, engine.ErrActionRefresh)
	f.rollsBack(request, "UPDATE items", "UPDATE srd521_economy_records", "INSERT items", "INSERT srd521_coin_receipts", "INSERT turn_attempts", "INSERT session_logs", "UPDATE campaigns")
	response := f.confirm(request)
	if response.Narrative != "Mira bought Longsword at its listed price of 15 GP." {
		t.Fatalf("narrative: %q", response.Narrative)
	}
	f.wantHolding(srd521.Coins{GP: 5})
	if owned(longsword) != 1 {
		t.Fatal("one Longsword must be granted")
	}
	var properties string
	var equipped bool
	var sword uuid.UUID
	f.must(testPool.QueryRow(f.ctx, `SELECT id,properties::text,equipped FROM items WHERE campaign_id=$1 AND properties->>'srd521_item'=$2`, f.campaign, longsword).Scan(&sword, &properties, &equipped))
	if equipped || !strings.Contains(properties, request.ActionID.String()) || strings.Contains(properties, "srd521_id") {
		t.Fatalf("acquisition record: %s equipped=%t", properties, equipped)
	}
	done := f.snapshot()
	f.confirm(request)
	if f.snapshot() != done {
		t.Fatal("a replay paid or granted again")
	}
	f.unavailable(buy(selling, "paid", "5gp"), "No current GM offer")
	f.setPouch(`{"srd521_gold":0,"srd521_pp":2}`)
	f.confirm(f.request(f.ready(buy(offer("sells", longsword), "paid", "2pp", "change", "5gp")), uuid.Nil))
	f.wantHolding(srd521.Coins{GP: 5})
	if owned(longsword) != 2 {
		t.Fatal("the second purchase grants one more")
	}

	// A withdrawn offer cannot be confirmed.
	withdrawn := offer("buys", longsword)
	staleSale := f.request(f.ready(sell(withdrawn, "received", "7gp,5sp")), sword)
	f.withdraw(withdrawn)
	f.refused(staleSale, engine.ErrActionRefresh)
	f.unavailable(sell(withdrawn, "received", "7gp,5sp"), "No current GM offer")

	// Half cost, in named coins, and the item leaves once.
	buying := offer("buys", longsword)
	f.unavailable(sell(buying, "received", "15gp"), "worth exactly 7 GP, 5 SP")
	f.unavailable(sell(buying, "paid", "1gp", "received", "7gp,5sp"), "only the coins you receive")
	if p := f.ready(sell(buying)); *p.Intent.Coins != (srd521.CoinTender{Received: srd521.Coins{GP: 7, SP: 5}}) {
		t.Fatalf("suggested sale price: %+v", p.Intent.Coins)
	}
	sale := f.ready(sell(buying, "received", "7gp,5sp"))
	if len(sale.Targets) != 2 {
		t.Fatalf("sale targets: %+v", sale.Targets)
	}
	foreignTarget := f.item("Unrelated", "misc", `{}`, false, 1)
	sale = f.ready(sell(buying, "received", "7gp,5sp"))
	f.refused(f.request(sale, uuid.Nil), engine.ErrActionRefresh)
	f.refused(f.request(sale, foreignTarget), engine.ErrActionRefresh)
	f.refused(f.request(sale, uuid.New()), engine.ErrActionRefresh)
	sold := f.request(sale, sword)
	f.rollsBack(sold, coinStages...)
	if response := f.confirm(sold); response.Narrative != "Mira sold Longsword for half its listed price." {
		t.Fatalf("sale narrative: %q", response.Narrative)
	}
	f.wantHolding(srd521.Coins{GP: 12, SP: 5})
	if owned(longsword) != 1 || f.count(`SELECT count(*) FROM items WHERE id=$1 AND player_character_id IS NULL AND quantity=1`, sword) != 1 {
		t.Fatal("the sold item must leave the seller once")
	}
	done = f.snapshot()
	f.confirm(sold)
	if f.snapshot() != done {
		t.Fatal("a replayed sale paid again")
	}
	again := f.request(f.ready(sell(offer("buys", longsword), "received", "7gp,5sp")), sword)
	f.refused(again, engine.ErrActionRefresh)

	// A stack loses one unit; an equipped or crafted item is not sold.
	javelins := f.item("Javelin", "weapon", `{"srd521_id":"javelin"}`, false, 8)
	f.confirm(f.request(f.ready(sell(offer("buys", prefix+"javelin/variant/standard"), "received", "25cp")), javelins))
	if f.count(`SELECT quantity FROM items WHERE id=$1`, javelins) != 7 {
		t.Fatal("one javelin leaves the stack")
	}
	shield := f.item("Shield", "armor", `{"srd521_id":"shield"}`, true, 1)
	shieldOffer := offer("buys", prefix+"shield/variant/standard")
	f.unavailable(sell(shieldOffer, "received", "5gp"), "Unequip it")
	_, err := testPool.Exec(f.ctx, `UPDATE items SET player_character_id=NULL WHERE id=$1`, shield)
	f.must(err)
	f.unavailable(sell(shieldOffer, "received", "5gp"), "You own nothing")
	_, err = testPool.Exec(f.ctx, `UPDATE items SET properties=jsonb_set(properties,'{srd521_acquisition,crafting_receipt}','"craft-1"') WHERE campaign_id=$1 AND player_character_id=$2 AND properties->>'srd521_item'=$3`, f.campaign, f.actor, longsword)
	f.must(err)
	crafted := uuid.Nil
	f.must(testPool.QueryRow(f.ctx, `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties->>'srd521_item'=$3`, f.campaign, f.actor, longsword).Scan(&crafted))
	var craftedOffer uuid.UUID
	f.must(testPool.QueryRow(f.ctx, `SELECT id FROM srd521_economy_records WHERE campaign_id=$1 AND kind='offer' AND status='open' AND facts->>'identity'=$2 AND facts->>'direction'='buys'`, f.campaign, longsword).Scan(&craftedOffer))
	for _, coins := range []string{"7gp,5sp", "15gp"} {
		f.unavailable(sell(craftedOffer, "received", coins), "crafting receipt")
	}

	// A Candle is bought for 1 CP, and half of it is not a whole Copper Piece.
	f.setPouch(`{"srd521_gold":12,"srd521_cp":1}`)
	f.confirm(f.request(f.ready(buy(offer("sells", candle), "paid", "1cp")), uuid.Nil))
	f.wantHolding(srd521.Coins{GP: 12})
	candleSale := offer("buys", candle)
	for _, coins := range []string{"", "1cp"} {
		f.unavailable(sell(candleSale, "received", coins), "no rounding rule")
	}

	// A Potion of Healing takes the magic-item path, even with a saved offer.
	f.item("Potion of Healing", "consumable", `{"srd521_id":"potion-of-healing"}`, false, 1)
	for _, direction := range []string{"sells", "buys"} {
		var id uuid.UUID
		f.must(testPool.QueryRow(f.ctx, `INSERT INTO srd521_economy_records(campaign_id,kind,subject,facts)VALUES($1,'offer',$2,jsonb_build_object('location_id',$3::text,'direction',$4::text,'identity',$5::text))RETURNING id`, f.campaign, "forged"+direction, f.market.String(), direction, potion).Scan(&id))
		query := buy(id, "paid", "50gp")
		if direction == "buys" {
			query = sell(id, "received", "25gp")
		}
		f.unavailable(query, "magic items is off")
	}

	// Only a GM-recorded object keeps its full value; a class is never inferred.
	gem := f.item("Ruby gem", "misc", `{}`, false, 1)
	valuableBody := func(item uuid.UUID, class string, value int) string {
		return fmt.Sprintf(`{"actor_id":%q,"item_id":%q,"class":%q,"value_cp":%d}`, f.actor, item, class, value)
	}
	f.unavailable(sell(uuid.New(), "received", "50gp"), "No current GM offer")
	f.refuseRule(f.router, "valuables", valuableBody(gem, "jewel", 5000), http.StatusUnprocessableEntity, "class must be")
	f.refuseRule(f.router, "valuables", valuableBody(gem, "gem", 0), http.StatusUnprocessableEntity, "value_cp")
	f.refuseRule(f.router, "valuables", valuableBody(crafted, "art-object", 1500), http.StatusConflict, "not SRD Equipment")
	f.refuseRule(f.router, "valuables", valuableBody(f.pouch, "trade-good", 5), http.StatusConflict, "not SRD Equipment")
	f.refuseRule(f.router, "valuables", valuableBody(sword, "art-object", 1500), http.StatusNotFound, "not found")
	valuable := f.rule("valuables", `{"actor_id":%q,"item_id":%q,"class":"gem","value_cp":5000}`, f.actor, gem)
	gemOffer := offer("buys", game.ValuableIdentity(valuable))
	f.refuseRule(f.router, "offers", fmt.Sprintf(`{"location_id":%q,"direction":"sells","identity":%q}`, f.market, game.ValuableIdentity(valuable)), http.StatusUnprocessableEntity, "only be offered a buyer")
	f.unavailable(sell(gemOffer, "received", "25gp"), "worth exactly 50 GP")
	gemSale := f.ready(sell(gemOffer, "received", "50gp"))
	if len(gemSale.Targets) != 1 || gemSale.Targets[0].ID != gem {
		t.Fatalf("gem targets: %+v", gemSale.Targets)
	}
	// Withdrawing the record withdraws its offer: the object alone has no value.
	staleGem := f.request(gemSale, gem)
	f.withdraw(valuable)
	f.refused(staleGem, engine.ErrActionRefresh)
	f.unavailable(sell(gemOffer, "received", "50gp"), "No current GM offer")
	valuable = f.rule("valuables", `{"actor_id":%q,"item_id":%q,"class":"gem","value_cp":5000}`, f.actor, gem)
	gemRequest := f.request(f.ready(sell(offer("buys", game.ValuableIdentity(valuable)), "received", "50gp")), gem)
	f.rollsBack(gemRequest, coinStages...)
	if response := f.confirm(gemRequest); response.Narrative != "Mira sold a valuable at its full recorded value." {
		t.Fatalf("valuable narrative: %q", response.Narrative)
	}
	f.wantHolding(srd521.Coins{GP: 62})
	f.omits(f.history(), "Ruby", "50 GP", "5000", "holding", "price_cp", valuable.String(), gem.String())
}

func TestIntegrationPurchasedAmmunitionPieces(t *testing.T) {
	combatTable := newResourceTable(t, "fighter", 5, 10)
	f := &coinFixture{t: t, ctx: context.Background(), campaign: combatTable.campaign, actor: combatTable.actor}
	f.must(testPool.QueryRow(f.ctx, `SELECT current_location_id FROM player_characters WHERE id=$1`, f.actor).Scan(&f.market))
	f.pouch = f.item("Coin pouch", "misc", `{"srd521_gold":20,"srd521_cp":10}`, false, 1)
	f.bindCoinRoutes()
	var bolts uuid.UUID
	for _, ammo := range []struct {
		slug, paid string
		pieces     int
	}{
		{"arrows", "1gp", 20}, {"bolts", "1gp", 20}, {"bullets-firearm", "3gp", 10}, {"bullets-sling", "4cp", 20}, {"needles", "1gp", 50},
	} {
		identity := srd521.AmmunitionVariantPrefix + ammo.slug
		offer := f.rule("offers", `{"location_id":%q,"direction":"sells","identity":%q}`, f.market, identity)
		query := coinQuery(srd521.TradeBuy, offer.String(), "paid", ammo.paid)
		before := f.snapshot()
		p := f.ready(query)
		if !strings.Contains(strings.Join(p.Options, " "), fmt.Sprintf("(%d pieces)", ammo.pieces)) || f.snapshot() != before {
			t.Fatalf("purchase preview changed state or omitted quantity: %+v", p)
		}
		req := f.request(p, uuid.Nil)
		if ammo.slug == "bolts" {
			f.rollsBack(req, "UPDATE items", "UPDATE srd521_economy_records", "INSERT items", "INSERT srd521_coin_receipts", "INSERT session_logs")
		}
		first := f.confirm(req)
		if !strings.Contains(first.Narrative, fmt.Sprintf("(%d pieces)", ammo.pieces)) {
			t.Fatalf("receipt omitted quantity: %q", first.Narrative)
		}
		done := f.snapshot()
		replayed := f.confirm(req)
		if first.Narrative != replayed.Narrative || f.snapshot() != done {
			t.Fatal("purchase replay changed the purchase")
		}
		var item uuid.UUID
		var quantity int
		f.must(testPool.QueryRow(f.ctx, `SELECT id,quantity FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties->>'srd521_item'=$3 AND properties->>'srd521_ammunition_unit'='piece' AND properties#>>'{srd521_acquisition,receipt}'=$4`, f.campaign, f.actor, identity, req.ActionID.String()).Scan(&item, &quantity))
		if quantity != ammo.pieces {
			t.Fatalf("%s: got %d pieces want %d", ammo.slug, quantity, ammo.pieces)
		}
		if ammo.slug == "bolts" {
			bolts = item
		}
	}
	f.wantHolding(srd521.Coins{GP: 14, CP: 6})

	// A legacy purchase of a listed bundle has no piece marker. Its row
	// must not become ammunition or be affected by spending or recovery.
	legacy := f.item("Legacy bundles", "misc", `{"srd521_item":"srd-5.2.1:content/items/ammunition/variant/bolts","srd521_acquisition":{"kind":"purchase"}}`, false, 90)
	combatTable.monkWolfFoe(30)
	combatTable.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, combatTable.target)
	combatTable.act(combat.EncounterStart, "", combatTable.target, 18, 1)
	crossbow := combatTable.equip("light-crossbow", "Light Crossbow")
	p := combatTable.previewIntent(attackIntent(crossbow))
	if !p.Available {
		t.Fatal(p.Reason)
	}
	req := combatTable.request(p, combatTable.target)
	combatTable.rollsBack(req, []int{10, 4}, [2]string{"items", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	winner, result := combatTable.races(req, 10, 4)
	combatTable.replays(winner, result)
	if n, _, spent := combatTable.itemState(bolts); n != 19 || spent != 1 {
		t.Fatal(n, spent)
	}
	combatTable.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	combatTable.act(srd521.MartialAttack, crossbow.String(), combatTable.target, 10, 4)
	combatTable.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	combatTable.exec(`UPDATE npcs SET hp=3 WHERE id=$1`, combatTable.target)
	combatTable.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		distance := 30
		e.Space.DistanceFeet = &distance
		return nil
	})
	last := combatTable.act(srd521.MartialAttack, crossbow.String(), combatTable.target, 10, 4)
	if combatTable.encounter().Status == "active" {
		t.Fatalf("the fight goes on: %s", last.Narrative)
	}
	if n, _, spent := combatTable.itemState(bolts); n != 17 || spent != 3 {
		t.Fatal(n, spent)
	}
	combatTable.act(srd521.AmmoRecoverAction, "", uuid.Nil)
	if n, _, spent := combatTable.itemState(bolts); n != 18 || spent != 0 {
		t.Fatal(n, spent)
	}
	if n, _, spent := combatTable.itemState(legacy); n != 90 || spent != 0 {
		t.Fatal(n, spent)
	}
}
