//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationWholeScenePrecipitation(t *testing.T) {
	ctx := context.Background()
	e := newRangerEnv(t, "Known whole-scene heavy precipitation", "produce-flame", "enhance-ability")
	caster := newCircleEnv(t, "Ignition caster template")
	var id uuid.UUID
	e.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id)SELECT $2,user_id,'Object caster',stats,hp,max_hp,experience,level,status,abilities,$3 FROM player_characters WHERE id=$1 RETURNING id`, caster.mira, e.campaign, e.location).Scan(&id))
	cast := *caster
	cast.campaign = e.campaign
	cast.location = e.location
	cast.mira = id
	cast.bram = e.bram
	open := cast.object("Exposed crate", 5, true, false)
	sheltered := cast.object("Covered crate", 5, true, false)
	unlit := cast.object("Unclassified crate", 5, true, false)
	for _, obj := range []uuid.UUID{open, sheltered, unlit} {
		e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_object,actor_ids}',$2::jsonb) WHERE id=$1`, obj, e.encode([]uuid.UUID{id, e.mira}))
	}
	cast.dice.face = 8
	cast.cast(srd521.FireBoltSpell, 0, open)
	cast.cast(srd521.FireBoltSpell, 0, sheltered)
	e.setClock(1000)
	e.cast("produce-flame", 0, e.mira)
	flame := func() string {
		return e.scalar(`SELECT stats#>>'{srd521,casting,spell_cohort,flame,cast_id}' FROM player_characters WHERE id=$1`, e.mira)
	}
	magical := flame()
	if magical == "" {
		t.Fatal("no actual magical flame")
	}
	en := e.engine()
	scene := func() *game.RulingScene {
		s, err := en.RulingScene(ctx, e.campaign, testUserID, e.mira)
		e.must(err)
		return s
	}
	yes := true
	declare := func(mode string, obj uuid.UUID) game.WeatherDeclaration {
		s := scene()
		d := game.WeatherDeclaration{Actor: e.mira, Location: e.location, Revision: s.WeatherRevision, Mode: mode, Object: obj}
		if obj == uuid.Nil {
			d.WholeScene = &yes
		}
		return d
	}
	refuse := func(d game.WeatherDeclaration) {
		t.Helper()
		before := campaignSnapshot(t, e.campaign)
		if _, err := en.DeclareWeather(ctx, e.campaign, testUserID, d); err == nil {
			t.Fatal("unexpected ruling success", d)
		}
		if campaignSnapshot(t, e.campaign) != before {
			t.Fatal("refusal mutated state")
		}
	}
	save := func(d game.WeatherDeclaration) {
		t.Helper()
		_, err := en.DeclareWeather(ctx, e.campaign, testUserID, d)
		e.must(err)
		refuse(d)
	}
	baseline := e.sheetOf(e.mira).PassivePerception.Value.Value
	if s := scene(); len(s.WeatherFlames) != 2 || s.WeatherRevision == "" || s.RainReady {
		t.Fatalf("initial scene %+v", s)
	}
	d := declare("open", open)
	if _, err := en.DeclareWeather(ctx, e.campaign, uuid.New(), d); err == nil {
		t.Fatal("foreign accepted")
	}
	refuse(declare("open", unlit))
	refuse(declare(srd521.HeavyRain, uuid.Nil))
	restore := rejectWrite(t, "session_logs", "INSERT")
	refuse(d)
	restore()
	save(d)
	save(declare("protected", sheltered))
	if !scene().RainReady {
		t.Fatal("classified flames not ready")
	}
	snow := declare(srd521.HeavySnow, uuid.Nil)
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := en.DeclareWeather(ctx, e.campaign, testUserID, snow)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("snow race success %d", success)
	}
	if !e.isBurning(open) || !e.isBurning(sheltered) || flame() != magical {
		t.Fatal("snow altered fire")
	}
	if got := e.sheetOf(e.mira).PassivePerception.Value.Value; got != baseline-5 {
		t.Fatalf("passive %d vs %d", got, baseline)
	}
	check := func(actor uuid.UUID, ability, skill, mode string, n int) {
		t.Helper()
		r := e.checkOf(actor, srd521.AbilityCheck, ability, skill)
		if r.Mode != mode || len(r.Dice) != n {
			t.Fatalf("check %s: %+v", skill, r)
		}
		if skill == "perception" && mode == "disadvantage" && !slices.Contains(r.SourceIDs, srd521.PrecipitationSource) {
			t.Fatal("weather source missing", r)
		}
	}
	check(e.mira, "wisdom", "perception", "disadvantage", 2)
	check(e.bram, "wisdom", "perception", "disadvantage", 2)
	check(e.mira, "wisdom", "survival", "ordinary", 1)
	e.cast("enhance-ability:wisdom", 2, e.mira)
	check(e.mira, "wisdom", "perception", "ordinary", 1)
	if got := e.sheetOf(e.mira).PassivePerception.Value.Value; got != baseline {
		t.Fatalf("cancellation passive %d vs %d", got, baseline)
	}
	rain := declare(srd521.HeavyRain, uuid.Nil)
	restore = rejectWrite(t, "session_logs", "INSERT")
	refuse(rain)
	restore()
	save(rain)
	if e.isBurning(open) || !e.isBurning(sheltered) || flame() != magical {
		t.Fatal("rain failed exact flame scope")
	}
	cast.cast(srd521.FireBoltSpell, 0, open)
	if e.isBurning(open) {
		t.Fatal("actual open ignition persisted under rain")
	}
	p := cast.prepare(cast.spell(srd521.FireBoltSpell, 0))
	if slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == unlit }) {
		t.Fatal("unknown flame ignition exposed")
	}
	save(declare(srd521.ClearPrecipitation, uuid.Nil))
	check(e.mira, "wisdom", "perception", "advantage", 2)
	cast.cast(srd521.FireBoltSpell, 0, open)
	if !e.isBurning(open) {
		t.Fatal("cleared weather still doused open flame")
	}
}

