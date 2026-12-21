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
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
)

func TestIntegrationPowerWordStunOutlastsArtificialRoundLimit(t *testing.T) {
	ctx := t.Context()
	e := newCircleEnv(t, "Power Word Stun old deadline")
	e.entitle(srd521.PowerWordStunSpell)
	e.promoteTo(15)
	rival := startWaveEncounter(t, e, false)
	e.exec(`UPDATE npcs SET hp=150 WHERE id=$1`, rival)
	e.cast(srd521.PowerWordStunSpell, 8, rival)
	enc := e.encounter()
	if len(enc.Afflictions) != 1 || enc.Afflictions[0].EndsRound != 0 || !e.actorOf(rival).HasFromSource(srd521.ConditionStunned, srd521.PowerWordStunSource) {
		t.Fatalf("native cast created a fictional deadline: %+v", enc.Afflictions)
	}
	cast := enc.Afflictions[0].CastID
	// Exercise both persisted legacy data and the 600-round boundary without
	// rolling 599 turns in this isolated fixture. Neither actor nor the native
	// spell/condition/source is synthesized or replaced.
	e.mutateEncounter(func(s *combat.Encounter) {
		a := &s.Afflictions[0]
		a.EndsRound, a.EndsTurn = s.Round+600, s.Turn
		s.Round = a.EndsRound - 1
	})
	q := statedb.New(testPool)
	const key = "power-word-stun-legacy-boundary-test"
	token, err := auth.GenerateToken(testUserID, key, time.Hour)
	e.must(err)
	engine := e.engine()
	h := &handlers.ActionHandlers{Engine: engine, Logger: log.Default()}
	router := chi.NewRouter()
	router.Use(auth.NewJWTMiddleware(key, q, nil).Authenticate)
	router.Post("/campaigns/{id}/confirm", h.ConfirmAction)
	turn := func(face int, want bool) {
		t.Helper()
		e.dice.face = face
		action := e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterEndTurn})
		rpc := func() *httptest.ResponseRecorder {
			in := httptest.NewRequest("POST", "/campaigns/"+e.campaign.String()+"/confirm", strings.NewReader(e.encode(action)))
			in.Header.Set("Authorization", "Bearer "+token)
			in.Header.Set("Content-Type", "application/json")
			out := httptest.NewRecorder()
			router.ServeHTTP(out, in)
			if out.Code != 200 {
				t.Fatalf("end-turn confirm: %d %s", out.Code, out.Body)
			}
			return out
		}
		first := rpc()
		state, err := engine.GetActionReceipt(ctx, e.campaign, action.ActionID)
		e.must(err)
		got := payloadOf(t, state.Result)
		if len(got.Saves) != 1 || got.Saves[0].Success != want {
			t.Fatalf("native end-of-turn Constitution outcome: %+v", got.Saves)
		}
		if again := rpc(); !jsonEqual(t, json.RawMessage(first.Body.Bytes()), json.RawMessage(again.Body.Bytes())) {
			t.Fatal("the turn did not replay its saved result")
		}
	}
	turn(3, false)
	enc = e.encounter()
	if len(enc.Afflictions) != 1 || enc.Afflictions[0].CastID != cast || enc.Round < enc.Afflictions[0].EndsRound || !e.actorOf(rival).HasFromSource(srd521.ConditionStunned, srd521.PowerWordStunSource) {
		t.Fatalf("legacy record expired despite failing its save: %+v", enc.Afflictions)
	}
	turn(20, true)
	if len(e.encounter().Afflictions) != 0 || e.actorOf(rival).HasFromSource(srd521.ConditionStunned, srd521.PowerWordStunSource) {
		t.Fatal("successful end-turn Constitution save did not clear Stunned")
	}
}
