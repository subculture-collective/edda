//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/auth"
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

func TestIntegrationTeleportCircleSigils(t *testing.T) {
	f := newSorcererTable(t, 9)
	f.entitleCasting([]string{srd521.TeleportCircleSpell}, nil)
	ctx := context.Background()
	en := f.featureEngine()
	loc := func(name string) uuid.UUID {
		var id uuid.UUID
		f.must(testPool.QueryRow(ctx, "INSERT INTO locations(campaign_id,name,location_type) VALUES($1,$2,'room') RETURNING id", f.campaign, name).Scan(&id))
		return id
	}
	a, b := loc("North Circle"), loc("South Circle")
	first := srd521.CircleSigil{Location: a, Sequence: "PRIVATE alpha", Permanent: true, Plane: "material"}
	second := srd521.CircleSigil{Location: b, Sequence: "PRIVATE beta", Permanent: true, Plane: "material"}
	third := srd521.CircleSigil{Location: f.location(), Sequence: "PRIVATE gamma", Permanent: true, Plane: "material"}
	cast := castIntent(srd521.TeleportCircleSpell, 5)
	study := castIntent(srd521.TeleportCircleSpell+":"+srd521.TeleportCircleStudy, 0)
	f.refused(cast, "which two circles your character learned")
	init := srd521.CircleRuling{Initial: []srd521.CircleSigil{first, second}, Observed: &third}
	set := func(r srd521.CircleRuling) error {
		return en.SetCircleTeleport(ctx, f.campaign, testUserID, f.actor, r)
	}
	bad := init
	bad.Initial = []srd521.CircleSigil{first}
	if set(bad) == nil {
		t.Fatal("one seed")
	}
	bad.Initial = []srd521.CircleSigil{first, first}
	if set(bad) == nil {
		t.Fatal("duplicate")
	}
	other := second
	other.Plane = "astral"
	bad.Initial = []srd521.CircleSigil{first, other}
	if set(bad) == nil {
		t.Fatal("wrong initial plane")
	}
	routerFor := func(user uuid.UUID) http.Handler {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		owner := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		action := &handlers.ActionHandlers{Engine: en, Queries: q, Logger: logger}
		character := &handlers.CharacterHandlers{Queries: q, Pool: testPool, Logger: logger}
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(user).Authenticate)
		router.Route("/campaigns/{id}", func(r chi.Router) {
			routes := owner.CampaignRoutes(r)
			routes.Put("/character/teleportation-circle", handlers.AnyRulesWrite, action.SetCircleTeleport)
			routes.Get("/character", character.GetCharacter)
			routes.Get("/action", action.GetActionReceipt)
		})
		return router
	}
	call := func(router http.Handler, method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body)))
		return rec
	}
	owner, foreign := routerFor(testUserID), routerFor(uuid.New())
	body, _ := json.Marshal(map[string]any{"actor_id": f.actor, "ruling": init})
	if rec := call(foreign, "PUT", "/character/teleportation-circle", string(body)); rec.Code < 400 {
		t.Fatal("foreign author")
	}
	if rec := call(owner, "PUT", "/character/teleportation-circle", string(body)); rec.Code != 204 {
		t.Fatalf("initial: %d %s", rec.Code, rec.Body)
	}
	if set(init) == nil {
		t.Fatal("repeat first grant")
	}
	if rec := call(owner, "GET", "/character", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "PRIVATE alpha") || !strings.Contains(rec.Body.String(), "PRIVATE beta") || strings.Contains(rec.Body.String(), "PRIVATE gamma") {
		t.Fatalf("knowledge: %d %s", rec.Code, rec.Body)
	}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(study)
	if !p.Available || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("inert study: %+v", p)
	}
	req := f.request(p, f.actor)
	f.rollsBack(req, nil, [2]string{"player_characters", "UPDATE"}, [2]string{"turn_attempts", "INSERT"})
	req, result := f.races(req)
	studied := receiptAs[srd521.CohortCastReceipt](t, result)
	if studied.TimeAfter-studied.TimeBefore != 60 || studied.SlotsAfter != studied.SlotsBefore || !strings.Contains(studied.Results[0].Outcome, "PRIVATE gamma") {
		t.Fatalf("study: %+v", studied)
	}
	replay, err := en.ConfirmAction(ctx, f.campaign, req)
	if err != nil || !sameTurnResult(result, replay) {
		t.Fatal("study replay")
	}
	if rec := call(owner, "GET", "/character", ""); !strings.Contains(rec.Body.String(), "PRIVATE gamma") {
		t.Fatal("not learned")
	}
	f.must(set(srd521.CircleRuling{Observed: &third}))
	f.refused(study, "new permanent sigil")
	p1 := srd521.CirclePlacement{Scene: f.location(), Plane: "material", Distance: 10, Radius: 5, Ground: true, Destination: a}
	authorize := func(p srd521.CirclePlacement) { f.must(set(srd521.CircleRuling{Placement: &p})) }
	wrong := p1
	wrong.Destination = loc("unknown circle")
	authorize(wrong)
	f.refused(cast, "known permanent")
	wrong = p1
	wrong.Plane = "astral"
	authorize(wrong)
	f.refused(cast, "same plane")
	wrong = p1
	wrong.Distance = 11
	authorize(wrong)
	f.refused(cast, "placement")
	wrong = p1
	wrong.Radius = 6
	authorize(wrong)
	f.refused(cast, "placement")
	wrong = p1
	wrong.Ground = false
	authorize(wrong)
	f.refused(cast, "placement")
	authorize(p1)
	item := func(gp int) uuid.UUID {
		var id uuid.UUID
		f.must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties)VALUES($1,$2,'rare ink','misc','common',1,jsonb_build_object('srd521_id','rare-inks','value_gp',$3::int)) RETURNING id`, f.campaign, f.actor, gp).Scan(&id))
		return id
	}
	item(49)
	f.refused(cast, "50+ GP")
	ink := item(50)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting','verbal'], 'false') WHERE id=$1`, f.actor)
	f.refused(cast, "verbal component")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting','verbal'], 'true') WHERE id=$1`, f.actor)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting','somatic'], 'false') WHERE id=$1`, f.actor)
	f.refused(cast, "free hand to reach its Material component")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting','somatic'], 'true') WHERE id=$1`, f.actor)
	p = f.previewIntent(cast)
	if !p.Available {
		t.Fatalf("VM and available material hand: %+v", p)
	}
	req = f.request(p, f.actor)
	p1.Destination = b
	authorize(p1)
	if _, err := en.ConfirmAction(ctx, f.campaign, req); err == nil {
		t.Fatal("stale selection")
	}
	req = f.request(f.previewIntent(cast), f.actor)
	f.rollsBack(req, nil, [2]string{"player_characters", "UPDATE"}, [2]string{"items", "UPDATE"}, [2]string{"turn_attempts", "INSERT"})
	req, result = f.races(req)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if receipt.TimeAfter-receipt.TimeBefore != 60 || receipt.SlotsAfter != receipt.SlotsBefore-1 || f.number("SELECT quantity FROM items WHERE id=$1", ink) != 0 {
		t.Fatalf("cast and ink: %+v", receipt)
	}
	var raw []byte
	f.must(testPool.QueryRow(ctx, "SELECT stats FROM player_characters WHERE id=$1", f.actor).Scan(&raw))
	s, ok := game.ReadCircleState(raw)
	if !ok || s.Portal == nil || s.Portal.Cast != req.ActionID || s.Portal.Scene != f.location() || s.Portal.Destination != b || s.Portal.Ends-s.Portal.At != 6 {
		t.Fatalf("portal: %+v", s)
	}
	replay, err = en.ConfirmAction(ctx, f.campaign, req)
	if err != nil || !sameTurnResult(result, replay) {
		t.Fatal("cast replay")
	}
	var history string
	f.must(testPool.QueryRow(ctx, `SELECT COALESCE(string_agg(llm_response||COALESCE(tool_calls::text,''),' '),'') FROM session_logs WHERE campaign_id=$1`, f.campaign).Scan(&history))
	if strings.Contains(history, "PRIVATE") || strings.Contains(history, b.String()) {
		t.Fatal("private sigil/destination history")
	}
}
