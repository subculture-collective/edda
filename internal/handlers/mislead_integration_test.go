//go:build integration

package handlers_test

import (
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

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
)

func TestIntegrationMisleadDoubleSurvivesSpell(t *testing.T) {
	f := newWarlockTable(t, 9, map[string]any{}, srd521.MisleadSpell, srd521.PrestidigitationSpell)
	en := f.featureEngine()
	m := castIntent(srd521.MisleadSpell, 5)
	review := castIntent(srd521.MisleadSpell+":"+srd521.MisleadReview, 0)
	if p := f.previewIntent(m); !p.Available {
		t.Fatalf("without a ruling by hand the storyteller plays the double: %s", p.Reason)
	}
	yes, no := true, false
	space := srd521.MisleadSpace{Scene: f.location(), Point: uuid.New(), Occupied: &yes}
	call := func(user uuid.UUID, method, path string, body any) *httptest.ResponseRecorder {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		c := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		a := &handlers.ActionHandlers{Queries: q, Engine: en, Logger: logger}
		s := &handlers.CharacterHandlers{Queries: q, Logger: logger}
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(user).Authenticate)
		router.Route("/campaigns/{id}", func(r chi.Router) {
			x := c.CampaignRoutes(r)
			x.Put("/character/mislead-space", handlers.AnyRulesWrite, a.SetMisleadSpace)
			x.Get("/character", s.GetCharacter)
			x.Get("/action", a.GetActionReceipt)
		})
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(string(encodeJSON(t, body)))))
		return w
	}
	stage := func(user, actor uuid.UUID, s srd521.MisleadSpace) *httptest.ResponseRecorder {
		return call(user, "PUT", "/character/mislead-space", map[string]any{"actor_id": actor, "ruling": s})
	}
	if r := stage(uuid.New(), f.actor, space); r.Code < 400 {
		t.Fatal("foreign declaration")
	}
	if r := stage(testUserID, uuid.New(), space); r.Code < 400 {
		t.Fatal("unknown actor")
	}
	wrong := space
	wrong.Occupied = &no
	if r := stage(testUserID, f.actor, wrong); r.Code < 400 {
		t.Fatal("point not occupied")
	}
	wrong = space
	wrong.Scene = uuid.New()
	if r := stage(testUserID, f.actor, wrong); r.Code < 400 {
		t.Fatal("wrong scene")
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(jsonb_set(stats,'{srd521,casting,verbal}','false'),'{srd521,casting,somatic}','false'),'{srd521,casting,focus}','false') WHERE id=$1`, f.actor)
	f.must(en.SetMisleadSpace(t.Context(), f.campaign, testUserID, f.actor, space))
	f.refused(m, "somatic component")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,somatic}','true') WHERE id=$1`, f.actor)
	if r := stage(testUserID, f.actor, space); r.Code != 204 {
		t.Fatalf("GM space approval %d: %s", r.Code, r.Body)
	}
	stale := f.request(f.cast(srd521.MisleadSpell, 5), f.actor)
	revised := space
	revised.Point = uuid.New()
	if r := stage(testUserID, f.actor, revised); r.Code != 204 {
		t.Fatalf("GM updated space %d: %s", r.Code, r.Body)
	}
	if _, e := en.ConfirmAction(t.Context(), f.campaign, stale); !errors.Is(e, engine.ErrActionRefresh) {
		t.Fatalf("stale point confirmed: %v", e)
	}
	if r := stage(testUserID, f.actor, space); r.Code != 204 {
		t.Fatalf("GM restores occupied point %d: %s", r.Code, r.Body)
	}
	req := f.request(f.cast(srd521.MisleadSpell, 5), f.actor)
	f.rollsBack(req, nil, choiceStages...)
	req, res := f.races(req)
	received := receiptAs[srd521.CohortCastReceipt](t, res)
	if received.SlotsBefore-received.SlotsAfter != 1 || received.TimeAfter != received.TimeBefore ||
		received.After == nil || received.After.ExpiresAt-received.After.StartedAt != 3600 ||
		received.MisleadDouble == nil || received.MisleadDouble.Point != space.Point || received.MisleadDouble.Cast != req.ActionID ||
		received.MisleadDouble.Caster != f.actor {
		t.Fatalf("first cast %+v", received)
	}
	f.replays(req, res)
	receiptPath := "/action?action_id=" + req.ActionID.String()
	if got := call(testUserID, "GET", receiptPath, nil); got.Code != 200 || !strings.Contains(got.Body.String(), space.Point.String()) {
		t.Fatalf("owner receipt %d: %s", got.Code, got.Body)
	}
	if got := call(uuid.New(), "GET", receiptPath, nil); got.Code < 400 || strings.Contains(got.Body.String(), space.Point.String()) {
		t.Fatal("foreign receipt leaked the point")
	}
	observed := func(now int, want string) {
		t.Helper()
		got, err := game.SpellInvisibility(t.Context(), testPool, f.campaign, f.actor, now)
		f.must(err)
		if got != want {
			t.Fatalf("Invisible source=%q, wanted %q", got, want)
		}
	}
	observed(received.TimeAfter, srd521.SourceID(srd521.MisleadSpell))
	observed(received.TimeAfter+3600, "")
	peek := f.request(f.cast(srd521.MisleadSpell+":"+srd521.MisleadReview, 0), f.actor)
	view := receiptAs[srd521.CohortCastReceipt](t, f.roll(peek))
	if view.SlotsBefore != view.SlotsAfter || view.MisleadDouble == nil || *view.MisleadDouble != *received.MisleadDouble {
		t.Fatalf("review %+v", view)
	}
	observed(received.TimeAfter, srd521.SourceID(srd521.MisleadSpell))
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,verbal}','true') WHERE id=$1`, f.actor)
	reveal := f.request(f.cast(srd521.PrestidigitationSpell+":sensory", 0), f.actor)
	f.rollsBack(reveal, nil, choiceStages...)
	f.roll(reveal)
	observed(received.TimeAfter, "")
	after := f.savedBuild().Casting.Concentration
	if after == nil || after.ID != req.ActionID.String() || len(after.RecipientIDs) != 0 {
		t.Fatalf("reveal improperly ended concentration: %+v", after)
	}
	view = receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(srd521.MisleadSpell+":"+srd521.MisleadReview, 0), f.actor)))
	if view.MisleadDouble == nil || *view.MisleadDouble != *received.MisleadDouble {
		t.Fatalf("lost the stationary double: %+v", view)
	}
	for _, key := range []string{space.Point.String(), srd521.MisleadSpaceKey, srd521.MisleadDoubleKey} {
		if c := call(testUserID, "GET", "/character", nil); c.Code != 200 || strings.Contains(c.Body.String(), key) {
			t.Fatalf("character projection exposed private point: %s", c.Body)
		}
	}
	var leaked bool
	f.must(testPool.QueryRow(t.Context(), `SELECT EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND row_to_json(session_logs)::text LIKE '%'||$2||'%')`, f.campaign, space.Point.String()).Scan(&leaked))
	if leaked {
		t.Fatal("history exposed private point")
	}
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.EndConcentration}), uuid.Nil))
	f.refused(review, "No double is here")
}

