//go:build integration

package handlers_test

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationPublicFallKeepsProne(t *testing.T) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	q := statedb.New(testPool)
	dice := &fallFaces{}
	e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(dice))
	must(err)
	h := &handlers.ActionHandlers{Engine: e, Logger: log.Default()}
	characters := &handlers.CharacterHandlers{Queries: q, Pool: testPool, Logger: log.Default()}
	startup := handlers.NewStartupHandlers(&creationProvider{t: t}, q, log.Default(), testPool)
	r := chi.NewRouter()
	const key = "isolated-fall-posture-native-http"
	r.Use(auth.NewJWTMiddleware(key, q, nil).Authenticate)
	r.Post("/start", startup.BuildWorld)
	r.Post("/campaigns/{id}/character/fall", h.DeclareFall)
	r.Get("/campaigns/{id}/character/action-preview", characters.PreviewAction)
	r.Post("/campaigns/{id}/confirm", h.ConfirmAction)
	owner, err := auth.GenerateToken(testUserID, key, time.Hour)
	must(err)
	call := func(method, path, raw, token string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, rec.Code, want, rec.Body.String())
		}
		return rec
	}
	var created struct {
		Campaign struct {
			ID uuid.UUID `json:"id"`
		} `json:"campaign"`
	}
	must(json.Unmarshal(call("POST", "/start", `{"name":"Public Fall Posture","profile":{"genre":"fantasy","tone":"hopeful","themes":[]},"character_profile":{"name":"Mira","concept":"Human Cleric","background":"Acolyte"},"rules_version":"srd-5.2.1","rules_mode":"crunch"}`, owner, 200).Body.Bytes(), &created))
	campaign := created.Campaign.ID
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, campaign) })
	pcs, err := q.GetPlayerCharacterByCampaign(ctx, dbutil.ToPgtype(campaign))
	must(err)
	if len(pcs) != 1 || pcs[0].Level != 1 || !pcs[0].CurrentLocationID.Valid {
		t.Fatalf("ordinary startup: %+v", pcs)
	}
	actor := dbutil.FromPgtype(pcs[0].ID)
	prefix := "/campaigns/" + campaign.String()
	var fall game.DeclaredFall
	requestFall := map[string]any{"actor_id": actor, "height_feet": 20, "landing": "solid", "flying": false, "onto_creature": false, "fall_prevention": false}
	preview := func(kind, entry string) *game.ActionPreview {
		t.Helper()
		var p game.ActionPreview
		path := prefix + "/character/action-preview?actor_id=" + actor.String() + "&kind=" + kind + "&entry_id=" + entry
		must(json.Unmarshal(call("GET", path, "", owner, 200).Body.Bytes(), &p))
		return &p
	}
	confirm := func(p *game.ActionPreview, target uuid.UUID, faces ...int) (engine.PreparedAction, *httptest.ResponseRecorder) {
		t.Helper()
		if !p.Available {
			t.Fatalf("unavailable action: %+v", p)
		}
		dice.calls, dice.faces = 0, faces
		req := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: target}
		rec := call("POST", prefix+"/confirm", encodeJSON(t, req), owner, 200)
		if dice.calls != len(faces) {
			t.Fatalf("unexpected dice: %d for %v", dice.calls, faces)
		}
		return req, rec
	}
	beforeHP := int(pcs[0].Hp)
	if beforeHP <= 1 {
		t.Fatal("ordinary actor must withstand one point of falling damage")
	}
	// The first native fall creates the posture; no condition or HP fixture.
	requestFall["height_feet"] = 10
	must(json.Unmarshal(call("POST", prefix+"/character/fall", encodeJSON(t, requestFall), owner, 200).Body.Bytes(), &fall))
	confirm(preview(srd521.FallResolve, fall.ID), uuid.Nil, 1)
	assertState := func(wantProne bool) {
		t.Helper()
		_, pc, err := game.ReadActionSnapshot(ctx, testPool, campaign, actor, testUserID, false)
		must(err)
		if pc.HP != beforeHP-1 || game.ReadConditions(pc.Stats).IsProne() != wantProne {
			t.Fatalf("state HP=%d Prone=%t, want HP=%d Prone=%t", pc.HP, game.ReadConditions(pc.Stats).IsProne(), beforeHP-1, wantProne)
		}
	}
	assertState(true)
	requestFall["height_feet"] = 9
	must(json.Unmarshal(call("POST", prefix+"/character/fall", encodeJSON(t, requestFall), owner, 200).Body.Bytes(), &fall))
	p := preview(srd521.FallResolve, fall.ID)
	if !p.Available || len(p.Options) != 1 || !strings.Contains(p.Options[0], "no damage (under 10 feet); you remain Prone") {
		t.Fatalf("short fall preview contradicts retained posture: %+v", p)
	}
	req, _ := confirm(p, uuid.Nil)
	assertState(true)
	call("POST", prefix+"/confirm", encodeJSON(t, req), owner, 200)
	assertState(true)
	confirm(preview(combat.EncounterStand, ""), uuid.Nil)
	assertState(false)
}
