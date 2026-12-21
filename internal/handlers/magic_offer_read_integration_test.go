//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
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

func TestIntegrationBasicMagicOfferOwnerReadback(t *testing.T) {
	f := newCoinFixture(t, fighterStats(t), "")
	q := statedb.New(testPool)
	e, err := engine.New(testPool, nil, config.LLMConfig{})
	f.must(err)
	foreign, err := q.CreateUser(t.Context(), "offer-read-foreign-"+uuid.NewString())
	f.must(err)
	foreignID := dbutil.FromPgtype(foreign.ID)
	t.Cleanup(func() { _, _ = testPool.Exec(f.ctx, "DELETE FROM users WHERE id=$1", foreign.ID) })
	const secret = "isolated-magic-offer-read-test"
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
		campaign := owner.CampaignRoutes(r)
		campaign.Get("/economy/magic-item-offer", actions.ReadMagicOffer)
		campaign.Post("/economy/offers", handlers.AnyRulesWrite, actions.OpenOffer)
		campaign.Post("/economy/magic-item-policy", handlers.AnyRulesWrite, actions.OpenMagicPolicy)
		campaign.Delete("/economy/records/{record}", handlers.AnyRulesWrite, actions.WithdrawEconomyRecord)
	})
	call := func(token, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+"/economy/"+path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	potion := itemVariant("potion-of-healing", "basic")
	stronger := itemVariant("potion-of-healing", "greater")
	query := func(actor, scene uuid.UUID, direction, identity string) string {
		return "magic-item-offer?" + url.Values{"actor_id": {actor.String()}, "location_id": {scene.String()}, "direction": {direction}, "identity": {identity}}.Encode()
	}
	get := func(path, want string) {
		t.Helper()
		before := f.snapshot()
		rec := call(ownerToken, http.MethodGet, path, "")
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" || strings.TrimSpace(rec.Body.String()) != want || f.snapshot() != before {
			t.Fatalf("offer read: %d %s %s; wanted %s, no-store and no writes", rec.Code, rec.Header().Get("Cache-Control"), rec.Body, want)
		}
	}
	post := func(path, body string) uuid.UUID {
		t.Helper()
		rec := call(ownerToken, http.MethodPost, path, body)
		if rec.Code != http.StatusOK {
			t.Fatalf("author %s: %d %s", path, rec.Code, rec.Body)
		}
		var record game.EconomyRecord
		f.must(json.Unmarshal(rec.Body.Bytes(), &record))
		return record.ID
	}
	open := func(scene uuid.UUID, direction, identity string, price int64) uuid.UUID {
		t.Helper()
		body, err := json.Marshal(game.OfferFacts{LocationID: scene, Direction: direction, Identity: identity, PriceCP: price})
		f.must(err)
		return post("offers", string(body))
	}
	remove := func(id uuid.UUID) {
		t.Helper()
		rec := call(ownerToken, http.MethodDelete, "records/"+id.String(), "")
		if rec.Code != http.StatusNoContent {
			t.Fatalf("withdraw: %d %s", rec.Code, rec.Body)
		}
	}
	active := func(id uuid.UUID) string { return `{"active":true,"offer_id":"` + id.String() + `"}` }
	const absent = `{"active":false}`
	path := query(f.actor, f.market, srd521.OfferSells, potion)
	get(path, absent)
	policy := post("magic-item-policy", "{}")
	different := open(f.market, srd521.OfferSells, stronger, 21000)
	buys := open(f.market, srd521.OfferBuys, potion, 3850)
	elsewhere := f.location("Other market")
	otherScene := open(elsewhere, srd521.OfferSells, potion, 8000)
	get(path, absent)
	sells := open(f.market, srd521.OfferSells, potion, 4900)
	get(path, active(sells))
	get(path, active(sells))
	get(query(f.actor, f.market, srd521.OfferSells, stronger), active(different))
	get(query(f.actor, f.market, srd521.OfferBuys, potion), active(buys))
	denied := call(foreignToken, http.MethodGet, path, "")
	if denied.Code != http.StatusNotFound || strings.Contains(denied.Body.String(), sells.String()) || strings.Contains(denied.Body.String(), "4900") {
		t.Fatalf("foreign: %d %s", denied.Code, denied.Body)
	}
	if id, err := e.ReadMagicOffer(t.Context(), f.campaign, foreignID, f.actor, f.market, srd521.OfferSells, potion); id != nil || !errors.Is(err, engine.ErrRulingNotFound) {
		t.Fatalf("direct foreign lookup: %v %v", id, err)
	}
	if rec := call("", http.MethodGet, path, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unsigned: %d %s", rec.Code, rec.Body)
	}
	notCurrent := call(ownerToken, http.MethodGet, query(f.actor, elsewhere, srd521.OfferSells, potion), "")
	missing := call(ownerToken, http.MethodGet, query(uuid.New(), f.market, srd521.OfferSells, potion), "")
	if notCurrent.Code != http.StatusNotFound || missing.Code != http.StatusNotFound || notCurrent.Body.String() != missing.Body.String() ||
		notCurrent.Header().Get("Cache-Control") != "no-store" || strings.Contains(notCurrent.Body.String(), otherScene.String()) {
		t.Fatalf("unknown and stale selections: %d %s / %d %s", notCurrent.Code, notCurrent.Body, missing.Code, missing.Body)
	}
	for _, bad := range []string{"Potion of Healing", itemVariant("armor-1-2-or-3", "plus-1")} {
		if rec := call(ownerToken, http.MethodGet, query(f.actor, f.market, srd521.OfferSells, bad), ""); rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("bad identity %q: %d %s", bad, rec.Code, rec.Body)
		}
	}
	// Paused and completed are Edda's two inactive campaign states. Keeping
	// the actor and actual open record unchanged must not make either readable.
	for _, status := range []string{"paused", "completed"} {
		_, err := testPool.Exec(f.ctx, "UPDATE campaigns SET status=$1 WHERE id=$2", status, f.campaign)
		f.must(err)
		rec := call(ownerToken, http.MethodGet, path, "")
		if rec.Code != http.StatusNotFound || rec.Body.String() != missing.Body.String() ||
			rec.Header().Get("Cache-Control") != "no-store" || strings.Contains(rec.Body.String(), sells.String()) {
			t.Fatalf("%s campaign: %d %s, wanted same no-store not found as missing selection", status, rec.Code, rec.Body)
		}
	}
	_, err = testPool.Exec(f.ctx, "UPDATE campaigns SET status='active' WHERE id=$1", f.campaign)
	f.must(err)
	remove(policy)
	get(path, active(sells))
	remove(sells)
	get(path, absent)
}
