//go:build integration

package handlers_test

import (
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

func TestIntegrationMajorImageInitialSensorySource(t *testing.T) {
	f := newSorcererTable(t, 13)
	f.entitleCasting([]string{srd521.MajorImageSpell, srd521.MinorIllusionSpell, srd521.InvisibilitySpell}, nil)
	build, err := srd521.SupportedBuildForConcept("Human Cleric", "Acolyte")
	f.must(err)
	stats, err := build.Stats()
	f.must(err)
	newObserver := func(name string) uuid.UUID {
		var id uuid.UUID
		f.must(testPool.QueryRow(t.Context(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,status,abilities,current_location_id) VALUES($1,$2,$3,$4,10,10,1,'active','[]',$5) RETURNING id`, f.campaign, testUserID, name, stats, f.location()).Scan(&id))
		return id
	}
	observer, unruled := newObserver("Authorized"), newObserver("Unruled")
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
			rr.Put("/character/major-image", handlers.AnyRulesWrite, a.SetMajorImageRuling)
			rr.Put("/character/minor-illusion", handlers.AnyRulesWrite, a.SetMinorIllusionRuling)
			rr.Get("/character/action-preview", h.PreviewAction)
			rr.Get("/character", h.GetCharacter)
			rr.Get("/action", a.GetActionReceipt)
		})
		return r
	}
	client, foreign := route(testUserID), route(uuid.New())
	call := func(r http.Handler, method, path, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body)))
		return w
	}
	n := 120
	yes := true
	visible := true
	d := srd521.MajorImageRuling{Scene: f.location(), Point: "Northern doorway", Distance: &n, ClearPath: &yes, Visible: &visible, Kind: "phenomenon", Dimensions: []int{20, 20, 20}, Appearance: "A bright-looking golden blaze", Sound: "The sound of crackling wood", Smell: "Cedar smoke", Temperature: "warm", Observers: []uuid.UUID{observer}}
	author := func(r http.Handler) *httptest.ResponseRecorder {
		return call(r, "PUT", "/character/major-image", encodeJSON(t, map[string]any{"actor_id": f.actor, "ruling": d}))
	}
	if rec := author(foreign); rec.Code < 400 {
		t.Fatal("foreign author")
	}
	n = 121
	if rec := author(client); rec.Code < 400 {
		t.Fatal("range121")
	}
	n = 120
	visible = false
	if rec := author(client); rec.Code < 400 {
		t.Fatal("unseen point")
	}
	visible = true
	yes = false
	if rec := author(client); rec.Code < 400 {
		t.Fatal("blocked path")
	}
	yes = true
	for i := range d.Dimensions {
		d.Dimensions[i] = 21
		if rec := author(client); rec.Code < 400 {
			t.Fatalf("21-foot dimension %d", i)
		}
		d.Dimensions[i] = 20
	}
	d.Temperature = "scorching damage"
	if rec := author(client); rec.Code < 400 {
		t.Fatal("harmful thermal declaration")
	}
	d.Temperature = "warm"
	if rec := author(client); rec.Code != 204 {
		t.Fatalf("author %d %s", rec.Code, rec.Body)
	}
	f.refused(castIntent("major-image", 2), "level 3 or higher slot")
	initial := castIntent("major-image", 3)
	for _, field := range []string{"verbal", "somatic", "focus"} {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2],'false')WHERE id=$1`, f.actor, field)
		p := f.previewIntent(initial)
		if p.Available {
			t.Fatalf("missing %s", field)
		}
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2],'true')WHERE id=$1`, f.actor, field)
	}
	blindState := encodeJSON(t, srd521.Conditions{Instances: []srd521.ConditionInstance{{ID: "blind", Condition: srd521.ConditionBlinded, Source: srd521.BlindnessDeafnessSource}}})
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}',$2::jsonb) WHERE id=$1`, f.actor, blindState)
	f.refused(initial, "point you can actually see")
	f.exec(`UPDATE player_characters SET stats=stats-'srd521_conditions' WHERE id=$1`, f.actor)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(initial)
	if !p.Available || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("prepare %+v", p)
	}
	countItems := f.number(`SELECT COUNT(*) FROM items WHERE campaign_id=$1`, f.campaign)
	countNPCs := f.number(`SELECT COUNT(*) FROM npcs WHERE campaign_id=$1`, f.campaign)
	hp := f.hp()
	req := f.request(p, f.actor)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	if r.MajorImage == nil || r.MajorImage.Cast != req.ActionID || r.After == nil || r.After.Spell != srd521.MajorImageSpell || r.After.ExpiresAt-r.After.StartedAt != 600 || r.SlotsBefore-r.SlotsAfter != 1 || r.Total != 0 || f.slotSpent(3) != 1 {
		t.Fatalf("cast %+v", r)
	}
	if f.hp() != hp || f.number(`SELECT COUNT(*) FROM items WHERE campaign_id=$1`, f.campaign) != countItems || f.number(`SELECT COUNT(*) FROM npcs WHERE campaign_id=$1`, f.campaign) != countNPCs {
		t.Fatal("physical state mutated")
	}
	_, pc, err := game.ReadActionSnapshot(t.Context(), testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	light, err := game.ReadCarriedIllumination(t.Context(), testPool, f.campaign, pc, f.clock(), false)
	if err != nil || light != nil {
		t.Fatalf("image created illumination %+v %v", light, err)
	}
	path := func(id uuid.UUID) string {
		return "/character/action-preview?actor_id=" + id.String() + "&kind=observe-scene-image"
	}
	view := func(id uuid.UUID) *game.ActionPreview {
		rec := call(client, "GET", path(id), "")
		if rec.Code != 200 {
			t.Fatalf("observer %d %s", rec.Code, rec.Body)
		}
		var p game.ActionPreview
		f.must(json.Unmarshal(rec.Body.Bytes(), &p))
		return &p
	}
	if rec := call(foreign, "GET", path(observer), ""); rec.Code < 400 || strings.Contains(rec.Body.String(), d.Appearance) {
		t.Fatal("foreign disclosure")
	}
	if p := view(unruled); len(p.Options) != 0 || p.Available {
		t.Fatal("unruled observer")
	}
	preRead := campaignSnapshot(t, f.campaign)
	seen := view(observer)
	term, err := en.PreviewMajorImageObservation(t.Context(), f.campaign, observer)
	if err != nil || seen.Available || term.Available || strings.Join(seen.Options, " ") != strings.Join(term.Options, " ") || campaignSnapshot(t, f.campaign) != preRead {
		t.Fatalf("inert parity %+v %+v %v", seen, term, err)
	}
	for _, text := range []string{d.Appearance, d.Sound, d.Smell, d.Temperature} {
		if !strings.Contains(strings.Join(seen.Options, " "), text) {
			t.Fatalf("missing %q %+v", text, seen)
		}
	}
	if strings.Contains(string(encodeJSON(t, seen)), f.actor.String()) || strings.Contains(strings.Join(seen.Options, " "), "illusion") {
		t.Fatal("unearned source identity")
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}',$2::jsonb) WHERE id=$1`, observer, blindState)
	seen = view(observer)
	if len(seen.Options) != 3 || strings.Contains(strings.Join(seen.Options, " "), d.Appearance) || !strings.Contains(strings.Join(seen.Options, " "), d.Sound) {
		t.Fatal("Blinded observer modalities")
	}
	f.exec(`UPDATE player_characters SET stats=stats-'srd521_conditions' WHERE id=$1`, observer)
	if rec := call(client, "GET", "/character", ""); strings.Contains(rec.Body.String(), d.Appearance) || strings.Contains(rec.Body.String(), srd521.MajorImageMarkKey) {
		t.Fatal("raw mark leaked")
	}
	var history string
	f.must(testPool.QueryRow(t.Context(), `SELECT COALESCE(jsonb_agg(to_jsonb(l))::text,'') FROM session_logs l WHERE campaign_id=$1`, f.campaign).Scan(&history))
	if strings.Contains(history, d.Appearance) || strings.Contains(history, d.Smell) {
		t.Fatal("public sensory leak")
	}
	// Non-concentration Minor Illusion does not replace Major Image.
	small := 30
	minor := srd521.MinorIllusionRuling{Scene: d.Scene, Point: "Bell", Sound: "Ring", Volume: "normal", Distance: &small, ClearPath: &yes, Pattern: "continuous", Observers: []uuid.UUID{observer}}
	rec := call(client, "PUT", "/character/minor-illusion", encodeJSON(t, map[string]any{"actor_id": f.actor, "ruling": minor}))
	if rec.Code != 204 {
		t.Fatalf("other source ruling %d %s", rec.Code, rec.Body)
	}
	f.roll(f.request(f.cast("minor-illusion:sound", 0), f.actor))
	if len(view(observer).Options) != 4 {
		t.Fatal("other cantrip replaced concentration")
	}
	setClock := func(now int) {
		f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,$2,$3,$4,$5) ON CONFLICT(campaign_id) DO UPDATE SET day=EXCLUDED.day,hour=EXCLUDED.hour,minute=EXCLUDED.minute,second=EXCLUDED.second`, f.campaign, now/86400+1, now/3600%24, now/60%60, now%60)
	}
	setClock(r.After.StartedAt + 599)
	if len(view(observer).Options) != 4 {
		t.Fatal("early expiry")
	}
	setClock(r.After.StartedAt + 600)
	if len(view(observer).Options) != 0 {
		t.Fatal("expired depiction")
	}
	f.roll(f.request(f.cast("major-image", 3), f.actor))
	if len(view(observer).Options) != 4 {
		t.Fatal("recast unavailable")
	}
	f.act(srd521.EndConcentration, "", uuid.Nil)
	if len(view(observer).Options) != 0 {
		t.Fatal("dismissed concentration still observed")
	}
	f.roll(f.request(f.cast("major-image", 3), f.actor))
	f.roll(f.request(f.cast(srd521.InvisibilitySpell, 2), f.actor))
	if len(view(observer).Options) != 0 {
		t.Fatal("replacement concentration still observed")
	}
}

func TestIntegrationMajorImageMovementAndDiscernment(t *testing.T) {
	f := newSorcererTable(t, 13)
	f.entitleCasting([]string{srd521.MajorImageSpell}, nil)
	build, err := srd521.SupportedBuildForConcept("Human Cleric", "Acolyte")
	f.must(err)
	stats, err := build.Stats()
	f.must(err)
	newObserver := func(name string) uuid.UUID {
		var id uuid.UUID
		f.must(testPool.QueryRow(t.Context(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,status,abilities,current_location_id) VALUES($1,$2,$3,$4,10,10,1,'active','[]',$5)RETURNING id`, f.campaign, testUserID, name, stats, f.location()).Scan(&id))
		return id
	}
	first, second, unruled := newObserver("Studying observer"), newObserver("Reach observer"), newObserver("Unruled observer")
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
			rr.Put("/character/major-image", handlers.AnyRulesWrite, a.SetMajorImageRuling)
			rr.Put("/character/major-image-move", handlers.AnyRulesWrite, a.SetMajorImageMoveRuling)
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
	n := 120
	yes := true
	d := srd521.MajorImageRuling{Scene: f.location(), Point: "Old doorway", Distance: &n, ClearPath: &yes, Visible: &yes, Kind: "creature", Dimensions: []int{6, 4, 3}, Appearance: "A robed figure standing still", Sound: "A quiet greeting", Smell: "Cedar", Temperature: "neutral", Observers: []uuid.UUID{first, second}, TouchObservers: []uuid.UUID{second}}
	author := func() *httptest.ResponseRecorder {
		return call(client, "PUT", "/character/major-image", encodeJSON(t, map[string]any{"actor_id": f.actor, "ruling": d}))
	}
	if rec := author(); rec.Code != 204 {
		t.Fatalf("initial %d %s", rec.Code, rec.Body)
	}
	origin := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast("major-image", 3), f.actor)))
	path := func(id uuid.UUID, mode string) string {
		base := "/character/action-preview?actor_id=" + id.String()
		if mode == srd521.MajorImageStudy {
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
	if preview(unruled, srd521.MajorImageStudy).Available || preview(first, srd521.MajorImageTouch).Available {
		t.Fatal("unruled observer or contact")
	}
	p := preview(first, srd521.MajorImageStudy)
	terminal, err := en.PreviewMajorObservation(t.Context(), f.campaign, first, srd521.MajorImageStudy)
	if err != nil || !terminal.Available || terminal.ExpectedRevision != p.ExpectedRevision {
		t.Fatalf("Study terminal %+v %v", terminal, err)
	}
	bad := receiptAs[srd521.MajorImageStudyReceipt](t, f.roll(f.request(p, uuid.Nil), 1))
	if bad.Discerned || bad.DC != nil {
		t.Fatalf("failed %+v", bad)
	}
	p = preview(first, srd521.MajorImageStudy)
	req := f.request(p, uuid.Nil)
	f.rollsBack(req, []int{20}, actionStages...)
	req, result := f.races(req, 20)
	f.replays(req, result)
	good := receiptAs[srd521.MajorImageStudyReceipt](t, result)
	if !good.Discerned || good.Cast != origin.MajorImage.Cast || good.DC != nil || good.Skill != "investigation" {
		t.Fatalf("Study %+v", good)
	}
	observed := func(id uuid.UUID) string { return strings.Join(preview(id, srd521.MajorImageObserve).Options, " ") }
	if view := observed(first); !strings.Contains(view, "see through") || !strings.Contains(view, "sound is faint") || !strings.Contains(view, "smell is faint") || !strings.Contains(view, "temperature is faint") {
		t.Fatalf("discerning view %s", view)
	}
	if view := observed(second); strings.Contains(view, "see through") || !strings.Contains(view, d.Appearance) {
		t.Fatalf("other observer %s", view)
	}
	// Current and destination range are independent; an effect can relocate
	// to a GM-known point that the caster cannot see, without affecting physics.
	oldDistance, newDistance := 120, 120
	no := false
	dest := d
	dest.Point = "New alcove"
	dest.Distance = &newDistance
	dest.Visible = &no
	dest.ClearPath = &no
	dest.Appearance = "The robed figure now walks and gestures"
	dest.Sound = "The figure says: Good evening"
	move := srd521.MajorImageMoveRuling{Cast: origin.MajorImage.Cast, FromAction: origin.MajorImage.Cast, PriorPoint: d.Point, CurrentDistance: &oldDistance, Destination: dest}
	authorize := func(r http.Handler) *httptest.ResponseRecorder {
		return call(r, "PUT", "/character/major-image-move", encodeJSON(t, map[string]any{"actor_id": f.actor, "ruling": move}))
	}
	if rec := authorize(foreign); rec.Code < 400 {
		t.Fatal("foreign move")
	}
	oldDistance = 121
	if rec := authorize(client); rec.Code < 400 {
		t.Fatal("old point out of range")
	}
	oldDistance = 120
	newDistance = 121
	if rec := authorize(client); rec.Code < 400 {
		t.Fatal("new point out of range")
	}
	newDistance = 120
	move.FromAction = uuid.New()
	if rec := authorize(client); rec.Code < 400 {
		t.Fatal("foreign cast revision")
	}
	move.FromAction = origin.MajorImage.Cast
	if rec := authorize(client); rec.Code != 204 {
		t.Fatalf("move ruling %d %s", rec.Code, rec.Body)
	}
	f.refused(castIntent("major-image:move-image", 3), "takes no slot")
	for _, field := range []string{"verbal", "somatic", "focus"} {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2],'false')WHERE id=$1`, f.actor, field)
	}
	p = f.cast("major-image:move-image", 0)
	if len(p.Costs) != 1 || p.Costs[0].ResourceID != "magic-action" {
		t.Fatalf("move cost %+v", p)
	}
	preMoveStudy := f.request(preview(second, srd521.MajorImageStudy), uuid.Nil)
	mr := f.request(p, f.actor)
	f.rollsBack(mr, nil, actionStages...)
	mr, result = f.races(mr)
	f.replays(mr, result)
	moved := receiptAs[srd521.CohortCastReceipt](t, result)
	if moved.MajorImage.Cast != origin.MajorImage.Cast || moved.MajorImage.Latest == nil || *moved.MajorImage.Latest != mr.ActionID || moved.SlotLevel != 0 || moved.SlotsBefore != moved.SlotsAfter || moved.After.ID != origin.After.ID || moved.After.ExpiresAt != origin.After.ExpiresAt {
		t.Fatalf("move %+v", moved)
	}
	f.refused(castIntent("major-image:move-image", 0), "current cast and point")
	if _, err := en.ConfirmAction(t.Context(), f.campaign, preMoveStudy); err == nil {
		t.Fatal("stale observer revision")
	}
	if view := observed(first); !strings.Contains(view, "see through") || !strings.Contains(view, move.Destination.Point) {
		t.Fatalf("discerning lost movement %s", view)
	}
	if view := observed(second); !strings.Contains(view, move.Destination.Sound) || !strings.Contains(view, move.Destination.Appearance) || strings.Contains(view, "see through") {
		t.Fatalf("new depiction %s", view)
	}
	p = preview(second, srd521.MajorImageTouch)
	if !p.Available || p.Modifier != nil || p.Costs[0].ResourceID != "object-interaction" {
		t.Fatalf("contact %+v", p)
	}
	req = f.request(p, uuid.Nil)
	f.rollsBack(req, nil, actionStages...)
	req, result = f.races(req)
	f.replays(req, result)
	touch := receiptAs[srd521.MajorImageTouchReceipt](t, result)
	if !touch.Discerned || touch.Cast != origin.MajorImage.Cast {
		t.Fatalf("touch %+v", touch)
	}
	if rec := call(client, "GET", "/action?action_id="+req.ActionID.String(), ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "passes through") {
		t.Fatalf("private contact %d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(observed(second), "see through") || len(preview(unruled, srd521.MajorImageObserve).Options) != 0 {
		t.Fatal("contact observer isolation")
	}
	// A second independently authored move keeps the original cast and both
	// observer receipts; old current action cannot be reused.
	move.FromAction = mr.ActionID
	move.PriorPoint = move.Destination.Point
	move.Destination.Point = "Third arch"
	move.Destination.Appearance = "The robed figure bows"
	move.Destination.Sound = "The figure says good night"
	if rec := authorize(client); rec.Code != 204 {
		t.Fatalf("second movement %d %s", rec.Code, rec.Body)
	}
	third := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast("major-image:move-image", 0), f.actor)))
	if third.MajorImage.Cast != origin.MajorImage.Cast || !strings.Contains(observed(first), "Third arch") || !strings.Contains(observed(second), "see through") {
		t.Fatal("latest move provenance or discernment")
	}
	// Time and original slot unchanged even after multiple source decisions.
	if f.slotSpent(3) != 1 || third.After.ExpiresAt != origin.After.ExpiresAt {
		t.Fatal("slot or duration changed")
	}
	f.act(srd521.EndConcentration, "", uuid.Nil)
	if len(preview(first, srd521.MajorImageObserve).Options) != 0 {
		t.Fatal("ended movement still visible")
	}
}
