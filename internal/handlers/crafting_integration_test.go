//go:build integration

package handlers_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
	"github.com/google/uuid"
)

const (
	testOneDayProduct  = "test:one-day"
	testFiveDayProduct = "test:five-day"
	testPairProduct    = "test:pair"
)

// registerTestProcedure adds the ledger's test-only descriptor (#2114): a 1-day
// 25 GP project, a 5-day 150 GP project and a two-participant one. Only this
// integration build can register it.
func registerTestProcedure(t *testing.T) (restore func()) {
	t.Helper()
	products := []srd521.CraftOffering{{Identity: testOneDayProduct, Name: "Fixture Charm"}, {Identity: testFiveDayProduct, Name: "Fixture Idol"}, {Identity: testPairProduct, Name: "Fixture Raft"}}
	restore = game.RegisterTestCraftProcedure(srd521.CraftProcedure{ID: "test-only", Products: products, Assistants: true,
		RulingKinds: []string{srd521.RulingDayCount, srd521.RulingMaterialAvailability},
		Describe: func(p srd521.CraftProposal) (srd521.CraftDescriptor, error) {
			d := srd521.CraftDescriptor{Procedure: "test-only", Product: srd521.CraftProduct{Identity: p.Product, ItemType: "misc"}, Days: 1, CostCP: 2500, SourceIDs: []string{"test:source"}}
			for _, o := range products {
				if o.Identity == p.Product {
					d.Product.Name = o.Name
				}
			}
			for _, w := range p.Workers {
				d.Participants = append(d.Participants, w.ID)
			}
			switch p.Product {
			case testFiveDayProduct:
				d.Days, d.CostCP = 5, 15000
			case testPairProduct:
				if len(p.Workers) != 2 {
					return d, srd521.CraftRefusal("This fixture takes two participants.")
				}
				d.Days = 2
			}
			if ruled, ok := p.Rulings[srd521.RulingDayCount]; ok {
				d.Days, d.Rulings = int(ruled.Number), []string{srd521.RulingDayCount}
			}
			return d, nil
		}})
	t.Cleanup(restore)
	return restore
}

// startQuery is the web client's preview of one project start.
func startQuery(product, paid string, extra ...string) string {
	return coinQuery(srd521.CraftStart, product, append([]string{"paid", paid}, extra...)...)
}

func workQuery(project uuid.UUID, day, hours int) string {
	return coinQuery(srd521.CraftWorkday, project.String(), "day", strconv.Itoa(day), "hours", strconv.Itoa(hours))
}

func (f *coinFixture) setDay(day int) {
	f.t.Helper()
	_, err := testPool.Exec(f.ctx, `INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,$2,8,0,0) ON CONFLICT(campaign_id) DO UPDATE SET day=EXCLUDED.day`, f.campaign, day)
	f.must(err)
}

func (f *coinFixture) clockText() string {
	f.t.Helper()
	var s string
	f.must(testPool.QueryRow(f.ctx, `SELECT COALESCE((SELECT concat_ws('|',day,hour,minute,second) FROM campaign_time WHERE campaign_id=$1),'')`, f.campaign).Scan(&s))
	return s
}

// craftReady is ready for a workday, which charges nothing.
func (f *coinFixture) craftReady(query string) engine.PreparedAction {
	f.t.Helper()
	return f.request(f.ready(query), uuid.Nil)
}

// startCraft confirms one paid start and returns the project it opened.
func (f *coinFixture) startCraft(query string) uuid.UUID {
	f.t.Helper()
	request := f.craftReady(query)
	f.confirm(request)
	return f.craftProject(request.ActionID)
}

func (f *coinFixture) craftProject(startAction uuid.UUID) uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	f.must(testPool.QueryRow(f.ctx, `SELECT (operands->>'crafting_project_id')::uuid FROM srd521_coin_receipts WHERE action_id=$1`, startAction).Scan(&id))
	return id
}

func (f *coinFixture) work(project uuid.UUID, day int) api.TurnResponse {
	f.t.Helper()
	return f.confirm(f.craftReady(workQuery(project, day, 8)))
}

