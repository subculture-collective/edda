//go:build integration

package handlers_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationNativeAcolyteCraftsInk(t *testing.T) {
	testNativeAcolyteCraftsInk(t, false)
}

func TestIntegrationNativeCraftingRequiresUnpackedTool(t *testing.T) {
	testNativeAcolyteCraftsInk(t, true)
}

func testNativeAcolyteCraftsInk(t *testing.T, exerciseCustody bool) {
	t.Helper()
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	q := statedb.New(testPool)
	e, err := engine.New(testPool, nil, config.LLMConfig{})
	must(err)
	h := &handlers.ActionHandlers{Engine: e, Logger: log.Default()}
	ch := &handlers.CharacterHandlers{Pool: testPool, Queries: q, Logger: log.Default()}
	campaignRoutes := &handlers.CampaignHandlers{Queries: q, Logger: log.Default()}
	startup := handlers.NewStartupHandlers(&medicineStartupProvider{creationProvider{t: t}}, q, log.Default(), testPool)
	r := chi.NewRouter()
	const secret = "isolated-native-ink-crafting"
	r.Use(auth.NewJWTMiddleware(secret, q, nil).Authenticate)
	r.Post("/start", startup.BuildWorld)
	r.Route("/campaigns/{id}", func(r chi.Router) {
		g := campaignRoutes.CampaignRoutes(r)
		g.Get("/character/action-preview", ch.PreviewAction)
		g.Post("/economy/offers", handlers.AnyRulesWrite, h.OpenOffer)
		g.Post("/rulings/backpack-volume", handlers.AnyRulesWrite, h.DeclareBackpackVolume)
		g.Post("/crafting/rulings", handlers.AnyRulesWrite, h.RecordCraftRuling)
		g.Post("/action/confirm", handlers.AnyRulesWrite, h.ConfirmAction)
	})
	owner, err := auth.GenerateToken(testUserID, secret, time.Hour)
	must(err)
	stranger, err := q.CreateUser(ctx, t.Name()+"-outsider")
	must(err)
	foreign, err := auth.GenerateToken(dbutil.FromPgtype(stranger.ID), secret, time.Hour)
	must(err)
	call := func(method, path, raw, token string, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(raw))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if raw != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, rec.Code, status, rec.Body.String())
		}
		return rec
	}
	var created struct {
		Campaign struct{ ID uuid.UUID } `json:"campaign"`
	}
	draft := `{"name":"Native Ink Crafting","profile":{"genre":"fantasy","tone":"hopeful","themes":[]},"character_profile":{"name":"Mira","concept":"Human Cleric","background":"Acolyte"},"rules_version":"srd-5.2.1","rules_mode":"crunch"}`
	must(json.Unmarshal(call(http.MethodPost, "/start", draft, owner, 200).Body.Bytes(), &created))
	campaign := created.Campaign.ID
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, campaign) })
	pcs, err := q.GetPlayerCharacterByCampaign(ctx, dbutil.ToPgtype(campaign))
	must(err)
	if len(pcs) != 1 || pcs[0].Level != 1 || !pcs[0].CurrentLocationID.Valid {
		t.Fatalf("ordinary startup: %+v", pcs)
	}
	actor, location := dbutil.FromPgtype(pcs[0].ID), dbutil.FromPgtype(pcs[0].CurrentLocationID)
	prefix := "/campaigns/" + campaign.String()
	preview := func(query string) game.ActionPreview {
		t.Helper()
		var p game.ActionPreview
		raw := call(http.MethodGet, prefix+"/character/action-preview?actor_id="+actor.String()+"&"+query, "", owner, 200)
		must(json.Unmarshal(raw.Body.Bytes(), &p))
		return p
	}
	request := func(p game.ActionPreview) engine.PreparedAction {
		t.Helper()
		if !p.Available {
			t.Fatalf("unavailable: %+v", p)
		}
		return engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent}
	}
	confirm := func(action engine.PreparedAction) *httptest.ResponseRecorder {
		t.Helper()
		return call(http.MethodPost, prefix+"/action/confirm", encodeJSON(t, action), owner, 200)
	}
	// The ordinary native Cleric startup provides class package B funds. A named generic background row
	// is not a catalogue identity; obtain exact supplies through native trade.
	ink := startQuery(srd521.InkIdentity, "5gp")
	if p := preview(ink); p.Available {
		t.Fatalf("untagged starting tool enabled craft: %+v", p)
	}
	buy := func(product, paid string) uuid.UUID {
		t.Helper()
		var offer game.EconomyRecord
		body := encodeJSON(t, game.OfferFacts{LocationID: location, Direction: srd521.OfferSells, Identity: product})
		must(json.Unmarshal(call(http.MethodPost, prefix+"/economy/offers", body, owner, 200).Body.Bytes(), &offer))
		action := request(preview(coinQuery(srd521.TradeBuy, offer.ID.String(), "paid", paid)))
		confirm(action)
		var item uuid.UUID
		must(testPool.QueryRow(ctx, `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties#>>'{srd521_acquisition,receipt}'=$3 AND properties->>'srd521_item'=$4`, campaign, actor, action.ActionID.String(), product).Scan(&item))
		return item
	}
	tool := buy(srd521.CalligraphersSuppliesIdentity, "10gp")
	var bag uuid.UUID
	if exerciseCustody {
		bag = buy(srd521.BackpackIdentity, "2gp")
		body := encodeJSON(t, map[string]any{"actor_id": actor, "item_id": tool, "unit_volume_milli_cuft": 100})
		call(http.MethodPost, prefix+"/rulings/backpack-volume", body, owner, http.StatusNoContent)
	}
	pack := func(items ...uuid.UUID) {
		t.Helper()
		confirm(request(preview(backpackQuery(bag, items...))))
	}
	custodyRefusal := func(query string) {
		t.Helper()
		p := preview(query)
		if p.Available || p.ExpectedRevision != "" || !strings.Contains(p.Reason, "does not carry Calligrapher") {
			t.Fatalf("packed crafting tool wasn't refused: %+v", p)
		}
	}
	staleConfirm := func(action engine.PreparedAction) {
		t.Helper()
		call(http.MethodPost, prefix+"/action/confirm", encodeJSON(t, action), owner, http.StatusConflict)
	}
	if p := preview(ink); p.Available {
		t.Fatalf("unsigned materials enabled craft: %+v", p)
	}

	body := encodeJSON(t, engine.CraftRulingDeclaration{ActorID: actor, Product: srd521.InkIdentity, Kind: srd521.RulingMaterialAvailability, Value: json.RawMessage("true")})
	call(http.MethodPost, prefix+"/crafting/rulings", body, "", 401)
	call(http.MethodPost, prefix+"/crafting/rulings", body, foreign, 404)
	var ruling game.CraftRuling
	must(json.Unmarshal(call(http.MethodPost, prefix+"/crafting/rulings", body, owner, 200).Body.Bytes(), &ruling))
	if p := preview(startQuery(srd521.InkIdentity, "4gp")); p.Available {
		t.Fatalf("underpayment enabled craft: %+v", p)
	}
	start := request(preview(ink))
	if exerciseCustody {
		pack(tool)
		custodyRefusal(ink)
		staleConfirm(start)
		var untouched bool
		must(testPool.QueryRow(ctx, `SELECT status='open' AND project_id IS NULL FROM srd521_crafting_rulings WHERE id=$1`, ruling.ID).Scan(&untouched))
		var wrote bool
		must(testPool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM srd521_coin_receipts WHERE action_id=$1)`, start.ActionID).Scan(&wrote))
		if !untouched || wrote {
			t.Fatal("packed start consumed a ruling or charged for a project")
		}
		pack()
		start = request(preview(ink))
	}
	call(http.MethodPost, prefix+"/action/confirm", encodeJSON(t, start), "", 401)
	confirm(start)
	confirm(start)
	var project uuid.UUID
	var days, day int
	must(testPool.QueryRow(ctx, `SELECT p.id,p.required_days,p.started_day FROM srd521_crafting_projects p JOIN srd521_crafting_rulings r ON r.project_id=p.id WHERE p.campaign_id=$1 AND p.character_id=$2 AND p.product=$3 AND r.id=$4 AND r.status='used'`, campaign, actor, srd521.InkIdentity, ruling.ID).Scan(&project, &days, &day))
	if days != 1 || day < 1 {
		t.Fatalf("project: %d workdays, started day %d", days, day)
	}
	var n int
	must(testPool.QueryRow(ctx, `SELECT count(*) FROM srd521_coin_receipts WHERE campaign_id=$1 AND character_id=$2 AND action_id=$3 AND kind='craft-start' AND operands->>'price_cp'='500'`, campaign, actor, start.ActionID).Scan(&n))
	if n != 1 {
		t.Fatalf("start was not paid exactly once: %d", n)
	}
	countInk := func() int {
		t.Helper()
		var count int
		must(testPool.QueryRow(ctx, `SELECT count(*) FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties->>'srd521_item'=$3`, campaign, actor, srd521.InkIdentity).Scan(&count))
		return count
	}
	if countInk() != 0 {
		t.Fatal("Ink created before workday")
	}
	query := workQuery(project, day, 8)
	work := request(preview(query))
	if exerciseCustody {
		pack(tool)
		custodyRefusal(query)
		staleConfirm(work)
		must(testPool.QueryRow(ctx, `SELECT count(*) FROM srd521_crafting_workdays WHERE project_id=$1`, project).Scan(&n))
		if n != 0 || countInk() != 0 {
			t.Fatal("packed workday changed the project or created an item")
		}
		pack()
		work = request(preview(query))
	}
	confirm(work)
	confirm(work)
	must(testPool.QueryRow(ctx, `SELECT count(*) FROM srd521_crafting_workdays WHERE project_id=$1 AND character_id=$2 AND day=$3 AND hours=8 AND action_id=$4`, project, actor, day, work.ActionID).Scan(&n))
	if n != 1 || countInk() != 1 {
		t.Fatalf("workday and replay must yield one workday and one bottle: day rows=%d, bottles=%d", n, countInk())
	}
	must(testPool.QueryRow(ctx, `SELECT count(*) FROM items i JOIN srd521_crafting_projects p ON p.item_id=i.id WHERE p.id=$1 AND p.completion_action=$2 AND p.status='completed' AND i.player_character_id=$3 AND i.name='Ink' AND i.quantity=1 AND NOT i.equipped AND i.properties->>'srd521_item'=$4 AND i.properties#>>'{srd521_acquisition,crafting_receipt}'=$2::text AND i.properties#>>'{srd521_acquisition,project}'=$1::text`, project, work.ActionID, actor, srd521.InkIdentity).Scan(&n))
	if n != 1 {
		t.Fatal("missing exact native crafted item provenance")
	}
	if p := preview(ink); p.Available {
		t.Fatalf("spent material ruling made a second project available: %+v", p)
	}
}
