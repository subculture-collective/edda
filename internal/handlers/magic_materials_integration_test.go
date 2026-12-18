//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

type materialDice struct {
	value int
	calls atomic.Int32
}

func (d *materialDice) Intn(n int) int {
	if n != 100 {
		panic("not percentile")
	}
	d.calls.Add(1)
	return d.value - 1
}

func (f *coinFixture) materialEngine(value int) (*engine.Engine, *materialDice) {
	d := &materialDice{value: value}
	e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(d))
	f.must(err)
	return e, d
}
func (f *coinFixture) materialRequest(product string) engine.CraftRulingDeclaration {
	return engine.CraftRulingDeclaration{ActorID: f.actor, Product: product, Kind: srd521.RulingMaterialAvailability, Roll: true, ActionID: uuid.New()}
}
func TestIntegrationMagicMaterialChecks(t *testing.T) {
	f := newCoinFixture(t, arcanaCraftStats(t, "Herbalism Kit", true), `{"srd521_gold":0,"srd521_pp":50}`)
	f.item("Herbalism Kit", "misc", `{"srd521_item":"`+srd521.HerbalismKitIdentity+`"}`, false, 1)
	product := srd521.ResistancePotionIdentity
	e, d := f.materialEngine(76)
	request := f.materialRequest(product)
	apply := func(req engine.CraftRulingDeclaration) (*game.CraftRuling, error) {
		return e.RecordCraftRuling(f.ctx, f.campaign, testUserID, req)
	}
	refuse := func(req engine.CraftRulingDeclaration, want string) {
		t.Helper()
		_, err := apply(req)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("want %q got %v", want, err)
		}
	}
	refuse(request, "record a settlement")
	if d.calls.Load() != 0 {
		t.Fatal("missing settlement rolled")
	}
	// Direct rulings do not require settlement facts or consume percentile dice.
	directWand := engine.CraftRulingDeclaration{ActorID: f.actor, Product: srd521.MagicDetectionWandIdentity, Kind: srd521.RulingMaterialAvailability, Value: json.RawMessage("true")}
	wand, err := apply(directWand)
	f.must(err)
	if wand.MaterialCheck != nil || d.calls.Load() != 0 {
		t.Fatal("direct decision rolled")
	}
	f.must(e.WithdrawCraftRuling(f.ctx, f.campaign, testUserID, wand.ID))
	settlement := fmt.Sprintf(`{"location_id":%q,"class":"city"}`, f.market)
	if r := f.call(f.stranger, "PUT", "/economy/settlement", settlement); r.Code != 404 {
		t.Fatalf("stranger settlement %d", r.Code)
	}
	if r := f.call(f.router, "PUT", "/economy/settlement", settlement); r.Code != 204 && r.Code != 200 {
		t.Fatalf("settlement %d %s", r.Code, r.Body)
	}
	body, _ := json.Marshal(request)
	if r := f.call(f.stranger, "POST", "/crafting/rulings", string(body)); r.Code != 404 {
		t.Fatalf("foreign check %d", r.Code)
	}
	forged := strings.TrimSuffix(string(body), "}") + `,"percentile":75}`
	if r := f.call(f.router, "POST", "/crafting/rulings", forged); r.Code != 422 {
		t.Fatalf("forged check %d %s", r.Code, r.Body)
	}
	request.Value = json.RawMessage("75")
	refuse(request, "no client value")
	request.Value = nil
	for _, bad := range []string{srd521.PlateArmorIdentity, srd521.HealingPotionIdentity, "spell-scroll"} {
		q := f.materialRequest(bad)
		_, err := apply(q)
		if err == nil {
			t.Fatalf("invalid %s", bad)
		}
	}
	if d.calls.Load() != 0 {
		t.Fatal("invalid check rolled")
	}
	f.setDay(10)
	f.unavailable(startQuery(product, "10pp"), "raw materials")
	for _, table := range []string{"srd521_crafting_rulings", "srd521_magic_material_checks", "session_logs"} {
		_, err := testPool.Exec(f.ctx, fmt.Sprintf(`CREATE FUNCTION fail_material() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected material failure'; END $$; CREATE TRIGGER fail_material BEFORE INSERT ON %s FOR EACH ROW EXECUTE FUNCTION fail_material()`, table))
		f.must(err)
		before := f.snapshot()
		_, err = apply(request)
		_, cleanup := testPool.Exec(f.ctx, fmt.Sprintf(`DROP TRIGGER fail_material ON %s; DROP FUNCTION fail_material()`, table))
		f.must(cleanup)
		if err == nil || !strings.Contains(err.Error(), "injected material failure") {
			t.Fatalf("%s got %v", table, err)
		}
		if f.snapshot() != before || f.count(`SELECT count(*) FROM srd521_magic_material_checks WHERE campaign_id=$1`, f.campaign) != 0 || f.count(`SELECT count(*) FROM srd521_crafting_rulings WHERE campaign_id=$1 AND product=$2`, f.campaign, product) != 0 {
			t.Fatal("partial check persisted")
		}
	}
	failed, err := apply(request)
	f.must(err)
	if failed.MaterialCheck == nil || failed.MaterialCheck.Available || failed.MaterialCheck.Day != 10 || failed.MaterialCheck.Percentile != 76 {
		t.Fatalf("failed %+v", failed)
	}
	f.unavailable(startQuery(product, "10pp"), "raw materials")
	calls := d.calls.Load()
	retry, err := apply(request)
	f.must(err)
	if retry.ID != failed.ID || *retry.MaterialCheck != *failed.MaterialCheck || d.calls.Load() != calls {
		t.Fatal("replay changed roll")
	}
	body = []byte(fmt.Sprintf(`{"actor_id":%q,"product":%q,"kind":"raw-material-availability","roll":true,"action_id":%q}`, f.actor, product, request.ActionID))
	response := f.call(f.router, "POST", "/crafting/rulings", string(body))
	var httpReceipt game.CraftRuling
	if response.Code != 200 {
		t.Fatalf("HTTP replay %d %s", response.Code, response.Body)
	}
	f.must(json.Unmarshal(response.Body.Bytes(), &httpReceipt))
	if httpReceipt.MaterialCheck == nil || *httpReceipt.MaterialCheck != *failed.MaterialCheck {
		t.Fatalf("HTTP replay %+v", httpReceipt)
	}

	conflict := request
	conflict.Product = srd521.MagicDetectionWandIdentity
	refuse(conflict, "different material-check terms")
	f.setDay(16)
	refuse(f.materialRequest(product), "Wait at least 7")
	f.must(e.WithdrawCraftRuling(f.ctx, f.campaign, testUserID, failed.ID))
	refuse(f.materialRequest(product), "Wait at least 7")
	if d.calls.Load() != calls {
		t.Fatal("early or conflicting check rolled")
	}
	// A different product is independent; direct GM decisions use no dice.
	direct := engine.CraftRulingDeclaration{ActorID: f.actor, Product: srd521.PlusOnePlateIdentity, Kind: srd521.RulingMaterialAvailability, Value: json.RawMessage("true")}
	r, err := apply(direct)
	f.must(err)
	if r.MaterialCheck != nil || d.calls.Load() != calls {
		t.Fatal("direct rolled")
	}
	f.setDay(17)
	e, d = f.materialEngine(75)
	q := f.materialRequest(product)
	// Separate engines share DB locks. Same ID converges to one result.
	e2, d2 := f.materialEngine(75)
	var wg sync.WaitGroup
	var results [2]*game.CraftRuling
	var errs [2]error
	for i, eng := range []*engine.Engine{e, e2} {
		wg.Add(1)
		go func(i int, eng *engine.Engine) {
			defer wg.Done()
			results[i], errs[i] = eng.RecordCraftRuling(f.ctx, f.campaign, testUserID, q)
		}(i, eng)
	}
	wg.Wait()
	if errs[0] != nil && errs[1] != nil {
		t.Fatalf("both racing checks failed: %v", errs)
	}
	for i, err := range errs {
		if errors.Is(err, engine.ErrTurnInProgress) {
			// The shared turn lock deliberately refuses a concurrent request.
			// Reconnect with its original ID to recover the committed result.
			results[i], errs[i] = e.RecordCraftRuling(f.ctx, f.campaign, testUserID, q)
		}
		f.must(errs[i])
	}
	if results[0].ID != results[1].ID || !results[0].MaterialCheck.Available || results[0].MaterialCheck.Day != 17 || d.calls.Load()+d2.calls.Load() != 1 {
		t.Fatalf("race %+v %+v", results[0], results[1])
	}
	refuse(f.materialRequest(product), "already open")
	saved, err := e.CraftRulings(f.ctx, f.campaign, testUserID)
	f.must(err)
	if len(saved) != 2 {
		t.Fatalf("saved %+v", saved)
	}
	web := f.ready(startQuery(product, "10pp"))
	tui, err := e.PreviewCraftAction(engine.WithActor(f.ctx, f.actor), f.campaign, game.ActionIntent{Kind: srd521.CraftStart, EntryID: product, Coins: &srd521.CoinTender{Paid: srd521.Coins{PP: 10}}})
	f.must(err)
	if !tui.Available || tui.ExpectedRevision != web.ExpectedRevision {
		t.Fatalf("shared TUI %+v / web %+v", tui, web)
	}
	f.unavailable(startQuery(srd521.MagicDetectionWandIdentity, "20pp"), "raw materials")
	f.omits(f.history(), "percentile", "raw-material-availability", product)
	start := f.craftReady(startQuery(product, "10pp"))
	f.rollsBack(start, craftStartStages...)
	f.confirm(start)
	retry, err = apply(q)
	f.must(err)
	if retry.ID != results[0].ID || *retry.MaterialCheck != *results[0].MaterialCheck {
		t.Fatal("lost receipt after start")
	}
}

