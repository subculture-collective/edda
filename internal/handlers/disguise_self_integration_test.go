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

func TestIntegrationDisguiseSelfBodyAndInspection(t *testing.T) {
	f := newSorcererTable(t, 13)
	f.entitleCasting([]string{srd521.DisguiseSelfSpell, srd521.FireBoltSpell}, nil)
	build, err := srd521.SupportedBuildForConcept("Human Cleric", "Acolyte")
	f.must(err)
	stats, err := build.Stats()
	f.must(err)
	observer := func(name string) uuid.UUID {
		var id uuid.UUID
		f.must(testPool.QueryRow(t.Context(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,status,abilities,current_location_id) VALUES($1,$2,$3,$4,10,10,1,'active','[]',$5)RETURNING id`, f.campaign, testUserID, name, stats, f.location()).Scan(&id))
		return id
	}
	first, second, unruled := observer("Study"), observer("Reach"), observer("Unruled")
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
			rr.Put("/character/disguise-self", handlers.AnyRulesWrite, a.SetDisguiseSelfRuling)
			rr.Put("/character/disguise-audience", handlers.AnyRulesWrite, a.SetDisguiseAudience)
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

	gear := uuid.New()
	f.exec(`INSERT INTO items(id,campaign_id,player_character_id,name,item_type,rarity,equipped,quantity,properties) VALUES($1,$2,$3,'Dagger','weapon','common',false,1,'{"srd521_id":"dagger"}')`, gear, f.campaign, f.actor)
	d := srd521.DisguiseRuling{Scene: f.location(), Actual: srd521.DisguiseBody{HeightInches: 66, Arrangement: "two-arms-two-legs"}, Apparent: srd521.DisguiseBody{HeightInches: 78, Arrangement: "two-arms-two-legs"}, Appearance: "A tall merchant in a high hat", Build: "heavier", Gear: []srd521.DisguiseGear{{Item: gear, Appearance: "A wooden cane"}}, Observers: []uuid.UUID{first, second}, TouchObservers: []uuid.UUID{second}}
	author := func(r http.Handler) *httptest.ResponseRecorder {
		return call(r, "PUT", "/character/disguise-self", encodeJSON(t, map[string]any{"actor_id": f.actor, "ruling": d}))
	}
	if author(foreign).Code < 400 {
		t.Fatal("foreign")
	}
	d.Apparent.HeightInches = 90
	if author(client).Code < 400 {
		t.Fatal("two feet")
	}
	d.Apparent.HeightInches = 78
	d.Apparent.Arrangement = "four-legs"
	if author(client).Code < 400 {
		t.Fatal("quadruped")
	}
	d.Apparent.Arrangement = d.Actual.Arrangement
	d.Gear[0].Item = uuid.New()
	if author(client).Code < 400 {
		t.Fatal("unknown gear")
	}
	d.Gear[0].Item = gear
	if rec := author(client); rec.Code != 204 {
		t.Fatalf("author %d %s", rec.Code, rec.Body)
	}
	cargo := uuid.New()
	// This exact canonical committed animal cargo relation is not on the caster.
	state := game.TransportState{Arrangement: &game.Arrangement{Cargo: []game.CargoEntry{{ItemID: gear, Name: "Dagger", Quantity: 1, Weight: srd521.WholePounds(1)}}, Total: srd521.WholePounds(1), LimitPounds: 420}}
	f.exec(`INSERT INTO srd521_transports(id,campaign_id,character_id,kind,identity,row_id,state)VALUES($1,$2,$3,'animal','Pack mule','mule',$4::jsonb)`, cargo, f.campaign, f.actor, encodeJSON(t, state))
	if author(client).Code < 400 {
		t.Fatal("stowed animal cargo admitted")
	}
	f.exec(`UPDATE srd521_transports SET state='{}'::jsonb WHERE id=$1`, cargo)

	initial := castIntent(srd521.DisguiseSelfSpell, 1)
	for _, field := range []string{"verbal", "somatic"} {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2],'false') WHERE id=$1`, f.actor, field)
		if f.previewIntent(initial).Available {
			t.Fatalf("missing %s", field)
		}
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2],'true') WHERE id=$1`, f.actor, field)
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting','focus'],'false') WHERE id=$1`, f.actor)
	var realBefore, realAfter string
	f.must(testPool.QueryRow(t.Context(), `SELECT jsonb_build_array(hp,max_hp,((stats->'srd521')-'casting'::text)#-'{features,slots_spent}'::text[])::text FROM player_characters WHERE id=$1`, f.actor).Scan(&realBefore))
	p := f.previewIntent(initial)
	req := f.request(p, f.actor)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	origin := receiptAs[srd521.CohortCastReceipt](t, result)
	f.must(testPool.QueryRow(t.Context(), `SELECT jsonb_build_array(hp,max_hp,((stats->'srd521')-'casting'::text)#-'{features,slots_spent}'::text[])::text FROM player_characters WHERE id=$1`, f.actor).Scan(&realAfter))
	if realBefore != realAfter {
		t.Fatalf("real stat/HP mutation before %s after %s", realBefore, realAfter)
	}
	if origin.DisguiseSelf == nil || origin.After != nil || origin.SlotsBefore-origin.SlotsAfter != 1 || f.slotSpent(1) != 1 || origin.Total != 0 {
		t.Fatalf("cast %+v", origin)
	}
	if n := f.number(`SELECT count(*) FROM items WHERE id=$1 AND player_character_id=$2 AND name='Dagger' AND quantity=1 AND NOT equipped`, gear, f.actor); n != 1 {
		t.Fatal("actual gear mutates")
	}
	path := func(id uuid.UUID, mode string) string {
		base := "/character/action-preview?actor_id=" + id.String()
		if mode == srd521.DisguiseStudy {
			return base + "&kind=ability-check&entry_id=" + mode
		}
		return base + "&kind=" + mode
	}
	preview := func(id uuid.UUID, mode string) *game.ActionPreview {
		rec := call(client, "GET", path(id, mode), "")
		if rec.Code != 200 {
			t.Fatalf("preview %d %s", rec.Code, rec.Body)
		}
		var p game.ActionPreview
		f.must(json.Unmarshal(rec.Body.Bytes(), &p))
		return &p
	}
	view := func(id uuid.UUID) string { return strings.Join(preview(id, srd521.DisguiseObserve).Options, " ") }
	if p = preview(first, srd521.DisguiseObserve); p.Available || !strings.Contains(view(first), d.Appearance) || !strings.Contains(view(first), "wooden cane") || view(unruled) != "" || preview(first, srd521.DisguiseTouch).Available {
		t.Fatal("body view")
	}
	if call(foreign, "GET", path(first, srd521.DisguiseObserve), "").Code < 400 {
		t.Fatal("foreign observation")
	}
	p = preview(first, srd521.DisguiseStudy)
	term, err := en.PreviewMajorObservation(t.Context(), f.campaign, first, srd521.DisguiseStudy)
	if err != nil || !term.Available || term.ExpectedRevision != p.ExpectedRevision {
		t.Fatalf("TUI %+v %v", term, err)
	}
	bad := receiptAs[srd521.MajorImageStudyReceipt](t, f.roll(f.request(p, uuid.Nil), 1))
	if bad.Discerned || bad.DC != nil {
		t.Fatalf("failed Study %+v", bad)
	}
	study := f.request(preview(first, srd521.DisguiseStudy), uuid.Nil)
	f.rollsBack(study, []int{20}, actionStages...)
	study, result = f.races(study, 20)
	f.replays(study, result)
	good := receiptAs[srd521.MajorImageStudyReceipt](t, result)
	if !good.Discerned || good.DC != nil || good.Cast != origin.DisguiseSelf.Cast || !strings.Contains(view(first), "discerned") || strings.Contains(view(second), "discerned") {
		t.Fatalf("Study %+v", good)
	}
	var dest uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO locations(campaign_id,name,location_type)VALUES($1,'Market','room')RETURNING id`, f.campaign).Scan(&dest))
	f.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, f.actor, dest)
	f.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, first, dest)
	f.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, second, dest)
	if view(first) != "" || view(second) != "" {
		t.Fatal("old scene audience reused")
	}
	audience := srd521.DisguiseAudience{Cast: origin.DisguiseSelf.Cast, Scene: dest, Observers: []uuid.UUID{first, second}, TouchObservers: []uuid.UUID{second}}
	authorize := func(r http.Handler) *httptest.ResponseRecorder {
		return call(r, "PUT", "/character/disguise-audience", encodeJSON(t, map[string]any{"actor_id": f.actor, "ruling": audience}))
	}
	if authorize(foreign).Code < 400 {
		t.Fatal("foreign audience")
	}
	audience.Cast = uuid.New()
	if authorize(client).Code < 400 {
		t.Fatal("wrong cast audience")
	}
	audience.Cast = origin.DisguiseSelf.Cast
	if rec := authorize(client); rec.Code != 204 {
		t.Fatalf("new scene audience %d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(view(first), "discerned") || !strings.Contains(view(second), d.Appearance) || f.slotSpent(1) != 1 {
		t.Fatal("body does not follow actor or lost old Study")
	}
	staleTouch := f.request(preview(second, srd521.DisguiseTouch), uuid.Nil)
	audience.Observers = nil
	audience.TouchObservers = nil
	if rec := authorize(client); rec.Code != 204 {
		t.Fatalf("revoke %d", rec.Code)
	}
	if view(second) != "" {
		t.Fatal("revoked audience")
	}
	f.faces.calls = 0
	if _, err := en.ConfirmAction(t.Context(), f.campaign, staleTouch); !errors.Is(err, engine.ErrActionRefresh) || f.faces.calls != 0 {
		t.Fatalf("revoked stale action %v", err)
	}
	audience.Observers = []uuid.UUID{first, second}
	audience.TouchObservers = []uuid.UUID{second}
	if rec := authorize(client); rec.Code != 204 {
		t.Fatalf("restore %d", rec.Code)
	}
	touch := f.request(preview(second, srd521.DisguiseTouch), uuid.Nil)
	f.rollsBack(touch, nil, actionStages...)
	touch, result = f.races(touch)
	f.replays(touch, result)
	tr := receiptAs[srd521.MajorImageTouchReceipt](t, result)
	if !tr.Discerned || tr.Cast != origin.DisguiseSelf.Cast || !strings.Contains(tr.OutcomeText, "not solid") || !strings.Contains(view(second), "discerned") {
		t.Fatalf("contact %+v", tr)
	}
	if rec := call(client, "GET", "/character", ""); strings.Contains(rec.Body.String(), d.Appearance) || strings.Contains(rec.Body.String(), srd521.DisguiseMarkKey) {
		t.Fatal("raw mark")
	}
	var history string
	f.must(testPool.QueryRow(t.Context(), `SELECT COALESCE(jsonb_agg(to_jsonb(l))::text,'') FROM session_logs l WHERE campaign_id=$1`, f.campaign).Scan(&history))
	if strings.Contains(history, d.Appearance) || strings.Contains(history, "not solid") {
		t.Fatal("private history leak")
	}
	setClock := func(now int) {
		f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,$2,$3,$4,$5) ON CONFLICT(campaign_id) DO UPDATE SET day=EXCLUDED.day,hour=EXCLUDED.hour,minute=EXCLUDED.minute,second=EXCLUDED.second`, f.campaign, now/86400+1, now/3600%24, now/60%60, now%60)
	}
	setClock(origin.DisguiseSelf.End - 1)
	if view(first) == "" {
		t.Fatal("early expiry")
	}
	setClock(origin.DisguiseSelf.End)
	if view(first) != "" {
		t.Fatal("late expiry")
	}
	d.Scene = dest
	if rec := author(client); rec.Code != 204 {
		t.Fatalf("new scene recast ruling %d %s", rec.Code, rec.Body)
	}
	again := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(srd521.DisguiseSelfSpell, 2), f.actor)))
	if again.DisguiseSelf.Cast == origin.DisguiseSelf.Cast || again.DisguiseSelf.End-again.TimeAfter != 3600 || again.SlotLevel != 2 || strings.Contains(view(first), "discerned") {
		t.Fatalf("recast %+v", again)
	}
	f.exec(`UPDATE items SET player_character_id=$2 WHERE id=$1`, gear, second)
	if strings.Contains(view(first), "wooden cane") {
		t.Fatal("not still carried")
	}
}
