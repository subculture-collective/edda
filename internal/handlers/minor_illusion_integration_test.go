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

func TestIntegrationMinorIllusionSoundStudy(t *testing.T) {
	f := newSorcererTable(t, 13)
	f.entitleCasting([]string{srd521.MinorIllusionSpell}, nil)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,verbal}','false') WHERE id=$1`, f.actor)
	build, err := srd521.SupportedBuildForConcept("Human Cleric", "Acolyte")
	f.must(err)
	stats, err := build.Stats()
	f.must(err)
	newObserver := func(name string) uuid.UUID {
		var id uuid.UUID
		f.must(testPool.QueryRow(t.Context(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,status,abilities,current_location_id)VALUES($1,$2,$3,$4,10,10,1,'active','[]',$5)RETURNING id`, f.campaign, testUserID, name, stats, f.location()).Scan(&id))
		return id
	}
	one, two, hidden := newObserver("First observer"), newObserver("Second observer"), newObserver("Unruled observer")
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
			rr.Put("/character/minor-illusion", handlers.AnyRulesWrite, a.SetMinorIllusionRuling)
			rr.Get("/character/action-preview", h.PreviewAction)
			rr.Get("/character", h.GetCharacter)
			rr.Get("/action", a.GetActionReceipt)
			rr.Post("/action/confirm", handlers.AnyRulesWrite, a.ConfirmAction)
		})
		return r
	}
	client, foreign := route(testUserID), route(uuid.New())
	call := func(r http.Handler, method, path, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body)))
		return w
	}
	n := 30
	yes := true
	d := srd521.MinorIllusionRuling{Scene: f.location(), Point: "Old archway", Sound: "Intermittent bronze bell", Volume: "loud", Distance: &n, ClearPath: &yes, Pattern: "discrete", Offsets: []int{0, 30, 59}, Observers: []uuid.UUID{one, two}}
	author := func(r http.Handler) *httptest.ResponseRecorder {
		return call(r, "PUT", "/character/minor-illusion", encodeJSON(t, map[string]any{"actor_id": f.actor, "ruling": d}))
	}
	if rec := author(foreign); rec.Code < 400 {
		t.Fatal("foreign sound author")
	}
	n = 31
	if rec := author(client); rec.Code < 400 {
		t.Fatal("range31")
	}
	n = 30
	yes = false
	if rec := author(client); rec.Code < 400 {
		t.Fatal("blocked path")
	}
	yes = true
	if rec := author(client); rec.Code != 204 {
		t.Fatalf("ruling %d %s", rec.Code, rec.Body)
	}
	initial := castIntent("minor-illusion:sound", 0)
	f.refused(castIntent("minor-illusion:image", 0), "matching GM-authored")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,somatic}','false')WHERE id=$1`, f.actor)
	f.refused(initial, "somatic")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,somatic}','true')WHERE id=$1`, f.actor)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,focus}','false')WHERE id=$1`, f.actor)
	f.refused(initial, "Material")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,focus}','true')WHERE id=$1`, f.actor)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(initial)
	if !p.Available || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("cast %+v", p)
	}
	req := f.request(p, f.actor)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	if r.MinorIllusion == nil || r.MinorIllusion.Cast != req.ActionID || r.MinorIllusion.End-r.TimeAfter != 60 || r.SlotsBefore != r.SlotsAfter || r.Total != 0 {
		t.Fatalf("cast receipt %+v", r)
	}
	start := r.TimeAfter
	setClock := func(now int) {
		f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,$2,$3,$4,$5) ON CONFLICT(campaign_id) DO UPDATE SET day=EXCLUDED.day,hour=EXCLUDED.hour,minute=EXCLUDED.minute,second=EXCLUDED.second`, f.campaign, now/86400+1, now/3600%24, now/60%60, now%60)
	}
	path := func(id uuid.UUID) string {
		return "/character/action-preview?actor_id=" + id.String() + "&kind=ability-check&entry_id=study-audible-sound"
	}
	preview := func(id uuid.UUID) *game.ActionPreview {
		rec := call(client, "GET", path(id), "")
		if rec.Code != 200 {
			t.Fatalf("observer preview %d %s", rec.Code, rec.Body)
		}
		var p game.ActionPreview
		f.must(json.Unmarshal(rec.Body.Bytes(), &p))
		return &p
	}
	if rec := call(foreign, "GET", path(one), ""); rec.Code < 400 || strings.Contains(rec.Body.String(), d.Sound) {
		t.Fatal("foreign observation")
	}
	if p := preview(hidden); p.Available || strings.Contains(strings.Join(p.Options, " "), d.Sound) {
		t.Fatal("unruled observation")
	}
	if p := preview(f.actor); p.Available {
		t.Fatal("caster as observer")
	}
	setClock(start + 1)
	if p := preview(one); p.Available {
		t.Fatal("invented sound between events")
	}
	setClock(start + 30)
	p = preview(one)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), d.Sound) || len(p.Costs) != 1 || p.Costs[0].ResourceID != "action" {
		t.Fatalf("study %+v", p)
	}
	term, err := en.PreviewMinorIllusionStudy(t.Context(), f.campaign, one)
	if err != nil || !term.Available || term.ExpectedRevision != p.ExpectedRevision {
		t.Fatalf("TUI %+v %v", term, err)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, []int{20}, actionStages...)
	bad := receiptAs[srd521.MinorIllusionStudyReceipt](t, f.roll(request, 1))
	if bad.Discerned || bad.DC != nil || bad.Skill != "investigation" {
		t.Fatalf("failed %+v", bad)
	}
	p = preview(one)
	request = f.request(p, uuid.Nil)
	request, result = f.races(request, 20)
	f.replays(request, result)
	good := receiptAs[srd521.MinorIllusionStudyReceipt](t, result)
	if !good.Discerned || good.Ability != "intelligence" || good.DC != nil || good.Cast != req.ActionID {
		t.Fatalf("Study %+v", good)
	}
	p = preview(one)
	if p.Available || !strings.Contains(strings.Join(p.Options, " "), "faintly") {
		t.Fatalf("one faint %+v", p)
	}
	p = preview(two)
	if !p.Available || strings.Contains(strings.Join(p.Options, " "), "faintly") {
		t.Fatalf("faint leaked to second %+v", p)
	}
	if rec := call(client, "GET", "/character", ""); strings.Contains(rec.Body.String(), d.Sound) || strings.Contains(rec.Body.String(), srd521.MinorIllusionMarkKey) {
		t.Fatal("raw mark escaped character")
	}
	if rec := call(foreign, "GET", "/action?action_id="+request.ActionID.String(), ""); rec.Code < 400 {
		t.Fatal("foreign Study receipt")
	}
	var history string
	f.must(testPool.QueryRow(t.Context(), `SELECT COALESCE(jsonb_agg(to_jsonb(l))::text,'') FROM session_logs l WHERE campaign_id=$1`, f.campaign).Scan(&history))
	if strings.Contains(history, d.Sound) || strings.Contains(history, "becomes faint") {
		t.Fatal("private sound escaped public history")
	}
	d.Pattern = "continuous"
	d.Offsets = nil
	d.Sound = "Whispered wind"
	d.Volume = "whisper"
	if rec := author(client); rec.Code != 204 {
		t.Fatalf("recast ruling %d %s", rec.Code, rec.Body)
	}
	old := f.request(preview(two), uuid.Nil)
	second := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast("minor-illusion:sound", 0), f.actor)))
	if second.MinorIllusion.Cast == req.ActionID {
		t.Fatal("same cast identity")
	}
	if _, err := en.ConfirmAction(t.Context(), f.campaign, old); err == nil {
		t.Fatal("old study after recast")
	}
	p = preview(one)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), d.Sound) || strings.Contains(strings.Join(p.Options, " "), "faintly") {
		t.Fatalf("recast %+v", p)
	}
	var otherScene uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO locations(campaign_id,name)VALUES($1,'Courtyard')RETURNING id`, f.campaign).Scan(&otherScene))
	f.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, f.actor, otherScene)
	if !preview(one).Available {
		t.Fatal("caster movement wrongly ended fixed point sound")
	}
	f.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, one, otherScene)
	if preview(one).Available {
		t.Fatal("observation moved across scene")
	}
	f.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, one, d.Scene)
	setClock(second.TimeAfter + 59)
	if !preview(one).Available {
		t.Fatal("expired early")
	}
	setClock(second.TimeAfter + 60)
	if preview(one).Available {
		t.Fatal("expired sound still audible")
	}
	// Different scene or deafened observer cannot Study.
	setClock(second.TimeAfter + 30)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}',$2::jsonb) WHERE id=$1`, one, encodeJSON(t, srd521.Conditions{Instances: []srd521.ConditionInstance{{ID: "deaf", Condition: srd521.ConditionDeafened, Source: srd521.BlindnessDeafnessSource}}}))
	if preview(one).Available {
		t.Fatal("Deafened heard sound")
	}
}