func TestIntegrationMisleadNonDamagingAttackReveals(t *testing.T) {
	f := newWarlockTable(t, 9, map[string]any{"invocations": []string{srd521.FeaturePactOfTheBlade}}, srd521.MisleadSpell)
	item := f.pactBonded()
	f.monkWolfFoe(5)
	f.act(combat.EncounterStart, item.String(), f.target, 18, 1)
	yes := true
	space := srd521.MisleadSpace{Scene: f.location(), Point: uuid.New(), Occupied: &yes}
	f.must(f.featureEngine().SetMisleadSpace(t.Context(), f.campaign, testUserID, f.actor, space))
	req := f.request(f.cast(srd521.MisleadSpell, 5), f.actor)
	cast := receiptAs[srd521.CohortCastReceipt](t, f.roll(req))
	if cast.MisleadDouble == nil || f.encounter().Budget.Action {
		t.Fatalf("Mislead did not spend its Magic action in encounter: %+v", cast)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 1)
	now, err := game.ReadSpellClock(t.Context(), testPool, f.campaign)
	f.must(err)
	source, err := game.SpellInvisibility(t.Context(), testPool, f.campaign, f.actor, now)
	f.must(err)
	if source == "" {
		t.Fatal("condition ended before own attack")
	}
	attack := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, item.String(), f.target, 1, 1))
	if attack.Damage != 0 || attack.Outcome != "miss" {
		t.Fatalf("expected missed attack, got %+v", attack)
	}
	source, err = game.SpellInvisibility(t.Context(), testPool, f.campaign, f.actor, now)
	f.must(err)
	after := f.savedBuild().Casting.Concentration
	if source != "" || !cast.MisleadDouble.Live(f.actor, after, now) {
		t.Fatalf("attack should reveal only caster; source=%s concentration=%+v", source, after)
	}
}

