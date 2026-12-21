//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationMagicPolicyOwnerReadback(t *testing.T) {
	f := newCoinFixture(t, fighterStats(t), "{}")
	q := statedb.New(testPool)
	e, err := engine.New(testPool, nil, config.LLMConfig{})
	f.must(err)
	foreign, err := q.CreateUser(t.Context(), "policy-read-foreign-"+uuid.NewString())
	f.must(err)
	foreignID := dbutil.FromPgtype(foreign.ID)
	t.Cleanup(func() { _, _ = testPool.Exec(f.ctx, "DELETE FROM users WHERE id=$1", foreign.ID) })
	const secret = "isolated-magic-policy-read-test"
	ownerToken, err := auth.GenerateToken(testUserID, secret, time.Hour)
	f.must(err)
	foreignToken, err := auth.GenerateToken(foreignID, secret, time.Hour)
	f.must(err)
	logger := log.New(io.Discard)
	owner := &handlers.CampaignHandlers{Queries: q, Logger: logger}
	actions := &handlers.ActionHandlers{Engine: e, Queries: q, Logger: logger}
	router := chi.NewRouter()
	router.Use(auth.NewJWTMiddleware(secret, q, nil).Authenticate)
	router.Route("/campaigns/{id}", func(r chi.Router) {
		owner.CampaignRoutes(r).Get("/economy/magic-item-policy", actions.ReadMagicPolicy)
	})
	read := func(token string, campaign uuid.UUID) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/campaigns/"+campaign.String()+"/economy/magic-item-policy", nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	assertState := func(id *uuid.UUID) {
		t.Helper()
		before := f.snapshot()
		rec := read(ownerToken, f.campaign)
		want := `{"active":false}`
		if id != nil {
			encoded, err := json.Marshal(id)
			f.must(err)
			want = `{"active":true,"policy_id":` + string(encoded) + "}"
		}
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" || strings.TrimSpace(rec.Body.String()) != want || f.snapshot() != before {
			t.Fatalf("policy read: %d %s %s; wanted %s, no-store and no writes", rec.Code, rec.Header().Get("Cache-Control"), rec.Body, want)
		}
	}
	assertState(nil)
	policy := f.rule("magic-item-policy", "{}")
	assertState(&policy)
	assertState(&policy)
	if id, err := e.ReadMagicPolicy(t.Context(), f.campaign, foreignID); id != nil || !errors.Is(err, engine.ErrRulingNotFound) {
		t.Fatalf("engine foreign lookup: %v %v", id, err)
	}
	denied := read(foreignToken, f.campaign)
	missing := read(foreignToken, uuid.New())
	if denied.Code != http.StatusNotFound || missing.Code != http.StatusNotFound || denied.Body.String() != missing.Body.String() || strings.Contains(denied.Body.String(), policy.String()) {
		t.Fatalf("foreign and missing policy: %d %q, %d %q", denied.Code, denied.Body, missing.Code, missing.Body)
	}
	if rec := read("", f.campaign); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unsigned policy read: %d %s", rec.Code, rec.Body)
	}
	if rec := f.call(f.router, http.MethodDelete, "/economy/records/"+policy.String(), ""); rec.Code != http.StatusNoContent {
		t.Fatalf("withdraw policy: %d %s", rec.Code, rec.Body)
	}
	assertState(nil)
}