func TestIntegrationPrecipitationForestChecks(t *testing.T) {
	ctx := context.Background()
	for _, purpose := range []string{"search-known-trail", "navigation"} {
		t.Run(purpose, func(t *testing.T) {
			f := newResourceTable(t, "fighter", 1, 13)
			from := f.location()
			dest := uuid.New()
			f.exec(`INSERT INTO locations(id,campaign_id,name,player_known) VALUES($1,$2,'Forest',true)`, dest, f.campaign)
			f.exec(`INSERT INTO location_connections(campaign_id,from_location_id,to_location_id) VALUES($1,$2,$3)`, f.campaign, from, dest)
			en := f.featureEngine()
			facts := []byte(`{"profile":"travel-route-v1","distance_feet":5280,"terrain":"forest","good_road":false,"forest_check":"` + purpose + `"}`)
			_, err := en.DeclareRoute(ctx, f.campaign, testUserID, from, dest, facts)
			f.must(err)
			intent := game.ActionIntent{Kind: srd521.TravelHour, EntryID: srd521.PaceNormal}
			stale := f.request(f.previewIntent(intent), dest)
			s, err := en.RulingScene(ctx, f.campaign, testUserID, f.actor)
			f.must(err)
			yes := true
			_, err = en.DeclareWeather(ctx, f.campaign, testUserID, game.WeatherDeclaration{Actor: f.actor, Location: from, Revision: s.WeatherRevision, Mode: srd521.HeavyRain, WholeScene: &yes})
			f.must(err)
			if _, err = en.ConfirmAction(ctx, f.campaign, stale); err == nil {
				t.Fatal("stale weather travel accepted")
			}
			p := f.previewIntent(intent)
			req := f.request(p, dest)
			var faces []int
			if purpose == "search-known-trail" {
				faces = []int{20, 14}
			} else {
				faces = []int{14}
			}
			winner, result := f.races(req, faces...)
			f.replays(winner, result)
			r := receiptAs[srd521.TravelReceipt](t, result)
			if r.Check == nil || len(r.Check.Dice) != len(faces) {
				t.Fatalf("actual route check %+v", r.Check)
			}
			if purpose == "search-known-trail" && (r.Check.Mode != "disadvantage" || !slices.Contains(r.Check.SourceIDs, srd521.PrecipitationSource)) {
				t.Fatalf("perception weather source %+v", r.Check)
			}
			if purpose == "navigation" && r.Check.Mode != "ordinary" {
				t.Fatalf("weather spilled into survival %+v", r.Check)
			}
		})
	}
}