func TestIntegrationMislead67ControlAndSense(t *testing.T) {
	f := newWarlockTable(t, 9, map[string]any{"invocations": []string{srd521.FeaturePactOfTheBlade}}, srd521.MisleadSpell)
	item := f.pactBonded()
	en := f.featureEngine()
	yes := true
	space := srd521.MisleadSpace{Scene: f.location(), Point: uuid.New(), Occupied: &yes}
	f.must(en.SetMisleadSpace(t.Context(), f.campaign, testUserID, f.actor, space))
	cast := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(srd521.MisleadSpell, 5), f.actor)))
	d := cast.MisleadDouble
	if d == nil {
		t.Fatal("missing double")
	}
	f.monkWolfFoe(5)
	f.act(combat.EncounterStart, item.String(), f.target, 18, 18, 1)
	move := srd521.MisleadSpell + ":" + srd521.MisleadMove
	sense := srd521.MisleadSpell + ":" + srd521.MisleadSense
	f.refused(castIntent(move, 0), "GM route and your own")
	f.refused(castIntent(sense, 0), "The GM has recorded nothing to observe")
	tooFar, max := 61, 60
	path := srd521.MisleadRoute{Cast: d.Cast, Scene: d.Scene, From: d.Point, To: uuid.New(), Distance: &tooFar}
	draft := srd521.MisleadBehavior{Gesture: "points at the shutter", Speech: "Please wait outside.", Behavior: "walks in a slow circle"}
	stage := func(user uuid.UUID, op game.MisleadOperation) *httptest.ResponseRecorder {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		c := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		a := &handlers.ActionHandlers{Queries: q, Engine: en, Logger: logger}
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(user).Authenticate)
		router.Route("/campaigns/{id}", func(r chi.Router) {
			routes := c.CampaignRoutes(r)
			routes.Put("/character/mislead-operation", handlers.AnyRulesWrite, a.SetMisleadOperation)
		})
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("PUT", "/campaigns/"+f.campaign.String()+"/character/mislead-operation", strings.NewReader(string(encodeJSON(t, map[string]any{"actor_id": f.actor, "ruling": op})))))
		return w
	}
	apply := func(op game.MisleadOperation) {
		t.Helper()
		if w := stage(testUserID, op); w.Code != 204 {
			t.Fatalf("stage %d %s", w.Code, w.Body)
		}
	}
	if w := stage(uuid.New(), game.MisleadOperation{Behavior: &draft}); w.Code < 400 {
		t.Fatal("foreign draft")
	}
	if w := stage(testUserID, game.MisleadOperation{Behavior: &draft, Route: &path}); w.Code < 400 {
		t.Fatal("mixed GM route and acting owner draft")
	}
	bad := path
	bad.Cast = uuid.New()
	if w := stage(testUserID, game.MisleadOperation{Route: &bad}); w.Code < 400 {
		t.Fatal("unbound cast route")
	}
	apply(game.MisleadOperation{Route: &path})
	apply(game.MisleadOperation{Behavior: &draft})
	f.refused(castIntent(move, 0), "twice your Speed")
	path.Distance = &max
	apply(game.MisleadOperation{Route: &path})
	req := f.request(f.cast(move, 0), f.actor)
	f.rollsBack(req, nil, choiceStages...)
	req, result := f.races(req)
	got := receiptAs[srd521.CohortCastReceipt](t, result)
	if got.MisleadDouble == nil || got.MisleadDouble.Point != path.To || got.MisleadDouble.Cast != d.Cast || got.MisleadBehavior == nil || *got.MisleadBehavior != draft ||
		got.SlotsBefore != got.SlotsAfter || got.TimeBefore != got.TimeAfter || f.encounter().Budget.Action {
		t.Fatalf("moved %+v", got)
	}
	f.replays(req, result)
	path2 := srd521.MisleadRoute{Cast: d.Cast, Scene: d.Scene, From: path.To, To: d.Point, Distance: &max}
	apply(game.MisleadOperation{Route: &path2})
	apply(game.MisleadOperation{Behavior: &draft})
	f.refused(castIntent(move, 0), "")
	f.refused(castIntent(sense, 0), "The GM has recorded nothing to observe")
	vision, sound := "The closed blue chest", "A private bell note"
	view := srd521.MisleadPerception{Cast: d.Cast, Scene: d.Scene, Point: d.Point, Visible: &vision, Audible: &sound}
	if w := stage(testUserID, game.MisleadOperation{Perception: &view}); w.Code < 400 {
		t.Fatal("old point perception")
	}
	view.Point = path.To
	apply(game.MisleadOperation{Perception: &view})
	read := f.request(f.cast(sense, 0), f.actor)
	r := f.roll(read)
	f.replays(read, r)
	sensed := receiptAs[srd521.CohortCastReceipt](t, r)
	if sensed.MisleadPerception == nil || *sensed.MisleadPerception.Visible != vision || *sensed.MisleadPerception.Audible != sound ||
		sensed.SlotsAfter != sensed.SlotsBefore || sensed.TimeAfter != sensed.TimeBefore || f.encounter().Budget.Action {
		t.Fatalf("sensed %+v", sensed)
	}
	now, err := game.ReadSpellClock(t.Context(), testPool, f.campaign)
	f.must(err)
	source, err := game.SpellInvisibility(t.Context(), testPool, f.campaign, f.actor, now)
	f.must(err)
	if source != srd521.SourceID(srd521.MisleadSpell) {
		t.Fatal("controlling the double is not casting")
	}
	var public int
	f.must(testPool.QueryRow(t.Context(), `SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND (row_to_json(session_logs)::text LIKE '%'||$2||'%' OR row_to_json(session_logs)::text LIKE '%'||$3||'%')`, f.campaign, vision, draft.Speech).Scan(&public))
	if public != 0 {
		t.Fatal("private point observations or draft leaked")
	}
}
