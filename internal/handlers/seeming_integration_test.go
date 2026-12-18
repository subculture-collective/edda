//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"git.subcult.tv/subculture-collective/edda/internal/auth"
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

func TestIntegrationSeemingAppearanceIndependentSaves(t *testing.T) {
	f := newSorcererTable(t, 13)
	f.entitleCasting([]string{srd521.SeemingSpell, srd521.FireBoltSpell}, nil)
	build, err := srd521.SupportedBuildForConcept("Human Cleric", "Acolyte")
	f.must(err)
	stats, err := build.Stats()
	f.must(err)
	observer := func(name string) uuid.UUID {
		var id uuid.UUID
		f.must(testPool.QueryRow(t.Context(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,status,abilities,current_location_id) VALUES($1,$2,$3,$4,10,10,1,'active','[]',$5)RETURNING id`, f.campaign, testUserID, name, stats, f.location()).Scan(&id))
		return id
	}
	first, second, third, watch, unruled := observer("Willing"), observer("Unwilling failed"), observer("Unwilling saved"), observer("Witness"), observer("Unruled")
	en := f.featureEngine()
	route := func(user uuid.UUID) http.Handler {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		c := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		a := &handlers.ActionHandlers{Queries: q, Engine: en, Logger: logger}
		h := &handlers.CharacterHandlers{Queries: q, Pool: testPool, Logger: logger}
		r := chi.NewRouter()
		r.Use(auth.NewNoOpMiddleware(user).Authenticate)
		r.Route("/campaigns/{id}", func(r chi.Router) {
			rr := c.CampaignRoutes(r)
			rr.Put("/character/seeming", handlers.AnyRulesWrite, a.SetSeemingRuling)
			rr.Get("/character/action-preview", h.PreviewAction)
			rr.Get("/action", a.GetActionReceipt)
			rr.Get("/character", h.GetCharacter)
		})
		return r
	}
	client, foreign := route(testUserID), route(uuid.New())
	call := func(r http.Handler, method, path, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body)))
		return w
	}

	facts := func(id uuid.UUID, distance int, visible, willing bool) {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, id, encodeJSON(t, map[string]any{"profile": "spell-target-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": f.location(), "hidden": false, "distance_feet": distance, "line_of_sight": visible, "cover": "none", "willing": willing}))
	}
	facts(first, 30, true, true)
	facts(second, 10, true, false)
	facts(third, 10, true, false)
	body := func(id uuid.UUID, name string, height int) srd521.SeemingRecipient {
		return srd521.SeemingRecipient{Recipient: id, Disguise: srd521.DisguiseRuling{Scene: f.location(), Actual: srd521.DisguiseBody{HeightInches: 66, Arrangement: "two-arms-two-legs"}, Apparent: srd521.DisguiseBody{HeightInches: height, Arrangement: "two-arms-two-legs"}, Appearance: name, Build: "same", Observers: []uuid.UUID{watch}, TouchObservers: []uuid.UUID{watch}}}
	}
	a, b, c := body(first, "Tall merchant", 78), body(second, "Short artisan", 54), body(third, "Masked figure", 66)
	gear := uuid.New()
	f.exec(`INSERT INTO items(id,campaign_id,player_character_id,name,item_type,rarity,equipped,quantity,properties) VALUES($1,$2,$3,'Dagger','weapon','common',false,1,'{"srd521_id":"dagger"}')`, gear, f.campaign, first)
	a.Disguise.Gear = []srd521.DisguiseGear{{Item: gear, Appearance: "Walking stick"}}

	d := srd521.SeemingRuling{Scene: f.location(), Recipients: []srd521.SeemingRecipient{a, b, c}}
	author := func(r http.Handler) *httptest.ResponseRecorder {
		return call(r, "PUT", "/character/seeming", encodeJSON(t, map[string]any{"actor_id": f.actor, "ruling": d}))
	}
	if author(foreign).Code < 400 {
		t.Fatal("foreign")
	}
	d.Recipients[0].Disguise.Apparent.HeightInches = 90
	if author(client).Code < 400 {
		t.Fatal("two feet")
	}
	d.Recipients[0] = a
	facts(first, 31, true, true)
	if author(client).Code < 400 {
		t.Fatal("31 feet")
	}
	facts(first, 30, false, true)
	if author(client).Code < 400 {
		t.Fatal("unseen")
	}
	facts(first, 30, true, true)
	d.Recipients[0].Disguise.Apparent.Arrangement = "quadruped"
	if author(client).Code < 400 {
		t.Fatal("limbs")
	}
	d.Recipients[0] = a
	if rec := author(client); rec.Code != 204 {
		t.Fatalf("author %d %s", rec.Code, rec.Body)
	}
	initial := castIntent(srd521.SeemingSpell, 5)
	for _, field := range []string{"verbal", "somatic"} {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2],'false') WHERE id=$1`, f.actor, field)
		if f.previewIntent(initial).Available {
			t.Fatalf("missing %s", field)
		}
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2],'true') WHERE id=$1`, f.actor, field)
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting','focus'],'false') WHERE id=$1`, f.actor)
	p := f.previewIntent(initial)
	if !p.Available || len(p.Targets) != 3 || p.MaxTargets < 3 {
		t.Fatalf("targets %+v", p)
	}
	req := f.request(p, uuid.Nil)
	req.TargetIDs = []uuid.UUID{first, second, third}
	// A repeated or unoffered target cannot cast or roll.
	badReq := req
	badReq.ActionID = uuid.New()
	badReq.TargetIDs = []uuid.UUID{first, first}
	f.faces.calls = 0
	if _, err := en.ConfirmAction(t.Context(), f.campaign, badReq); err == nil || f.faces.calls != 0 {
		t.Fatal("duplicate target accepted")
	}
	badReq.TargetIDs = []uuid.UUID{unruled}
	if _, err := en.ConfirmAction(t.Context(), f.campaign, badReq); err == nil || f.faces.calls != 0 {
		t.Fatal("unoffered target accepted")
	}
	facts(first, 31, true, true)
	if _, err := en.ConfirmAction(t.Context(), f.campaign, req); !errors.Is(err, engine.ErrActionRefresh) || f.faces.calls != 0 {
		t.Fatalf("stale target %v", err)
	}
	facts(first, 30, true, true)
	p = f.previewIntent(initial)
	req = f.request(p, uuid.Nil)
	req.TargetIDs = []uuid.UUID{first, second, third}
	f.rollsBack(req, []int{1, 20}, actionStages...)
	req, result := f.races(req, 1, 20)
	f.replays(req, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	if r.Seeming == nil || r.After != nil || r.SlotLevel != 5 || f.slotSpent(5) != 1 || r.Seeming.End-r.TimeAfter != 28800 || len(r.Seeming.Digests) != 2 || len(r.Seeming.Saves) != 2 || r.Seeming.Saves[0].Recipient != second || r.Seeming.Saves[0].Saved || r.Seeming.Saves[0].Dice[0].Face != 1 || r.Seeming.Saves[1].Recipient != third || !r.Seeming.Saves[1].Saved || r.Seeming.Saves[1].Dice[0].Face != 20 {
		t.Fatalf("cast %+v", r)
	}
	path := func(id uuid.UUID) string {
		return "/character/action-preview?actor_id=" + id.String() + "&kind=" + srd521.SeemingObserve
	}
	preview := func(id uuid.UUID) *game.ActionPreview {
		rec := call(client, "GET", path(id), "")
		if rec.Code != 200 {
			t.Fatalf("preview %d %s", rec.Code, rec.Body)
		}
		var p game.ActionPreview
		f.must(json.Unmarshal(rec.Body.Bytes(), &p))
		return &p
	}
	view := func(id uuid.UUID) string { return strings.Join(preview(id).Options, " ") }
	if p = preview(watch); p.Available || !strings.Contains(view(watch), "Walking stick") || !strings.Contains(view(watch), a.Disguise.Appearance) || !strings.Contains(view(watch), b.Disguise.Appearance) || strings.Contains(view(watch), c.Disguise.Appearance) || view(unruled) != "" {
		t.Fatalf("witness %s", view(watch))
	}
	term, err := en.PreviewMajorObservation(t.Context(), f.campaign, watch, srd521.SeemingObserve)
	if err != nil || term.Available || strings.Join(term.Options, " ") != view(watch) {
		t.Fatalf("terminal %+v %v", term, err)
	}
	if rec := call(foreign, "GET", path(watch), ""); rec.Code < 400 {
		t.Fatal("foreign observer")
	}
	var history string
	f.must(testPool.QueryRow(t.Context(), `SELECT COALESCE(jsonb_agg(to_jsonb(l))::text,'') FROM session_logs l WHERE campaign_id=$1`, f.campaign).Scan(&history))
	if strings.Contains(history, a.Disguise.Appearance) || strings.Contains(history, second.String()) || strings.Contains(history, "Charisma saving throw") {
		t.Fatal("private history")
	}
	var count int
	f.must(testPool.QueryRow(t.Context(), `SELECT count(*) FROM player_characters WHERE campaign_id=$1 AND stats ? 'srd521_seeming_marks'`, f.campaign).Scan(&count))
	if count != 2 {
		t.Fatal("affected count")
	}
	if n := f.number(`SELECT count(*) FROM items WHERE id=$1 AND player_character_id=$2 AND name='Dagger' AND quantity=1 AND NOT equipped`, gear, first); n != 1 {
		t.Fatal("real gear changed")
	}
	// A later higher-slot casting chooses ONLY the willing first creature.
	d.Recipients[0].Disguise.Appearance = "Richer merchant"
	if rec := author(client); rec.Code != 204 {
		t.Fatalf("second ruling %d %s", rec.Code, rec.Body)
	}
	next := f.request(f.cast(srd521.SeemingSpell, 6), uuid.Nil)
	next.TargetIDs = []uuid.UUID{first}
	later := receiptAs[srd521.CohortCastReceipt](t, f.roll(next))
	if later.Seeming == nil || len(later.Seeming.Digests) != 1 || len(later.Seeming.Saves) != 0 || later.Seeming.End-later.TimeAfter != 28800 || f.slotSpent(6) != 1 || !strings.Contains(view(watch), "Richer merchant") || strings.Contains(view(watch), "Tall merchant") || !strings.Contains(view(watch), "Short artisan") {
		t.Fatalf("one selected and latest %+v", later)
	}

	setClock := func(now int) {
		f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,$2,$3,$4,$5) ON CONFLICT(campaign_id) DO UPDATE SET day=EXCLUDED.day,hour=EXCLUDED.hour,minute=EXCLUDED.minute,second=EXCLUDED.second`, f.campaign, now/86400+1, now/3600%24, now/60%60, now%60)
	}
	setClock(later.Seeming.End - 1)
	if view(watch) == "" {
		t.Fatal("early expiry")
	}
	setClock(later.Seeming.End)
	if view(watch) != "" {
		t.Fatal("expired")
	}
}