func (f *coinFixture) craftRuling(product, kind, value string) game.CraftRuling {
	f.t.Helper()
	recorder := f.call(f.router, http.MethodPost, "/crafting/rulings", fmt.Sprintf(`{"actor_id":%q,"product":%q,"kind":%q,"value":%s}`, f.actor, product, kind, value))
	if recorder.Code != http.StatusOK {
		f.t.Fatalf("ruling %s: %d %s", kind, recorder.Code, recorder.Body)
	}
	var ruling game.CraftRuling
	f.must(json.Unmarshal(recorder.Body.Bytes(), &ruling))
	return ruling
}

func (f *coinFixture) crafted(identity string) int {
	f.t.Helper()
	return f.count(`SELECT count(*) FROM items WHERE campaign_id=$1 AND properties->>'srd521_item'=$2`, f.campaign, identity)
}

func (f *coinFixture) crafter(name, tool string) uuid.UUID {
	f.t.Helper()
	id := f.character(f.campaign, name, craftStats(f.t, tool))
	return id
}

// craftStats is the supported Fighter with the creation record's tool replaced.
// No supported build records these tools, so this is an isolated test
// entitlement.
func craftStats(t *testing.T, tool string) []byte {
	t.Helper()
	var stats map[string]any
	if err := json.Unmarshal(fighterStats(t), &stats); err != nil {
		t.Fatal(err)
	}
	stats["srd521_creation"].(map[string]any)["tool"] = tool
	out, err := json.Marshal(stats)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

var (
	craftStartStages = []string{"UPDATE items", "INSERT srd521_crafting_projects", "INSERT srd521_coin_receipts", "INSERT turn_attempts", "INSERT session_logs", "UPDATE campaigns"}
	craftDayStages   = []string{"INSERT srd521_crafting_workdays", "UPDATE srd521_crafting_projects", "INSERT turn_attempts", "INSERT session_logs", "UPDATE campaigns"}
)

// TestIntegrationCraftingLedger covers the fixtures of #2114 with the test-only
// procedure.
func TestIntegrationCraftingLedger(t *testing.T) {
	restore := registerTestProcedure(t)
	f := newCoinFixture(t, fighterStats(t), `{"srd521_gold":24,"srd521_sp":9,"keepsake":"unchanged"}`)

	// Coins that cannot cover the cost open no project.
	f.unavailable(startQuery(testOneDayProduct, "25gp"), "the holding has 24 GP")
	f.unavailable(startQuery(testOneDayProduct, "24gp,9sp"), "must equal the price")
	f.setPouch(`{"srd521_gold":300,"keepsake":"unchanged"}`)
	// A descriptor from an unqualified procedure, a foreign actor and a foreign
	// participant are refused.
	f.unavailable(startQuery("test:unregistered", "25gp"), "Only the products listed here")
	f.unavailable(startQuery(testOneDayProduct, "25gp", "assistants", uuid.NewString()), "of this campaign")
	f.unavailable(startQuery(testOneDayProduct, "25gp", "assistants", f.actor.String()), "never the crafter")
	f.unavailable(startQuery(testOneDayProduct, "25gp", "day", "1"), "records no workday")
	if r := f.call(f.router, http.MethodGet, "/character/action-preview?actor_id="+uuid.NewString()+"&kind=craft-start", ""); r.Code != http.StatusNotFound {
		t.Fatalf("foreign actor: %d %s", r.Code, r.Body)
	}
	for _, bad := range []string{"assistants=x", "day=0", "day=-1", "hours=7.5", "hours=", "progress=50", "days=1", "cost=1"} {
		if r := f.call(f.router, http.MethodGet, "/character/action-preview?actor_id="+f.actor.String()+"&kind=craft-start&entry_id="+testOneDayProduct+"&"+bad, ""); r.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", bad, r.Code, r.Body)
		}
	}

	// The 1-day, 25 GP project: the start pays 2,500 CP once.
	p := f.ready(startQuery(testOneDayProduct, "25gp"))
	if options := strings.Join(p.Options, " "); !strings.Contains(options, "pay 25 GP once") || !strings.Contains(options, "1 workday of 8 hours") {
		t.Fatalf("start preview: %s", options)
	}
	start := f.request(p, uuid.Nil)
	tampered := start
	tampered.Intent.Craft = &game.CraftSelection{Assistants: []uuid.UUID{uuid.New()}}
	f.refused(tampered, engine.ErrActionRefresh)
	targeted := start
	targeted.TargetID = f.pouch
	f.refused(targeted, engine.ErrActionRefresh)
	f.rollsBack(start, craftStartStages...)
	before := f.clockText()
	// The same confirmation racing itself pays once.
	_, errs := f.race(start, start)
	if errs[0] != nil && errs[1] != nil {
		t.Fatalf("racing start: %v", errs)
	}
	f.wantHolding(srd521.Coins{GP: 275})
	if n := f.count(`SELECT count(*) FROM srd521_crafting_projects WHERE campaign_id=$1`, f.campaign); n != 1 || f.crafted(testOneDayProduct) != 0 {
		t.Fatalf("start: %d projects, %d items", n, f.crafted(testOneDayProduct))
	}
	paid := f.snapshot()
	if replay := f.confirm(start); replay.Narrative != "Mira started a crafting project: Fixture Charm." || f.snapshot() != paid {
		t.Fatalf("replay: %+v", replay)
	}
	f.refused(tampered, engine.ErrActionIDConflict)
	again := start
	again.ActionID = uuid.New()
	f.refused(again, engine.ErrActionRefresh)
	charm := f.craftProject(start.ActionID)

	f.unavailable(workQuery(charm, 1, 7), "exactly 8 hours")
	f.unavailable(workQuery(charm, 2, 8), "has not reached day 2")
	f.unavailable(coinQuery(srd521.CraftWorkday, charm.String()), "Name the campaign day")
	f.unavailable(coinQuery(srd521.CraftWorkday, charm.String(), "day", "1", "hours", "8", "assistants", f.actor.String()), "fixed when it starts")
	f.unavailable(coinQuery(srd521.CraftWorkday, charm.String(), "day", "1", "hours", "8", "paid", "1gp"), "supported workday")
	f.unavailable(workQuery(uuid.New(), 1, 8), "your own crafting projects")
	// A non-participant cannot record a workday on it.
	other := f.character(f.campaign, "Bren", fighterStats(t))
	mine := f.actor
	f.actor = other
	f.unavailable(workQuery(charm, 1, 8), "your own crafting projects")
	f.actor = mine

	last := f.craftReady(workQuery(charm, 1, 8))
	f.rollsBack(last, append([]string{"INSERT items"}, craftDayStages...)...)
	response := f.confirm(last)
	if response.Narrative != "Mira completed a crafting project: Fixture Charm." || len(response.ResolutionEvents) != 1 || response.ResolutionEvents[0].Type != "srd_crafting" {
		t.Fatalf("completion: %+v", response)
	}
	done := f.snapshot()
	if replay := f.confirm(last); replay.Narrative != response.Narrative || f.snapshot() != done {
		t.Fatalf("completion replay: %+v", replay)
	}
	conflicting := last
	conflicting.Intent.Craft = &game.CraftSelection{Day: 1, Hours: 7}
	f.refused(conflicting, engine.ErrActionIDConflict)
	second := last
	second.ActionID = uuid.New()
	f.refused(second, engine.ErrActionRefresh)
	f.unavailable(workQuery(charm, 1, 8), "already complete")
	if f.crafted(testOneDayProduct) != 1 || f.clockText() != before {
		t.Fatalf("items %d, clock %q to %q", f.crafted(testOneDayProduct), before, f.clockText())
	}
	// Creating the item neither equips nor uses it.
	if n := f.count(`SELECT count(*) FROM items i JOIN srd521_crafting_projects p ON p.item_id=i.id WHERE p.id=$1 AND i.player_character_id=$2 AND NOT i.equipped AND i.quantity=1 AND i.properties->'srd521_acquisition'->>'crafting_receipt'=$3 AND NOT i.properties ? 'srd521_id'`, charm, f.actor, last.ActionID.String()); n != 1 {
		t.Fatal("crafted item record")
	}
	if _, record := f.holding(); record["keepsake"] != "unchanged" {
		t.Fatalf("unrelated JSON changed: %v", record)
	}

	// The 5-day, 150 GP project: days 1-2, an unrelated gap, then days 6-8.
	idol := f.startCraft(startQuery(testFiveDayProduct, "150gp"))
	f.wantHolding(srd521.Coins{GP: 125})
	// Day 1 already holds this participant's workday on the first project.
	f.unavailable(workQuery(idol, 1, 8), "Mira already recorded a workday on campaign day 1")
	f.setDay(8)
	for i, day := range []int{2, 3, 6, 7, 8} {
		if f.crafted(testFiveDayProduct) != 0 {
			t.Fatalf("item before day %d", i+1)
		}
		if i == 1 {
			// Two racing confirmations of one workday commit once.
			first := f.craftReady(workQuery(idol, day, 8))
			rival := first
			rival.ActionID = uuid.New()
			_, errs := f.race(first, rival)
			if (errs[0] == nil) == (errs[1] == nil) {
				t.Fatalf("racing workdays: %v", errs)
			}
			f.unavailable(workQuery(idol, day, 8), "already recorded a workday on campaign day 3")
			continue
		}
		if response := f.work(idol, day); i < 4 && !strings.Contains(response.Narrative, "recorded a workday on campaign day") {
			t.Fatalf("workday: %s", response.Narrative)
		}
	}
	if f.crafted(testFiveDayProduct) != 1 || f.count(`SELECT count(*) FROM srd521_crafting_workdays WHERE project_id=$1`, idol) != 5 || f.clockText() != "8|8|0|0" {
		t.Fatalf("five-day project: %d items, clock %s", f.crafted(testFiveDayProduct), f.clockText())
	}

	// Two participants each record 8 hours on every workday.
	f.unavailable(startQuery(testPairProduct, "25gp"), "takes two participants")
	// A project cannot take days that passed before it started.
	f.setDay(9)
	raft := f.startCraft(startQuery(testPairProduct, "25gp", "assistants", other.String()))
	f.unavailable(workQuery(raft, 8, 8), "started on campaign day 9")
	// An assistant already busy that day blocks the shared workday.
	f.actor = other
	_, err := testPool.Exec(f.ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Coin Pouch','misc','common',1,'{"srd521_gold":25}')`, f.campaign, other)
	f.must(err)
	solo := f.startCraft(startQuery(testOneDayProduct, "25gp"))
	f.work(solo, 9)
	f.actor = mine
	f.unavailable(workQuery(raft, 9, 8), "Bren already recorded a workday on campaign day 9")
	f.setDay(11)
	f.work(raft, 10)
	f.work(raft, 11)
	if n := f.count(`SELECT count(*) FROM srd521_crafting_workdays WHERE project_id=$1 AND hours=8 AND character_id IN($2,$3)`, raft, f.actor, other); n != 4 || f.crafted(testPairProduct) != 1 {
		t.Fatalf("pair project: %d rows", n)
	}

	history := f.history()
	f.omits(history, "keepsake", f.pouch.String(), "2500", "15000", "holding", "price_cp", "cost_cp", "25 GP", "150 GP", "progress", "refund", `"gp"`)

	// An open project of a procedure that is no longer qualified takes no work.
	f.setPouch(`{"srd521_gold":25}`)
	left := f.startCraft(startQuery(testOneDayProduct, "25gp"))
	restore()
	f.setDay(12)
	f.unavailable(workQuery(left, 12, 8), "doesn’t work for this product")
	f.unavailable(startQuery(testOneDayProduct, "25gp"), "Only the products listed here")
}

// TestIntegrationCraftingRulings covers the saved GM rulings of #2114.
func TestIntegrationCraftingRulings(t *testing.T) {
	registerTestProcedure(t)
	f := newCoinFixture(t, fighterStats(t), `{"srd521_gold":300}`)
	body := func(actor uuid.UUID, product, kind, value string) string {
		return fmt.Sprintf(`{"actor_id":%q,"product":%q,"kind":%q,"value":%s}`, actor, product, kind, value)
	}
	refuse := func(router http.Handler, method, path, body string, code int, reason string) {
		t.Helper()
		before := f.snapshot()
		r := f.call(router, method, path, body)
		if r.Code != code || !strings.Contains(r.Body.String(), reason) {
			t.Fatalf("%s %s %s: want %d %q, got %d %s", method, path, body, code, reason, r.Code, r.Body)
		}
		if after := f.snapshot(); after != before {
			t.Fatalf("refused ruling wrote:\n%s\n%s", before, after)
		}
	}
	dayCount := body(f.actor, testFiveDayProduct, srd521.RulingDayCount, "3")
	// A non-GM actor, a foreign character and bad values.
	refuse(f.stranger, http.MethodPost, "/crafting/rulings", dayCount, http.StatusNotFound, "campaign not found")
	refuse(f.stranger, http.MethodGet, "/crafting/rulings", "", http.StatusNotFound, "campaign not found")
	if _, err := f.engine().RecordCraftRuling(f.ctx, f.campaign, uuid.New(), engine.CraftRulingDeclaration{ActorID: f.actor, Product: testFiveDayProduct, Kind: srd521.RulingDayCount, Value: []byte(`3`)}); err != engine.ErrRulingNotFound {
		t.Fatalf("non-GM engine ruling: %v", err)
	}
	refuse(f.router, http.MethodPost, "/crafting/rulings", body(uuid.New(), testFiveDayProduct, srd521.RulingDayCount, "3"), http.StatusNotFound, "character not found")
	refuse(f.router, http.MethodPost, "/crafting/rulings", body(f.actor, testFiveDayProduct, srd521.RulingDayCount, "2.5"), http.StatusUnprocessableEntity, "invalid value")
	refuse(f.router, http.MethodPost, "/crafting/rulings", body(f.actor, testFiveDayProduct, srd521.RulingExtraAssistants, "1"), http.StatusUnprocessableEntity, "takes no")
	refuse(f.router, http.MethodPost, "/crafting/rulings", body(f.actor, srd521.ShieldIdentity, srd521.RulingAssignedTool, `"`+srd521.SmithsToolsIdentity+`"`), http.StatusUnprocessableEntity, "No Craft entry lists the Shield")
	refuse(f.router, http.MethodPost, "/crafting/rulings", body(f.actor, srd521.HealingPotionIdentity, srd521.RulingMaterialAvailability, "true"), http.StatusUnprocessableEntity, "takes no")
	refuse(f.router, http.MethodPost, "/crafting/rulings", `{"actor_id":"`+f.actor.String()+`","product":"x","kind":"day-count","value":1,"gm_user_id":"x"}`, http.StatusUnprocessableEntity, "invalid ruling")

	ruling := f.craftRuling(testFiveDayProduct, srd521.RulingDayCount, "3")
	if ruling.GMUserID != testUserID || ruling.Disclosed || string(ruling.Value) != "3" || ruling.Status != "open" {
		t.Fatalf("ruling: %+v", ruling)
	}
	refuse(f.router, http.MethodPost, "/crafting/rulings", dayCount, http.StatusConflict, "already open")
	// An open ruling of a kind the descriptor does not rely on stays open.
	unused := f.craftRuling(testFiveDayProduct, srd521.RulingMaterialAvailability, "true")
	listed := func() []game.CraftRuling {
		t.Helper()
		r := f.call(f.router, http.MethodGet, "/crafting/rulings", "")
		var out []game.CraftRuling
		f.must(json.Unmarshal(r.Body.Bytes(), &out))
		return out
	}
	p := f.ready(startQuery(testFiveDayProduct, "150gp"))
	if options := strings.Join(p.Options, " "); !strings.Contains(options, "has not disclosed it") || strings.Contains(options, "3 workdays") {
		t.Fatalf("preview reveals the day count: %s", options)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, append([]string{"UPDATE srd521_crafting_rulings"}, craftStartStages...)...)
	f.confirm(request)
	project := f.craftProject(request.ActionID)

	// Reloaded, the saved ruling is unchanged and attached to the project.
	saved := listed()
	i := slices.IndexFunc(saved, func(r game.CraftRuling) bool { return r.ID == ruling.ID })
	if i < 0 || saved[i].Status != "used" || saved[i].ProjectID == nil || *saved[i].ProjectID != project || string(saved[i].Value) != "3" || saved[i].GMUserID != testUserID || saved[i].Kind != srd521.RulingDayCount || saved[i].Disclosed {
		t.Fatalf("reloaded rulings: %+v", saved)
	}
	if j := slices.IndexFunc(saved, func(r game.CraftRuling) bool { return r.ID == unused.ID }); j < 0 || saved[j].Status != "open" {
		t.Fatalf("unused ruling: %+v", saved)
	}
	sheet := f.sheet()
	if sheet.Crafting == nil || len(sheet.Crafting.Projects) != 1 || sheet.Crafting.Projects[0].RequiredDays != 0 || len(sheet.Crafting.Rulings) != 0 {
		t.Fatalf("sheet reveals the ruling: %+v", sheet.Crafting)
	}
	if options := strings.Join(f.ready(workQuery(project, 1, 8)).Options, " "); !strings.Contains(options, "has not disclosed it") || strings.Contains(options, "of 3") {
		t.Fatalf("workday preview reveals the day count: %s", options)
	}
	f.omits(f.history(), srd521.RulingDayCount, "3 workdays", testFiveDayProduct, ruling.ID.String(), srd521.RulingMaterialAvailability)
	refuse(f.router, http.MethodDelete, "/crafting/rulings/"+ruling.ID.String(), "", http.StatusConflict, "relied on")
	refuse(f.stranger, http.MethodPost, "/crafting/rulings/"+ruling.ID.String()+"/disclose", "{}", http.StatusNotFound, "campaign not found")
	refuse(f.router, http.MethodPost, "/crafting/rulings/"+uuid.NewString()+"/disclose", "{}", http.StatusNotFound, "ruling not found")

	if r := f.call(f.router, http.MethodPost, "/crafting/rulings/"+ruling.ID.String()+"/disclose", "{}"); r.Code != http.StatusOK {
		t.Fatalf("disclose: %d %s", r.Code, r.Body)
	}
	refuse(f.router, http.MethodPost, "/crafting/rulings/"+ruling.ID.String()+"/disclose", "{}", http.StatusConflict, "already disclosed")
	if history := f.history(); !strings.Contains(history, "GM ruling disclosed: for Mira's Fixture Idol, the project takes 3 workdays.") {
		t.Fatalf("disclosure: %s", history)
	}
	sheet = f.sheet()
	if sheet.Crafting.Projects[0].RequiredDays != 3 || len(sheet.Crafting.Rulings) != 1 {
		t.Fatalf("disclosed sheet: %+v", sheet.Crafting)
	}
	if r := f.call(f.router, http.MethodDelete, "/crafting/rulings/"+unused.ID.String(), ""); r.Code != http.StatusNoContent {
		t.Fatalf("withdraw: %d %s", r.Code, r.Body)
	}
	if left := listed(); len(left) != 1 {
		t.Fatalf("withdrawn ruling listed: %+v", left)
	}
	// Before its last workday, an undisclosed day count is not given away.
	f.craftRuling(testOneDayProduct, srd521.RulingDayCount, "1")
	hidden := f.startCraft(startQuery(testOneDayProduct, "25gp"))
	if options := strings.Join(f.ready(workQuery(hidden, 1, 8)).Options, " "); strings.Contains(options, "last workday") {
		t.Fatalf("preview reveals the day count: %s", options)
	}
}

// TestIntegrationPotionBrewing covers #2116.
func TestIntegrationPotionBrewing(t *testing.T) {
	f := newCoinFixture(t, craftStats(t, "Herbalism Kit"), `{"srd521_gold":24}`)
	brew := func(paid string, extra ...string) string {
		return startQuery(srd521.HealingPotionIdentity, paid, extra...)
	}
	f.unavailable(brew("25gp"), "does not carry Herbalism Kit")
	f.item("Alchemist's Supplies", "misc", `{"srd521_item":"srd-5.2.1:content/items/alchemists-supplies/variant/standard"}`, false, 1)
	f.unavailable(brew("25gp"), "does not carry Herbalism Kit")
	kit := f.item("Herbalism Kit", "misc", `{"srd521_item":"`+srd521.HerbalismKitIdentity+`"}`, false, 1)
	f.unavailable(brew("24gp"), "must equal the price")
	f.unavailable(brew("25gp"), "the holding has 24 GP")
	f.setPouch(`{"srd521_gold":60}`)
	// The sheet shows the newest character, so read it before adding others.
	if s := f.sheet().Crafting; s == nil || !slices.ContainsFunc(s.Options, func(o srd521.SheetCraftOption) bool {
		return o.Product == srd521.HealingPotionIdentity && o.Unavailable == "" && o.CostCP == 2500 && o.Days == 1
	}) {
		t.Fatalf("sheet options: %+v", s)
	}
	helper := f.crafter("Bren", "Herbalism Kit")
	f.unavailable(brew("25gp", "assistants", helper.String()), "takes no assistant")
	f.unavailable(startQuery("srd-5.2.1:content/items/potions-of-healing/variant/greater", "25gp"), "Only the products listed here")
	mine := f.actor
	f.actor = f.crafter("Cade", "Dice Set")
	f.unavailable(brew("25gp"), "does not carry Herbalism Kit")
	f.actor = mine

	// The trusted TUI path shares the sheet state, availability and reasons.
	state, err := f.engine().CraftState(f.ctx, f.campaign)
	f.must(err)
	if state != nil {
		t.Fatalf("the newest character has nothing to craft with: %+v", state)
	}
	for _, paid := range []string{"24gp", "25gp"} {
		coins, err := srd521.ParseCoins(paid)
		f.must(err)
		tui, err := f.engine().PreviewCraftAction(engine.WithActor(f.ctx, f.actor), f.campaign, game.ActionIntent{Kind: srd521.CraftStart, EntryID: srd521.HealingPotionIdentity, Coins: &srd521.CoinTender{Paid: coins}})
		f.must(err)
		web := f.preview(brew(paid))
		if tui.Available != web.Available || tui.Reason != web.Reason || tui.ExpectedRevision != web.ExpectedRevision || !slices.Equal(tui.Options, web.Options) {
			t.Fatalf("TUI and web differ:\n%+v\n%+v", tui, web)
		}
	}

	first := f.startCraft(brew("25gp"))
	// The kit and proficiency are revalidated at the workday.
	stale := f.craftReady(workQuery(first, 1, 8))
	_, err = testPool.Exec(f.ctx, `UPDATE items SET player_character_id=NULL WHERE id=$1`, kit)
	f.must(err)
	f.refused(stale, engine.ErrActionRefresh)
	f.unavailable(workQuery(first, 1, 8), "does not carry Herbalism Kit")
	_, err = testPool.Exec(f.ctx, `UPDATE items SET player_character_id=$2 WHERE id=$1`, kit, f.actor)
	f.must(err)
	_, err = testPool.Exec(f.ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_creation,tool}','"Dice Set"') WHERE id=$1`, f.actor)
	f.must(err)
	f.unavailable(workQuery(first, 1, 8), "no recorded proficiency with Herbalism Kit")
	_, err = testPool.Exec(f.ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_creation,tool}','"Herbalism Kit"') WHERE id=$1`, f.actor)
	f.must(err)

	f.work(first, 1)
	// A second project on a second day: 50 GP and two potions in all.
	second := f.startCraft(brew("25gp"))
	f.unavailable(workQuery(second, 1, 8), "already recorded a workday on campaign day 1")
	f.setDay(2)
	f.work(second, 2)
	f.unavailable(workQuery(second, 2, 8), "already complete")
	f.wantHolding(srd521.Coins{GP: 10})
	if f.crafted(srd521.HealingPotionIdentity) != 2 {
		t.Fatalf("potions: %d", f.crafted(srd521.HealingPotionIdentity))
	}
	// The brewed potion is the basic one the existing potion actions read.
	var potion uuid.UUID
	f.must(testPool.QueryRow(f.ctx, `SELECT item_id FROM srd521_crafting_projects WHERE id=$1`, first).Scan(&potion))
	if p := f.preview(coinQuery(srd521.ConsumableUse, potion.String())); !p.Available {
		t.Fatalf("brewed potion: %+v", p)
	}
	f.omits(f.history(), "2500", "25 GP", "holding", kit.String(), "Alchemist")
}

// TestIntegrationNonmagicalCrafting covers #2115.
func TestIntegrationNonmagicalCrafting(t *testing.T) {
	f := newCoinFixture(t, craftStats(t, "Woodcarver's Tools"), `{"srd521_gold":24,"srd521_pp":80}`)
	bow := func(paid string, extra ...string) string { return startQuery(srd521.LongbowIdentity, paid, extra...) }
	f.item("Woodcarver's Tools", "misc", `{"srd521_item":"`+srd521.WoodcarversToolIdentity+`"}`, false, 1)
	f.unavailable(bow("25gp"), "has not recorded that appropriate raw materials")
	f.craftRuling(srd521.LongbowIdentity, srd521.RulingMaterialAvailability, "true")
	f.unavailable(bow("24gp"), "must equal the price")
	f.unavailable(bow("25gp"), "the holding has 24 GP")
	f.setPouch(`{"srd521_gold":25,"srd521_pp":80}`)
	helper := f.crafter("Bren", "Woodcarver's Tools")
	novice := f.crafter("Cade", "Dice Set")
	f.unavailable(bow("25gp", "assistants", novice.String()), "Cade has no recorded proficiency")
	f.unavailable(bow("25gp", "assistants", helper.String()), "shared time is 2.5 days")
	f.unavailable(bow("25gp", "assistants", helper.String()+","+f.crafter("Dell", "Woodcarver's Tools").String()), "Normally only one other character can assist")
	f.unavailable(startQuery(srd521.PlateArmorIdentity, "75pp"), "does not carry Smith’s Tools")
	f.unavailable(startQuery(srd521.ShieldIdentity, "5gp"), "the GM would have to name a tool")
	f.unavailable(startQuery("srd-5.2.1:content/items/musket/variant/standard", "25pp"), "Only the products listed here")

	// The Longbow: 25 GP of raw material and 5 days, the item only on day 5.
	longbow := f.startCraft(bow("25gp"))
	f.setDay(9)
	for i, day := range []int{1, 2, 6, 7, 9} {
		if f.crafted(srd521.LongbowIdentity) != 0 {
			t.Fatalf("longbow before workday %d", i+1)
		}
		f.work(longbow, day)
	}
	if n := f.count(`SELECT count(*) FROM items WHERE campaign_id=$1 AND properties->>'srd521_item'=$2 AND item_type='weapon' AND name='Longbow' AND NOT equipped AND NOT properties ? 'srd521_id'`, f.campaign, srd521.LongbowIdentity); n != 1 {
		t.Fatalf("longbows: %d", n)
	}
	// The consumed ruling covers no second project.
	f.unavailable(bow("25gp"), "has not recorded that appropriate raw materials")

	// Plate Armor: 750 GP, 75 days with one proficient assistant, who needs no
	// second set of tools.
	_, err := testPool.Exec(f.ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_creation,tool}','"Smith''s Tools"') WHERE id IN($1,$2)`, f.actor, helper)
	f.must(err)
	f.item("Smith's Tools", "misc", `{"srd521_item":"`+srd521.SmithsToolsIdentity+`"}`, false, 1)
	f.craftRuling(srd521.PlateArmorIdentity, srd521.RulingMaterialAvailability, "true")
	if options := strings.Join(f.ready(startQuery(srd521.PlateArmorIdentity, "75pp")).Options, " "); !strings.Contains(options, "150 workdays") {
		t.Fatalf("alone: %s", options)
	}
	plate := f.startCraft(startQuery(srd521.PlateArmorIdentity, "75pp", "assistants", helper.String()))
	if n := f.count(`SELECT required_days FROM srd521_crafting_projects WHERE id=$1`, plate); n != 75 {
		t.Fatalf("assisted days: %d", n)
	}
	f.setDay(10)
	f.work(plate, 10)
	if n := f.count(`SELECT count(*) FROM srd521_crafting_workdays WHERE project_id=$1 AND day=10 AND hours=8`, plate); n != 2 {
		t.Fatalf("assisted workday rows: %d", n)
	}
	f.unavailable(workQuery(plate, 10, 8), "Bren and Mira already recorded a workday on campaign day 10")
}
