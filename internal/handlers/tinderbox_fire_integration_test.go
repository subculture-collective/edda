//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIntegrationTinderboxFire(t *testing.T) {
	ctx := context.Background()
	f := newResourceTable(t, "fighter", 5, 13)
	f.openFoe()
	f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,1,8,0,0) ON CONFLICT(campaign_id) DO UPDATE SET day=1,hour=8,minute=0,second=0`, f.campaign)
	cast := &circleEnv{t: t, campaign: f.campaign, location: f.location(), mira: f.actor, known: []uuid.UUID{f.target}}
	campfire := cast.object("Prepared campfire", 5, true, false)
	exposed := cast.object("Exposed ready fuel", 5, true, false)
	second := cast.object("Second exposed ready fuel", 5, true, false)
	far := cast.object("Distant fire", 6, true, false)
	attended := cast.object("Attended fuel", 5, true, true)
	for _, id := range []uuid.UUID{campfire, exposed, second, far, attended} {
		f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_object,magical}','false'::jsonb) WHERE id=$1`, id)
	}
	box := f.item("Tinderbox", `{"srd521_id":"tinderbox"}`, false)
	f.exec(`UPDATE items SET rarity='common',quantity=1 WHERE id=$1`, box)
	en := f.featureEngine()
	intent := game.ActionIntent{Kind: srd521.ItemUse, EntryID: box.String() + game.TinderboxFireSuffix}
	if f.previewIntent(intent).Available {
		t.Fatal("unruled fuel")
	}
	scene := func() *game.RulingScene {
		s, err := en.RulingScene(ctx, f.campaign, testUserID, f.actor)
		f.must(err)
		return s
	}
	decl := func(id uuid.UUID, fuel string) game.TinderboxFireRuling {
		s := scene()
		return game.TinderboxFireRuling{Actor: f.actor, Location: *s.Location, Revision: s.TinderboxFireRevision, Target: id, Fuel: fuel}
	}
	reject := func(d game.TinderboxFireRuling, owner uuid.UUID) {
		t.Helper()
		before := campaignSnapshot(t, f.campaign)
		if en.DeclareTinderboxFire(ctx, f.campaign, owner, d) == nil || campaignSnapshot(t, f.campaign) != before {
			t.Fatal("invalid declaration", d)
		}
	}
	if len(scene().TinderboxFireChoices) != 3 {
		t.Fatal(scene())
	}
	reject(decl(far, "exposed"), testUserID)
	reject(decl(attended, "exposed"), testUserID)
	reject(decl(campfire, "missing"), testUserID)
	reject(decl(campfire, "prepared-unexposed"), uuid.New())
	d := decl(campfire, "prepared-unexposed")
	f.must(en.DeclareTinderboxFire(ctx, f.campaign, testUserID, d))
	reject(d, testUserID)
	now, hp := f.clock(), f.hp()
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(intent)
	if !p.Available || len(p.Costs) != 1 || p.Costs[0].ResourceID != "seconds" || p.Costs[0].Amount != 60 || campaignSnapshot(t, f.campaign) != before {
		t.Fatal(p)
	}
	terminal, err := en.PreviewTinderboxFire(engine.WithActor(ctx, f.actor), f.campaign, box)
	f.must(err)
	if terminal.ExpectedRevision != p.ExpectedRevision {
		t.Fatal("different preview")
	}
	req := f.request(p, uuid.Nil)
	// No actual fuel marker or elapsed time if any persistence fails.
	f.rollsBack(req, nil, [2]string{"campaign_time", "UPDATE"}, [2]string{"npcs", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	winner, result := f.races(req)
	f.replays(winner, result)
	receipt := receiptAs[srd521.ItemReceipt](t, result)
	if receipt.TinderboxFire == nil || receipt.TinderboxFire.Seconds != 60 || receipt.Action != "one-minute" || f.clock() != now+60 || f.hp() != hp || !cast.isBurning(campfire) {
		t.Fatal(receipt, f.clock(), f.hp())
	}
	valid, err := game.ValidIgnitionSource(ctx, testPool, f.campaign, campfire, winner.ActionID)
	f.must(err)
	if !valid {
		t.Fatal("actual item ignition source unavailable")
	}
	valid, err = game.ValidIgnitionSource(ctx, testPool, f.campaign, exposed, winner.ActionID)
	f.must(err)
	if valid {
		t.Fatal("receipt qualified wrong target")
	}
	if f.previewIntent(intent).Available {
		t.Fatal("spent ruling re-ignited")
	}
	// The same minute-long source may not be resolved as an instant combat action.
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.must(en.DeclareTinderboxFire(ctx, f.campaign, testUserID, decl(second, "prepared-unexposed")))
	if p = f.previewIntent(intent); p.Available || !strings.Contains(p.Reason, "minute") {
		t.Fatal(p)
	}
	f.must(en.DeclareTinderboxFire(ctx, f.campaign, testUserID, decl(exposed, "exposed")))
	p = f.previewIntent(intent)
	if !p.Available || p.Costs[0].ResourceID != "bonus-action" {
		t.Fatal(p)
	}
	req = f.request(p, uuid.Nil)
	f.rollsBack(req, nil, [2]string{"npcs", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	result = f.roll(req)
	f.replays(req, result)
	receipt = receiptAs[srd521.ItemReceipt](t, result)
	if receipt.TinderboxFire == nil || receipt.TinderboxFire.Seconds != 0 || receipt.Action != "bonus" || f.encounter().Budget.BonusAction || !cast.isBurning(exposed) || f.hp() != hp || f.clock() != now+60 {
		t.Fatal(receipt)
	}
	valid, err = game.ValidIgnitionSource(ctx, testPool, f.campaign, exposed, req.ActionID)
	f.must(err)
	if !valid {
		t.Fatal("exposed actual source")
	}
	f.must(en.DeclareTinderboxFire(ctx, f.campaign, testUserID, decl(second, "exposed")))
	if p = f.previewIntent(intent); p.Available || !strings.Contains(p.Reason, "Bonus Action") {
		t.Fatal(p)
	}
	_, pc, err := game.ReadActionSnapshot(ctx, testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	c, _, err := game.ReadActionSnapshot(ctx, testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	burning, err := game.ReadBurningObjects(ctx, testPool, c, pc, false)
	f.must(err)
	if len(burning) != 2 {
		t.Fatal("existing burning owner did not read actual item ignition", burning)
	}
	var raw []byte
	f.must(testPool.QueryRow(ctx, `SELECT properties->'srd521_burning' FROM npcs WHERE id=$1`, exposed).Scan(&raw))
	var marker map[string]any
	f.must(json.Unmarshal(raw, &marker))
	if marker["cast_id"] != req.ActionID.String() {
		t.Fatal(marker)
	}
}

func TestIntegrationTinderboxFireHTTP(t *testing.T) {
	f := newResourceTable(t, "fighter", 1, 13)
	en := f.featureEngine()
	f.openFoe()
	box := f.item("Tinderbox", `{"srd521_id":"tinderbox"}`, false)
	f.exec(`UPDATE items SET rarity='common',quantity=1 WHERE id=$1`, box)
	cast := &circleEnv{t: t, campaign: f.campaign, location: f.location(), mira: f.actor, known: []uuid.UUID{f.target}}
	target := cast.object("Known campfire", 5, true, false)
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_object,magical}','false'::jsonb) WHERE id=$1`, target)
	q := statedb.New(testPool)
	logger := log.New(io.Discard)
	router := func(user uuid.UUID) http.Handler {
		r := chi.NewRouter()
		r.Use(auth.NewNoOpMiddleware(user).Authenticate)
		c := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		a := &handlers.ActionHandlers{Queries: q, Logger: logger, Engine: en}
		ch := &handlers.CharacterHandlers{Queries: q, Logger: logger, Pool: testPool}
		r.Route("/campaigns/{id}", func(r chi.Router) {
			x := c.CampaignRoutes(r)
			x.Get("/rulings/scene", a.RulingScene)
			x.Post("/rulings/tinderbox-fire", handlers.AnyRulesWrite, a.DeclareTinderboxFire)
			x.Get("/character/action-preview", ch.PreviewAction)
			x.Post("/action/confirm", handlers.AnyRulesWrite, a.ConfirmAction)
		})
		return r
	}
	call := func(r http.Handler, method, path, body string, want int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body)))
		if rec.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	owner := router(testUserID)
	var s game.RulingScene
	f.must(json.Unmarshal([]byte(call(owner, "GET", "/rulings/scene?actor_id="+f.actor.String(), "", 200)), &s))
	if s.TinderboxFireRevision == "" || len(s.TinderboxFireChoices) != 1 {
		t.Fatal(s)
	}
	d := game.TinderboxFireRuling{Actor: f.actor, Location: *s.Location, Revision: s.TinderboxFireRevision, Target: target, Fuel: "prepared-unexposed"}
	raw, err := json.Marshal(d)
	f.must(err)
	before := campaignSnapshot(t, f.campaign)
	call(router(uuid.New()), "POST", "/rulings/tinderbox-fire", string(raw), 404)
	call(owner, "POST", "/rulings/tinderbox-fire", strings.TrimSuffix(string(raw), "}")+`,"seconds":0}`, 422)
	call(owner, "POST", "/rulings/tinderbox-fire", strings.Replace(string(raw), d.Revision, "stale", 1), 409)
	if campaignSnapshot(t, f.campaign) != before {
		t.Fatal("refusal wrote")
	}
	call(owner, "POST", "/rulings/tinderbox-fire", string(raw), 204)
	call(owner, "POST", "/rulings/tinderbox-fire", string(raw), 409)
	var p game.ActionPreview
	f.must(json.Unmarshal([]byte(call(owner, "GET", "/character/action-preview?actor_id="+f.actor.String()+"&kind=item-use&entry_id="+box.String()+game.TinderboxFireSuffix, "", 200)), &p))
	if !p.Available || p.Costs[0].Amount != 60 {
		t.Fatal(p)
	}
	req := f.request(&p, uuid.Nil)
	raw, err = json.Marshal(req)
	f.must(err)
	now := f.clock()
	f.faces.calls = 0
	first := call(owner, "POST", "/action/confirm", string(raw), 200)
	replay := call(owner, "POST", "/action/confirm", string(raw), 200)
	if f.faces.calls != 0 || first != replay || !cast.isBurning(target) || f.clock() != now+60 {
		t.Fatal(first, replay)
	}
}