func TestIntegrationMinorIllusionImageContactAndStudy(t *testing.T) {
	f := newSorcererTable(t, 13)
	f.entitleCasting([]string{srd521.MinorIllusionSpell, srd521.FireBoltSpell}, nil)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,verbal}','false') WHERE id=$1`, f.actor)
	build, err := srd521.SupportedBuildForConcept("Human Cleric", "Acolyte")
	f.must(err)
	stats, err := build.Stats()
	f.must(err)
	observer := func(name string) uuid.UUID {
		var id uuid.UUID
		f.must(testPool.QueryRow(t.Context(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,status,abilities,current_location_id)VALUES($1,$2,$3,$4,10,10,1,'active','[]',$5)RETURNING id`, f.campaign, testUserID, name, stats, f.location()).Scan(&id))
		return id
	}
	touch, study, unruled := observer("Reachable observer"), observer("Visible distant observer"), observer("Unruled observer")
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
			rr.Put("/character/minor-illusion", handlers.AnyRulesWrite, a.SetMinorIllusionRuling)
			rr.Get("/character/action-preview", h.PreviewAction)
			rr.Post("/action/confirm", handlers.AnyRulesWrite, a.ConfirmAction)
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
	n := 30
	yes := true
	d := srd521.MinorIllusionRuling{Scene: f.location(), Point: "Private alcove", Distance: &n, ClearPath: &yes, Observers: []uuid.UUID{touch, study}, Image: &srd521.MinorIllusionImageRuling{Object: "chest", Dimensions: []int{5, 5, 5}, TouchObservers: []uuid.UUID{touch}}}
	author := func(r http.Handler) *httptest.ResponseRecorder {
		return call(r, "PUT", "/character/minor-illusion", encodeJSON(t, map[string]any{"actor_id": f.actor, "ruling": d}))
	}
	if rec := author(foreign); rec.Code < 400 {
		t.Fatal("foreign author")
	}
	for i := 0; i < 3; i++ {
		d.Image.Dimensions[i] = 6
		if rec := author(client); rec.Code < 400 {
			t.Fatalf("six-foot dimension %d", i)
		}
		d.Image.Dimensions[i] = 5
	}
	d.Image.Object = "wolf"
	if rec := author(client); rec.Code < 400 {
		t.Fatal("animated creature image")
	}
	d.Image.Object = "chest"
	d.Sound = "Roar"
	if rec := author(client); rec.Code < 400 {
		t.Fatal("sound and image combined")
	}
	d.Sound = ""
	d.Image.TouchObservers = append(d.Image.TouchObservers, unruled)
	if rec := author(client); rec.Code < 400 {
		t.Fatal("nonobserver contact authority")
	}
	d.Image.TouchObservers = []uuid.UUID{touch}
	if rec := author(client); rec.Code != 204 {
		t.Fatalf("image author %d %s", rec.Code, rec.Body)
	}
	f.refused(castIntent("minor-illusion:sound", 0), "matching GM-authored")
	items := f.number(`SELECT COUNT(*) FROM items WHERE campaign_id=$1`, f.campaign)
	npcs := f.number(`SELECT COUNT(*) FROM npcs WHERE campaign_id=$1`, f.campaign)
	hp := f.hp()
	p := f.cast("minor-illusion:image", 0)
	req := f.request(p, f.actor)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	cast := receiptAs[srd521.CohortCastReceipt](t, result)
	if cast.MinorIllusion == nil || cast.MinorIllusion.Cast != req.ActionID || cast.Total != 0 || cast.After != nil || cast.SlotsBefore != cast.SlotsAfter || f.hp() != hp || f.number(`SELECT COUNT(*) FROM items WHERE campaign_id=$1`, f.campaign) != items || f.number(`SELECT COUNT(*) FROM npcs WHERE campaign_id=$1`, f.campaign) != npcs {
		t.Fatalf("image created physical state %+v", cast)
	}
	path := func(id uuid.UUID, mode string) string {
		base := "/character/action-preview?actor_id=" + id.String()
		if mode == srd521.MinorIllusionTouch {
			return base + "&kind=" + mode
		}
		return base + "&kind=ability-check&entry_id=" + mode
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
	if preview(touch, srd521.MinorIllusionStudy).Available {
		t.Fatal("image produced sound")
	}
	if preview(unruled, srd521.MinorIllusionImageStudy).Available || preview(study, srd521.MinorIllusionTouch).Available || preview(f.actor, srd521.MinorIllusionTouch).Available {
		t.Fatal("invalid observer interaction")
	}
	if rec := call(foreign, "GET", path(touch, srd521.MinorIllusionTouch), ""); rec.Code < 400 {
		t.Fatal("foreign preview")
	}
	p = preview(touch, srd521.MinorIllusionTouch)
	terminal, err := en.PreviewMinorIllusionObject(t.Context(), f.campaign, touch, srd521.MinorIllusionTouch)
	if err != nil || !terminal.Available || terminal.ExpectedRevision != p.ExpectedRevision {
		t.Fatalf("terminal %+v %v", terminal, err)
	}
	if !p.Available || p.Modifier != nil || len(p.Costs) != 1 || p.Costs[0].ResourceID != "object-interaction" {
		t.Fatalf("physical interaction %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result = f.races(request)
	f.replays(request, result)
	contact := receiptAs[srd521.MinorIllusionInteractionReceipt](t, result)
	if !contact.Discerned || contact.Cast != req.ActionID || !strings.Contains(contact.OutcomeText, "passes through") {
		t.Fatalf("contact %+v", contact)
	}
	if rec := call(client, "GET", "/action?action_id="+request.ActionID.String(), ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "passes through") {
		t.Fatalf("actual private contact receipt %d %s", rec.Code, rec.Body)
	}
	if rec := call(foreign, "GET", "/action?action_id="+request.ActionID.String(), ""); rec.Code < 400 {
		t.Fatal("foreign contact receipt")
	}
	p = preview(touch, srd521.MinorIllusionImageStudy)
	if p.Available || !strings.Contains(strings.Join(p.Options, " "), "faintly") {
		t.Fatalf("contact faint %+v", p)
	}
	p = preview(study, srd521.MinorIllusionImageStudy)
	if !p.Available || strings.Contains(strings.Join(p.Options, " "), "faintly") {
		t.Fatalf("observer leaked %+v", p)
	}
	bad := receiptAs[srd521.MinorIllusionStudyReceipt](t, f.roll(f.request(p, uuid.Nil), 1))
	if bad.Discerned || bad.DC != nil {
		t.Fatalf("failed visual Study %+v", bad)
	}
	p = preview(study, srd521.MinorIllusionImageStudy)
	request = f.request(p, uuid.Nil)
	f.rollsBack(request, []int{20}, actionStages...)
	request, result = f.races(request, 20)
	f.replays(request, result)
	good := receiptAs[srd521.MinorIllusionStudyReceipt](t, result)
	if !good.Discerned || good.Skill != "investigation" || good.DC != nil || good.Cast != req.ActionID {
		t.Fatalf("visual Study %+v", good)
	}
	if p = preview(study, srd521.MinorIllusionImageStudy); p.Available || !strings.Contains(strings.Join(p.Options, " "), "faintly") {
		t.Fatalf("Study faint %+v", p)
	}
	var history string
	f.must(testPool.QueryRow(t.Context(), `SELECT COALESCE(jsonb_agg(to_jsonb(l))::text,'') FROM session_logs l WHERE campaign_id=$1`, f.campaign).Scan(&history))
	if strings.Contains(history, d.Point) || strings.Contains(history, "passes through") {
		t.Fatal("observer detail leaked to history")
	}
	// A fresh image is independent of the prior cast and its faint flags.
	d.Image.Object = "crate"
	if rec := author(client); rec.Code != 204 {
		t.Fatalf("recast image %d", rec.Code)
	}
	fresh := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast("minor-illusion:image", 0), f.actor)))
	if fresh.MinorIllusion.Cast == req.ActionID || !preview(touch, srd521.MinorIllusionImageStudy).Available {
		t.Fatal("old faint leaked to new image")
	}
	setClock := func(now int) {
		f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,$2,$3,$4,$5) ON CONFLICT(campaign_id) DO UPDATE SET day=EXCLUDED.day,hour=EXCLUDED.hour,minute=EXCLUDED.minute,second=EXCLUDED.second`, f.campaign, now/86400+1, now/3600%24, now/60%60, now%60)
	}
	setClock(fresh.TimeAfter + 59)
	if !preview(touch, srd521.MinorIllusionImageStudy).Available {
		t.Fatal("image ended before exact minute")
	}
	setClock(fresh.TimeAfter + 60)
	if preview(touch, srd521.MinorIllusionImageStudy).Available {
		t.Fatal("image outlived its minute")
	}
	// A new sound ends the prior image; another image ends that sound.
	image := d.Image
	d.Image = nil
	d.Sound = "Bell"
	d.Volume = "quiet"
	d.Pattern = "continuous"
	if rec := author(client); rec.Code != 204 {
		t.Fatalf("sound recast %d", rec.Code)
	}
	f.roll(f.request(f.cast("minor-illusion:sound", 0), f.actor))
	if preview(touch, srd521.MinorIllusionImageStudy).Available || !preview(touch, srd521.MinorIllusionStudy).Available {
		t.Fatal("cross-mode sound recast did not clear prior image")
	}
	d.Sound = ""
	d.Volume = ""
	d.Pattern = ""
	d.Image = image
	if rec := author(client); rec.Code != 204 {
		t.Fatalf("image recast %d", rec.Code)
	}
	f.roll(f.request(f.cast("minor-illusion:image", 0), f.actor))
	if !preview(touch, srd521.MinorIllusionImageStudy).Available || preview(touch, srd521.MinorIllusionStudy).Available {
		t.Fatal("cross-mode image recast did not clear prior sound")
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}',$2::jsonb) WHERE id=$1`, touch, encodeJSON(t, srd521.Conditions{Instances: []srd521.ConditionInstance{{ID: "blinded", Condition: srd521.ConditionBlinded, Source: srd521.BlindnessDeafnessSource}}}))
	if preview(touch, srd521.MinorIllusionImageStudy).Available {
		t.Fatal("Blinded saw image")
	}
	f.exec(`UPDATE player_characters SET stats=stats-'srd521_conditions' WHERE id=$1`, touch)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,verbal}','true') WHERE id=$1`, f.actor)
	_, casterPC, err := game.ReadActionSnapshot(t.Context(), testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	light, err := game.ReadCarriedIllumination(t.Context(), testPool, f.campaign, casterPC, f.clock(), false)
	if err != nil || light != nil {
		t.Fatalf("image created physical light %+v %v", light, err)
	}
	// Actual light and physical owner are not fed an object or cover grant.
	// A real foe still supports an ordinary attack with the image live.
	f.spellRuled(f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	attack := f.cast(srd521.FireBoltSpell, 0)
	before := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	f.roll(f.request(attack, f.target), 18, 18, 1, 1, 1)
	if f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) >= before {
		t.Fatal("image blocked actual damage")
	}
}
