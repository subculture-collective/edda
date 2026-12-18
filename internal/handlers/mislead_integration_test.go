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
	f.refused(m, "current occupied point")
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
	f.refused(review, "No live double")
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