func TestIntegrationMagicMaterialOtherSettlement(t *testing.T) {
	f := newCoinFixture(t, arcanaCraftStats(t, "Herbalism Kit", true), `{"srd521_gold":0,"srd521_pp":50}`)
	e, d := f.materialEngine(26)
	f.must(e.SetSettlement(f.ctx, f.campaign, testUserID, game.Settlement{LocationID: f.market, Class: "town"}))
	req := f.materialRequest(srd521.ResistancePotionIdentity)
	r, err := e.RecordCraftRuling(f.ctx, f.campaign, testUserID, req)
	f.must(err)
	if r.MaterialCheck.Available || r.MaterialCheck.Percentile != 26 {
		t.Fatal(r)
	}
	f.setDay(8)
	e, d2 := f.materialEngine(25)
	f.must(e.SetSettlement(f.ctx, f.campaign, testUserID, game.Settlement{LocationID: f.market, Class: "village"}))
	req.ActionID = uuid.New()
	r, err = e.RecordCraftRuling(f.ctx, f.campaign, testUserID, req)
	f.must(err)
	if !r.MaterialCheck.Available || r.MaterialCheck.Percentile != 25 || d.calls.Load() != 1 || d2.calls.Load() != 1 {
		t.Fatal(r)
	}
	if err := e.WithdrawCraftRuling(f.ctx, f.campaign, testUserID, r.ID); err != nil {
		t.Fatal(err)
	}
	req.ActionID = uuid.New()
	if _, err = e.RecordCraftRuling(f.ctx, f.campaign, testUserID, req); err == nil || !strings.Contains(err.Error(), "cannot be rerolled") {
		t.Fatalf("withdrawn success reroll %v", err)
	}
	if d2.calls.Load() != 1 {
		t.Fatal("withdrawn success rolled")
	}
	// A settlement fact for a different scene is not a fact about this crafter.
	here := f.location("Wilderness")
	_, err = testPool.Exec(f.ctx, `UPDATE player_characters SET current_location_id=$1 WHERE id=$2`, here, f.actor)
	f.must(err)
	req = f.materialRequest(srd521.MagicDetectionWandIdentity)
	if _, err = e.RecordCraftRuling(f.ctx, f.campaign, testUserID, req); err == nil || !strings.Contains(err.Error(), "settlement") {
		t.Fatalf("other location allowed %v", err)
	}
}
