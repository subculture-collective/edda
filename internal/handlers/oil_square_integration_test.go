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

func oilSquareTicks(t *testing.T, r *engine.TurnResult) []srd521.OilSquareDamageReceipt {
	t.Helper()
	var payload struct {
		Ticks []srd521.OilSquareDamageReceipt `json:"oil_square_damage"`
	}
	if err := json.Unmarshal(r.AppliedToolCalls[0].Result, &payload); err != nil {
		t.Fatal(err)
	}
	return payload.Ticks
}
func TestIntegrationOilSquare(t *testing.T) {
	ctx := context.Background()
	f := newResourceTable(t, "fighter", 5, 13)
	f.openFoe()
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	oil := f.item("Oil", `{"srd521_id":"oil"}`, false)
	box := f.item("Tinderbox", `{"srd521_id":"tinderbox"}`, false)
	for _, id := range []uuid.UUID{oil, box} {
		f.exec(`UPDATE items SET rarity='common',quantity=1 WHERE id=$1`, id)
	}
	en := f.featureEngine()
	item := func(id uuid.UUID, suffix string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.ItemUse, EntryID: id.String() + suffix}
	}
	pour, ignite := item(oil, srd521.OilSquarePour), item(box, srd521.OilSquareIgnite)
	if f.previewIntent(pour).Available {
		t.Fatal("unruled pour")
	}
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	scene := func() *game.RulingScene {
		s, err := en.RulingScene(ctx, f.campaign, testUserID, f.actor)
		f.must(err)
		if s.OilSquareRevision == "" {
			t.Fatal("missing oil authority", s)
		}
		return s
	}
	decl := func(feet int, level, step bool, members ...uuid.UUID) game.OilSquareRuling {
		s := scene()
		if members == nil {
			members = []uuid.UUID{}
		}
		return game.OilSquareRuling{Actor: f.actor, Location: *s.Location, Revision: s.OilSquareRevision, Square: s.OilSquareID, Distance: &feet, Size: 5, Level: &level, Step: step, Members: members}
	}
	reject := func(d game.OilSquareRuling, owner uuid.UUID) {
		t.Helper()
		before := campaignSnapshot(t, f.campaign)
		if err := en.DeclareOilSquare(ctx, f.campaign, owner, d); err == nil {
			t.Fatal("accepted", d)
		}
		if campaignSnapshot(t, f.campaign) != before {
			t.Fatal("refusal wrote")
		}
	}
	reject(decl(6, true, false), testUserID)
	reject(decl(5, false, false), testUserID)
	reject(decl(5, true, false, f.target), uuid.New())
	reject(decl(5, true, false, uuid.New()), testUserID)
	d := decl(5, true, false, f.target)
	f.must(en.DeclareOilSquare(ctx, f.campaign, testUserID, d))
	reject(d, testUserID)
	// Forged source nonce has no authoritative receipt and cannot pour.
	var saved string
	f.must(testPool.QueryRow(ctx, `SELECT stats->'srd521_oil_square_ruling' FROM player_characters WHERE id=$1`, f.actor).Scan(&saved))
	var forged game.OilSquareRuling
	f.must(json.Unmarshal([]byte(saved), &forged))
	forged.RulingID = uuid.New()
	raw, err := json.Marshal(forged)
	f.must(err)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_oil_square_ruling}',$2::jsonb) WHERE id=$1`, f.actor, raw)
	if f.previewIntent(pour).Available {
		t.Fatal("forged receipt")
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_oil_square_ruling}',$2::jsonb) WHERE id=$1`, f.actor, saved)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(pour)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Utilize") || campaignSnapshot(t, f.campaign) != before {
		t.Fatal(p)
	}
	req := f.request(p, uuid.Nil)
	f.rollsBack(req, nil, [2]string{"items", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	winner, result := f.races(req)
	f.replays(winner, result)
	receipt := receiptAs[srd521.ItemReceipt](t, result)
	if receipt.OilSquare == nil || !receipt.OilSquare.Poured || receipt.OilSquare.Ignited || f.encounter().OilSquare == nil || f.encounter().OilSquare.Ignited || f.encounter().Budget.Action || !f.encounter().Budget.BonusAction {
		t.Fatal(receipt)
	}
	if f.previewIntent(ignite).Available {
		t.Fatal("ignition without refreshed current square")
	}
	f.must(en.DeclareOilSquare(ctx, f.campaign, testUserID, decl(5, true, false, f.target)))
	if f.previewIntent(item(oil, srd521.OilSquareIgnite)).Available {
		t.Fatal("Oil itself is not an ignition source")
	}
	p = f.previewIntent(ignite)
	if !p.Available {
		t.Fatal(p)
	}
	req = f.request(p, uuid.Nil)
	f.rollsBack(req, nil, [2]string{"session_logs", "INSERT"})
	result = f.roll(req)
	f.replays(req, result)
	receipt = receiptAs[srd521.ItemReceipt](t, result)
	if receipt.OilSquare == nil || !receipt.OilSquare.Ignited || receipt.OilSquare.EndsRound != 3 || f.encounter().Budget.BonusAction || !f.encounter().OilSquare.Ignited || len(oilSquareTicks(t, result)) != 0 {
		t.Fatal(receipt)
	}
	lit := f.clock()
	hp := f.hp()
	foeHP := func() int { return f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) }
	move := game.ActionIntent{Kind: combat.EncounterMove}
	if f.previewIntent(move).Available {
		t.Fatal("unruled actual move")
	}
	reject(decl(5, true, true, f.actor), testUserID)
	f.must(en.DeclareOilSquare(ctx, f.campaign, testUserID, decl(5, true, true, f.actor, f.target)))
	p = f.previewIntent(move)
	if !p.Available || p.Costs[0].Amount != 5 {
		t.Fatal(p)
	}
	req = f.request(p, uuid.Nil)
	f.rollsBack(req, nil, [2]string{"player_characters", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	winner, result = f.races(req)
	f.replays(winner, result)
	ticks := oilSquareTicks(t, result)
	if len(ticks) != 1 || ticks[0].Fire != 5 || ticks[0].Taken != 5 || ticks[0].Trigger != "enters" || f.hp() != hp-5 || f.encounter().Budget.Moved != 5 {
		t.Fatal(ticks)
	}
	// The same turn end has no second PC tick; the known stationary foe
	// ends its own actual turn in the square and takes exactly 5.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if f.hp() != hp-5 || foeHP() != 95 || f.encounter().Round != 2 || f.clock() != lit+6 {
		t.Fatal("first end turn", f.hp(), foeHP(), f.clock())
	}
	// Leave and reenter on round 2: actual step and exactly one new tick.
	f.must(en.DeclareOilSquare(ctx, f.campaign, testUserID, decl(5, true, true, f.target)))
	if len(oilSquareTicks(t, f.roll(f.request(f.previewIntent(move), uuid.Nil)))) != 0 {
		t.Fatal("leave damage")
	}
	f.must(en.DeclareOilSquare(ctx, f.campaign, testUserID, decl(5, true, true, f.actor, f.target)))
	if len(oilSquareTicks(t, f.roll(f.request(f.previewIntent(move), uuid.Nil)))) != 1 || f.hp() != hp-10 {
		t.Fatal("new turn entry")
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if f.hp() != hp-10 || foeHP() != 90 || f.encounter().Round != 3 || f.clock() != lit+12 || f.encounter().OilSquare == nil {
		t.Fatal("oil expired before end of correct turn", f.hp(), foeHP())
	}
	result = f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	ticks = oilSquareTicks(t, result)
	if len(ticks) != 1 || ticks[0].Trigger != "turn-end" || f.hp() != hp-15 || foeHP() != 90 || f.encounter().OilSquare != nil {
		t.Fatal("correct end expiry", ticks, f.hp(), foeHP())
	}
}

func TestIntegrationOilSquareHTTP(t *testing.T) {
	f := newResourceTable(t, "fighter", 1, 13)
	en := f.featureEngine()
	f.openFoe()
	oil := f.item("Oil", `{"srd521_id":"oil"}`, false)
	f.exec(`UPDATE items SET rarity='common',quantity=1 WHERE id=$1`, oil)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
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
			x.Post("/rulings/oil-square", handlers.AnyRulesWrite, a.DeclareOilSquare)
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
	feet, level := 5, true
	if s.OilSquareRevision == "" || len(s.OilSquareChoices) != 2 {
		t.Fatal(s)
	}
	d := game.OilSquareRuling{Actor: f.actor, Location: *s.Location, Revision: s.OilSquareRevision, Distance: &feet, Size: 5, Level: &level, Members: []uuid.UUID{f.target}}
	raw, err := json.Marshal(d)
	f.must(err)
	before := campaignSnapshot(t, f.campaign)
	call(router(uuid.New()), "POST", "/rulings/oil-square", string(raw), 404)
	call(owner, "POST", "/rulings/oil-square", strings.TrimSuffix(string(raw), "}")+`,"dc":2}`, 422)
	call(owner, "POST", "/rulings/oil-square", strings.Replace(string(raw), d.Revision, "stale", 1), 409)
	if campaignSnapshot(t, f.campaign) != before {
		t.Fatal("HTTP refusal wrote")
	}
	call(owner, "POST", "/rulings/oil-square", string(raw), 204)
	call(owner, "POST", "/rulings/oil-square", string(raw), 409)
	var p game.ActionPreview
	f.must(json.Unmarshal([]byte(call(owner, "GET", "/character/action-preview?actor_id="+f.actor.String()+"&kind=item-use&entry_id="+oil.String()+srd521.OilSquarePour, "", 200)), &p))
	if !p.Available {
		t.Fatal(p)
	}
	req := f.request(&p, uuid.Nil)
	raw, err = json.Marshal(req)
	f.must(err)
	f.faces.calls = 0
	first := call(owner, "POST", "/action/confirm", string(raw), 200)
	replay := call(owner, "POST", "/action/confirm", string(raw), 200)
	if f.faces.calls != 0 || first != replay || f.encounter().OilSquare == nil || f.encounter().OilSquare.Ignited {
		t.Fatal("Oil HTTP persistence/retry", first, replay)
	}
}

func TestIntegrationOilSquareRefusesPackedFlask(t *testing.T) {
	f := newResourceTable(t, "fighter", 5, 13)
	f.openFoe()
	bag := f.item("Backpack", bought(srd521.BackpackIdentity), false)
	packed := f.item("Oil", bought(srd521.OilSquareSource), false)
	loose := f.item("Oil", bought(srd521.OilSquareSource), false)
	f.exec(`UPDATE items SET rarity='common' WHERE id=$1 OR id=$2 OR id=$3`, bag, packed, loose)
	e := f.featureEngine()
	f.must(e.DeclareBackpackVolume(t.Context(), f.campaign, testUserID, f.actor, packed, 20))
	p := f.previewIntent(game.ActionIntent{Kind: srd521.BackpackStore, EntryID: bag.String(), Load: &game.LoadSelection{Items: []uuid.UUID{packed}}})
	if !p.Available {
		t.Fatal(p.Reason)
	}
	f.roll(f.request(p, uuid.Nil))
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	scene, err := e.RulingScene(t.Context(), f.campaign, testUserID, f.actor)
	f.must(err)
	feet, level := 5, true
	f.must(e.DeclareOilSquare(t.Context(), f.campaign, testUserID, game.OilSquareRuling{Actor: f.actor, Location: *scene.Location, Revision: scene.OilSquareRevision, Square: scene.OilSquareID, Distance: &feet, Size: 5, Level: &level, Members: []uuid.UUID{}}))
	before := campaignSnapshot(t, f.campaign)
	packedIntent := game.ActionIntent{Kind: srd521.ItemUse, EntryID: packed.String() + srd521.OilSquarePour}
	f.refused(packedIntent, "container")
	p = f.previewIntent(packedIntent)
	if _, err := e.ConfirmAction(t.Context(), f.campaign, engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent}); err == nil {
		t.Fatal("packed flask confirmed")
	}
	if campaignSnapshot(t, f.campaign) != before {
		t.Fatal("refused pour changed state")
	}
	p = f.previewIntent(game.ActionIntent{Kind: srd521.ItemUse, EntryID: loose.String() + srd521.OilSquarePour})
	if !p.Available {
		t.Fatal(p.Reason)
	}
	f.roll(f.request(p, uuid.Nil))
	if f.encounter().OilSquare == nil || f.number(`SELECT quantity FROM items WHERE id=$1`, packed) != 1 || f.number(`SELECT quantity FROM items WHERE id=$1`, loose) != 0 {
		t.Fatal("wrong flask spent or square missing")
	}
}