func TestIntegrationPrecipitationSight(t *testing.T) {
	ctx := context.Background()
	f := newSpatialFixture(t)
	f.senses(`{"darkvision_feet":60}`)
	f.facts(`"distance_feet":30,"line_of_sight":true,"cover":"none","light":"bright","obscurement":"none"`)
	before := f.sight(f.target)
	if !before.Available || strings.Contains(before.Options[0], "Disadvantage") {
		t.Fatalf("pre-weather %+v", before)
	}
	en := f.engine()
	s, err := en.RulingScene(ctx, f.campaign, testUserID, f.actor)
	f.must(err)
	yes := true
	_, err = en.DeclareWeather(ctx, f.campaign, testUserID, game.WeatherDeclaration{Actor: f.actor, Location: *s.Location, Revision: s.WeatherRevision, Mode: srd521.HeavySnow, WholeScene: &yes})
	f.must(err)
	if _, err = en.ConfirmAction(ctx, f.campaign, engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: before.ExpectedRevision, Intent: before.Intent}); err == nil {
		t.Fatal("stale sight preview")
	}
	p := f.sight(f.target)
	if !p.Available || !strings.Contains(p.Options[0], "Disadvantage") {
		t.Fatalf("weather sight %+v", p)
	}
	f.dice.d20 = []int{4, 15}
	req, result := f.confirm(p)
	r := receiptAs[srd521.CheckReceipt](t, result)
	if r.Mode != "disadvantage" || len(r.Dice) != 2 {
		t.Fatal("actual sight check", r)
	}
	_, err = en.ConfirmAction(ctx, f.campaign, req)
	f.must(err)
	if f.dice.calls != 2 {
		t.Fatal("sight replay rerolled")
	}
	f.facts(`"distance_feet":10,"line_of_sight":true,"cover":"none","light":"bright","obscurement":"heavy"`)
	if p = f.sight(f.target); p.Available {
		t.Fatal("weather overwrote actual heavy obscurement")
	}
}

func TestIntegrationPrecipitationHTTP(t *testing.T) {
	f, obj, hidden, _ := burningTable(t)
	en := f.featureEngine()
	queries := statedb.New(testPool)
	logger := log.New(io.Discard)
	router := func(user uuid.UUID) http.Handler {
		r := chi.NewRouter()
		r.Use(auth.NewNoOpMiddleware(user).Authenticate)
		owner := &handlers.CampaignHandlers{Queries: queries, Logger: logger}
		a := &handlers.ActionHandlers{Queries: queries, Logger: logger, Engine: en}
		r.Route("/campaigns/{id}", func(r chi.Router) {
			x := owner.CampaignRoutes(r)
			x.Get("/rulings/scene", a.RulingScene)
			x.Post("/rulings/weather", handlers.AnyRulesWrite, a.DeclareWeather)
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
	scene := func() *game.RulingScene {
		var s game.RulingScene
		b := call(owner, "GET", "/rulings/scene?actor_id="+f.actor.String(), "", 200)
		if strings.Contains(b, hidden.String()) || strings.Contains(b, "Hidden fire") || strings.Contains(b, "origin_cast") {
			t.Fatal("private flame source disclosed", b)
		}
		f.must(json.Unmarshal([]byte(b), &s))
		return &s
	}
	s := scene()
	if len(s.WeatherFlames) != 1 || s.RainReady {
		t.Fatal("unresolved hidden flames were admitted", s)
	}
	d := game.WeatherDeclaration{Actor: f.actor, Location: *s.Location, Revision: s.WeatherRevision, Object: obj, Mode: "open"}
	raw, err := json.Marshal(d)
	f.must(err)
	before := campaignSnapshot(t, f.campaign)
	call(router(uuid.New()), "POST", "/rulings/weather", string(raw), 404)
	call(owner, "POST", "/rulings/weather", strings.TrimSuffix(string(raw), "}")+`,"roll":10}`, 422)
	call(owner, "POST", "/rulings/weather", strings.Replace(string(raw), d.Revision, "stale", 1), 409)
	if campaignSnapshot(t, f.campaign) != before {
		t.Fatal("HTTP refusal mutated campaign")
	}
	call(owner, "POST", "/rulings/weather", string(raw), 200)
	call(owner, "POST", "/rulings/weather", string(raw), 409)
	s = scene()
	if s.WeatherFlames[0].Mode != "open" || s.RainReady {
		t.Fatal("hidden fire incorrectly resolved")
	}
	yes := true
	d = game.WeatherDeclaration{Actor: f.actor, Location: *s.Location, Revision: s.WeatherRevision, Mode: srd521.HeavySnow, WholeScene: &yes}
	raw, err = json.Marshal(d)
	f.must(err)
	call(owner, "POST", "/rulings/weather", string(raw), 200)
	if scene().WeatherMode != srd521.HeavySnow {
		t.Fatal("actual scene weather not persisted")
	}
}
