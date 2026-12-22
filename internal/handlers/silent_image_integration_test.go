//go:build integration

package handlers_test

import (
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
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

func TestIntegrationSilentImageVisualMovementAndObserver(t *testing.T) {
	f := newSorcererTable(t, 13)
	f.entitleCasting([]string{srd521.SilentImageSpell, srd521.FireBoltSpell}, nil)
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
			rr.Put("/character/silent-image", handlers.AnyRulesWrite, a.SetSilentImageRuling)
			rr.Put("/character/silent-image-move", handlers.AnyRulesWrite, a.SetSilentImageMoveRuling)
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
	n := 60
	yes := true
	no := false
	d := srd521.MajorImageRuling{Spell: srd521.SilentImageSpell, Scene: f.location(), Point: "Known doorway", Distance: &n, ClearPath: &yes, Visible: &no, Kind: "creature", Dimensions: []int{15, 15, 15}, Appearance: "A silent walking figure", Observers: []uuid.UUID{first, second}, TouchObservers: []uuid.UUID{second}}
	author := func(r http.Handler) *httptest.ResponseRecorder {
		return call(r, "PUT", "/character/silent-image", encodeJSON(t, map[string]any{"actor_id": f.actor, "ruling": d}))
	}
	if rec := author(foreign); rec.Code < 400 {
		t.Fatal("foreign author")
	}
	n = 61
	if rec := author(client); rec.Code < 400 {
		t.Fatal("range61")
	}
	n = 60
	for i := range d.Dimensions {
		d.Dimensions[i] = 16
		if rec := author(client); rec.Code < 400 {
			t.Fatalf("16ft dimension %d", i)
		}
		d.Dimensions[i] = 15
	}
	d.Sound = "talking"
	if rec := author(client); rec.Code < 400 {
		t.Fatal("sound admitted")
	}
	d.Sound = ""
	d.Smell = "smoke"
	if rec := author(client); rec.Code < 400 {
		t.Fatal("smell admitted")
	}
	d.Smell = ""
	d.Temperature = "warm"
	if rec := author(client); rec.Code < 400 {
		t.Fatal("temperature admitted")
	}
	d.Temperature = ""
	d.Spell = ""
	if rec := author(client); rec.Code < 400 {
		t.Fatal("Major ruling through Silent route")
	}
	d.Spell = srd521.SilentImageSpell
	if rec := author(client); rec.Code != 204 {
		t.Fatalf("author %d %s", rec.Code, rec.Body)
	}
	initial := castIntent("silent-image", 1)
	for _, field := range []string{"verbal", "somatic", "focus"} {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2],'false') WHERE id=$1`, f.actor, field)
		if f.previewIntent(initial).Available {
			t.Fatalf("missing %s", field)
		}
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2],'true') WHERE id=$1`, f.actor, field)
	}
	p := f.previewIntent(initial)
	req := f.request(p, f.actor)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	origin := receiptAs[srd521.CohortCastReceipt](t, result)
	if origin.SilentImage == nil || origin.MajorImage != nil || origin.After.Spell != srd521.SilentImageSpell || origin.After.ExpiresAt-origin.After.StartedAt != 600 || origin.SlotsBefore-origin.SlotsAfter != 1 || f.slotSpent(1) != 1 || origin.Total != 0 {
		t.Fatalf("cast %+v", origin)
	}
	path := func(id uuid.UUID, mode string) string {
		base := "/character/action-preview?actor_id=" + id.String()
		if mode == srd521.SilentImageStudy {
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
	view := func(id uuid.UUID) string { return strings.Join(preview(id, srd521.SilentImageObserve).Options, " ") }
	if p = preview(first, srd521.SilentImageObserve); len(p.Options) != 1 || !strings.Contains(p.Options[0], d.Appearance) || p.Available || len(preview(first, srd521.MajorImageObserve).Options) != 0 {
		t.Fatal("visual-only/source separation")
	}
	if view(unruled) != "" || preview(first, srd521.SilentImageTouch).Available {
		t.Fatal("unauthorized observer or unreachable contact")
	}
	if rec := call(foreign, "GET", path(first, srd521.SilentImageObserve), ""); rec.Code < 400 {
		t.Fatal("foreign observer")
	}
	p = preview(first, srd521.SilentImageStudy)
	term, err := en.PreviewMajorObservation(t.Context(), f.campaign, first, srd521.SilentImageStudy)
	if err != nil || !term.Available || term.ExpectedRevision != p.ExpectedRevision {
		t.Fatalf("TUI %+v %v", term, err)
	}
	bad := receiptAs[srd521.MajorImageStudyReceipt](t, f.roll(f.request(p, uuid.Nil), 1))
	if bad.Discerned || bad.DC != nil {
		t.Fatalf("failed Study %+v", bad)
	}
	p = preview(first, srd521.SilentImageStudy)
	study := f.request(p, uuid.Nil)
	f.rollsBack(study, []int{20}, actionStages...)
	study, result = f.races(study, 20)
	f.replays(study, result)
	good := receiptAs[srd521.MajorImageStudyReceipt](t, result)
	if !good.Discerned || good.DC != nil || good.Cast != origin.SilentImage.Cast || !strings.Contains(view(first), "see through") || strings.Contains(view(second), "see through") || strings.Contains(view(first), "sound") {
		t.Fatalf("visual Study %+v", good)
	}
	oldDistance := 80
	dest := d
	dest.Point = "New arch"
	dest.Appearance = "The silent figure appears to walk"
	dest.ClearPath = &no
	move := srd521.MajorImageMoveRuling{Cast: origin.SilentImage.Cast, FromAction: origin.SilentImage.Cast, PriorPoint: d.Point, CurrentDistance: &oldDistance, Destination: dest}
	authorize := func(r http.Handler) *httptest.ResponseRecorder {
		return call(r, "PUT", "/character/silent-image-move", encodeJSON(t, map[string]any{"actor_id": f.actor, "ruling": move}))
	}
	n = 61
	if rec := authorize(client); rec.Code < 400 {
		t.Fatal("destination61")
	}
	n = 60
	if rec := authorize(client); rec.Code != 204 {
		t.Fatalf("known destination even old80 %d %s", rec.Code, rec.Body)
	}
	moveIntent := castIntent("silent-image:move-silent-image", 0)
	f.refused(castIntent("silent-image:move-silent-image", 1), "takes no slot")
	for _, field := range []string{"verbal", "somatic", "focus"} {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2],'false') WHERE id=$1`, f.actor, field)
	}
	p = f.previewIntent(moveIntent)
	if !p.Available || len(p.Costs) != 1 || p.Costs[0].ResourceID != "magic-action" {
		t.Fatalf("move %+v", p)
	}
	mr := f.request(p, f.actor)
	f.rollsBack(mr, nil, actionStages...)
	mr, result = f.races(mr)
	f.replays(mr, result)
	moved := receiptAs[srd521.CohortCastReceipt](t, result)
	if moved.SilentImage == nil || moved.SilentImage.Cast != origin.SilentImage.Cast || moved.SilentImage.Latest == nil || *moved.SilentImage.Latest != mr.ActionID || moved.SlotLevel != 0 || moved.SlotsBefore != moved.SlotsAfter || moved.After.ExpiresAt != origin.After.ExpiresAt || !strings.Contains(view(first), "New arch") || !strings.Contains(view(second), dest.Appearance) {
		t.Fatalf("moved %+v", moved)
	}
	f.refused(moveIntent, "current cast and point")
	p = preview(second, srd521.SilentImageTouch)
	touch := f.request(p, uuid.Nil)
	f.rollsBack(touch, nil, actionStages...)
	touch, result = f.races(touch)
	f.replays(touch, result)
	tr := receiptAs[srd521.MajorImageTouchReceipt](t, result)
	if !tr.Discerned || tr.Cast != origin.SilentImage.Cast || !strings.Contains(view(second), "see through") || strings.Contains(view(second), "temperature") {
		t.Fatalf("contact %+v", tr)
	}
	if rec := call(client, "GET", "/action?action_id="+touch.ActionID.String(), ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "passes through") {
		t.Fatalf("private contact %d %s", rec.Code, rec.Body)
	}
	if rec := call(client, "GET", "/character", ""); strings.Contains(rec.Body.String(), d.Appearance) || strings.Contains(rec.Body.String(), srd521.SilentImageMarkKey) {
		t.Fatal("raw private mark")
	}
	var history string
	f.must(testPool.QueryRow(t.Context(), `SELECT COALESCE(jsonb_agg(to_jsonb(l))::text,'') FROM session_logs l WHERE campaign_id=$1`, f.campaign).Scan(&history))
	if strings.Contains(history, d.Appearance) || strings.Contains(history, "passes through") {
		t.Fatal("private source leak")
	}
	setClock := func(now int) {
		f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,$2,$3,$4,$5) ON CONFLICT(campaign_id) DO UPDATE SET day=EXCLUDED.day,hour=EXCLUDED.hour,minute=EXCLUDED.minute,second=EXCLUDED.second`, f.campaign, now/86400+1, now/3600%24, now/60%60, now%60)
	}
	setClock(origin.After.StartedAt + 599)
	if view(first) == "" {
		t.Fatal("early expiry")
	}
	setClock(origin.After.StartedAt + 600)
	if view(first) != "" {
		t.Fatal("expired visible")
	}
	for _, field := range []string{"verbal", "somatic", "focus"} {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2],'true') WHERE id=$1`, f.actor, field)
	}
	again := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast("silent-image", 2), f.actor)))
	if again.SilentImage.Cast == origin.SilentImage.Cast || again.After.ExpiresAt-again.After.StartedAt != 600 || again.SlotLevel != 2 || strings.Contains(view(first), "see through") {
		t.Fatalf("higher slot no scaling/new source %+v", again)
	}
	_, casterPC, err := game.ReadActionSnapshot(t.Context(), testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	light, err := game.ReadCarriedIllumination(t.Context(), testPool, f.campaign, casterPC, f.clock(), false)
	if err != nil || light != nil {
		t.Fatal("image gave light")
	}
	f.spellRuled(f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	attack := f.cast(srd521.FireBoltSpell, 0)
	before := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	f.roll(f.request(attack, f.target), 18, 18, 1, 1, 1)
	if f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) >= before {
		t.Fatal("visual image blocked ordinary attack")
	}
	f.act(srd521.EndConcentration, "", uuid.Nil)
	if view(first) != "" {
		t.Fatal("dismissed Silent Image remained")
	}
}
