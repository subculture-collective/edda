//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"fmt"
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
		campaign.Post("/economy/magic-item-offer", handlers.AnyRulesWrite, actions.OpenBasicPotionOffer)
		campaign.Delete("/economy/magic-item-offer/{record}", handlers.AnyRulesWrite, actions.WithdrawBasicMagicOffer)
		campaign.Post("/action/confirm", handlers.AnyRulesWrite, actions.ConfirmAction)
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
	guardedBody := func(actor, scene uuid.UUID, direction, identity, price string) string {
		return fmt.Sprintf(`{"actor_id":%q,"location_id":%q,"direction":%q,"identity":%q,"price_cp":%s}`, actor, scene, direction, identity, price)
	}
	guarded := func(token, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		before := f.snapshot()
		rec := call(token, http.MethodPost, "magic-item-offer", body)
		if rec.Code != status || (status != http.StatusCreated && f.snapshot() != before) {
			t.Fatalf("guarded create: %d %s; want %d and rejection inert", rec.Code, rec.Body, status)
		}
		return rec
	}
	basicBody := guardedBody(f.actor, f.market, srd521.OfferSells, potion, "5400")
	guarded(ownerToken, basicBody, http.StatusConflict)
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
	writePath := func(id, scene uuid.UUID, direction, identity string) string {
		selection := query(f.actor, scene, direction, identity)
		return "magic-item-offer/" + id.String() + strings.TrimPrefix(selection, "magic-item-offer")
	}
	deletePath := writePath(sells, f.market, srd521.OfferSells, potion)
	deny := func(token, path string) {
		t.Helper()
		before := f.snapshot()
		rec := call(token, http.MethodDelete, path, "")
		if rec.Code != http.StatusNotFound || f.snapshot() != before || strings.Contains(rec.Body.String(), sells.String()) {
			t.Fatalf("guarded withdrawal unexpectedly disclosed or mutated: %d %s", rec.Code, rec.Body)
		}
	}
	deny(foreignToken, deletePath)
	deny(ownerToken, writePath(sells, f.market, srd521.OfferBuys, potion))
	deny(ownerToken, writePath(sells, f.market, srd521.OfferSells, stronger))
	deny(ownerToken, writePath(otherScene, elsewhere, srd521.OfferSells, potion))
	deny(ownerToken, writePath(policy, f.market, srd521.OfferSells, potion))

	// First exercise the ordinary signed travel path to a genuinely connected
	// location, rather than relying on the lock fixture for travel eligibility.
	_, err = testPool.Exec(f.ctx, "UPDATE locations SET player_known=true WHERE id IN ($1,$2)", f.market, elsewhere)
	f.must(err)
	_, err = testPool.Exec(f.ctx, `INSERT INTO location_connections
		(from_location_id,to_location_id,bidirectional,campaign_id,srd521_route)
		VALUES($1,$2,true,$3,'{"profile":"travel-route-v1","distance_feet":5280,"terrain":"grassland","good_road":true}')`,
		f.market, elsewhere, f.campaign)
	f.must(err)
	travel := func(dest uuid.UUID) {
		t.Helper()
		c, pc, err := game.ReadActionSnapshot(t.Context(), testPool, f.campaign, f.actor, testUserID, false)
		f.must(err)
		p, err := game.PrepareStoredAction(t.Context(), testPool, c, pc, game.ActionIntent{ActorID: f.actor, Kind: srd521.TravelHour, EntryID: srd521.PaceNormal}, false)
		f.must(err)
		if !p.Preview.Available {
			t.Fatalf("travel not available: %+v", p.Preview)
		}
		data, err := json.Marshal(engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.Preview.ExpectedRevision, Intent: p.Preview.Intent, TargetID: dest})
		f.must(err)
		req := httptest.NewRequest(http.MethodPost, "/campaigns/"+f.campaign.String()+"/action/confirm", strings.NewReader(string(data)))
		req.Header.Set("Authorization", "Bearer "+ownerToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		var at uuid.UUID
		f.must(testPool.QueryRow(t.Context(), "SELECT current_location_id FROM player_characters WHERE id=$1", f.actor).Scan(&at))
		if rec.Code != http.StatusOK || at != dest {
			t.Fatalf("confirmed travel: %d %s; at %s instead of %s", rec.Code, rec.Body, at, dest)
		}
	}
	travel(elsewhere)
	deny(ownerToken, deletePath)
	travel(f.market)
	get(path, active(sells))

	// Hold the very same row normal travel updates, and commit the out-of-scene
	// move while the signed guarded DELETE is waiting on that row.
	move, err := testPool.Begin(t.Context())
	f.must(err)
	defer func() { _ = move.Rollback(f.ctx) }()
	_, err = move.Exec(t.Context(), "UPDATE player_characters SET current_location_id=$1,updated_at=clock_timestamp() WHERE id=$2", elsewhere, f.actor)
	f.must(err)
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- call(ownerToken, http.MethodDelete, deletePath, "") }()
	deadline := time.Now().Add(8 * time.Second)
	for {
		select {
		case rec := <-done:
			t.Fatalf("withdrawal did not wait for movement: %d %s", rec.Code, rec.Body)
		default:
		}
		var waiting bool
		f.must(testPool.QueryRow(t.Context(), `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE wait_event_type='Lock' AND query LIKE '%FOR UPDATE OF pc%' AND pid<>pg_backend_pid())`).Scan(&waiting))
		if waiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("withdrawal never reached the actor row lock")
		}
		time.Sleep(10 * time.Millisecond)
	}
	f.must(move.Commit(t.Context()))
	select {
	case rec := <-done:
		if rec.Code != http.StatusNotFound || rec.Body.String() != missing.Body.String() {
			t.Fatalf("committed movement should refuse withdrawal: %d %s", rec.Code, rec.Body)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("withdrawal did not finish after movement committed")
	}
	_, err = testPool.Exec(f.ctx, "UPDATE player_characters SET current_location_id=$1,updated_at=clock_timestamp() WHERE id=$2", f.market, f.actor)
	f.must(err)
	get(path, active(sells))
	if rec := call(ownerToken, http.MethodDelete, deletePath, ""); rec.Code != http.StatusNoContent || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("guarded withdrawal: %d %s", rec.Code, rec.Body)
	}
	get(path, absent)
	post("magic-item-policy", "{}")
	for _, price := range []string{"null", "0", "-1", "1.5", `"5400"`, fmt.Sprint(srd521.MaxCoinPriceCP + 1)} {
		guarded(ownerToken, guardedBody(f.actor, f.market, srd521.OfferSells, potion, price), http.StatusUnprocessableEntity)
	}
	guarded(ownerToken, guardedBody(f.actor, f.market, srd521.OfferSells, stronger, "5400"), http.StatusUnprocessableEntity)
	guarded(ownerToken, guardedBody(f.actor, f.market, "trade", potion, "5400"), http.StatusUnprocessableEntity)
	guarded(ownerToken, guardedBody(f.actor, elsewhere, srd521.OfferSells, potion, "5400"), http.StatusNotFound)
	guarded(ownerToken, guardedBody(uuid.New(), f.market, srd521.OfferSells, potion, "5400"), http.StatusNotFound)
	guarded(foreignToken, basicBody, http.StatusNotFound)
	rec := guarded(ownerToken, basicBody, http.StatusCreated)
	var result struct {
		Offer uuid.UUID `json:"offer_id"`
	}
	f.must(json.Unmarshal(rec.Body.Bytes(), &result))
	if result.Offer == uuid.Nil || rec.Header().Get("Cache-Control") != "no-store" ||
		strings.TrimSpace(rec.Body.String()) != fmt.Sprintf(`{"offer_id":%q}`, result.Offer) {
		t.Fatalf("guarded create disclosed unexpected data: %d %s", rec.Code, rec.Body)
	}
	var price int64
	var logText, logArgs string
	f.must(testPool.QueryRow(t.Context(), `SELECT (facts->>'price_cp')::bigint FROM srd521_economy_records WHERE id=$1 AND status='open'`, result.Offer).Scan(&price))
	f.must(testPool.QueryRow(t.Context(), `SELECT llm_response,tool_calls::text FROM session_logs WHERE campaign_id=$1 ORDER BY turn_number DESC LIMIT 1`, f.campaign).Scan(&logText, &logArgs))
	if price != 5400 || logText != "GM ruling: opened a trade offer." || strings.Contains(logArgs, "5400") || strings.Contains(logArgs, potion) || strings.Contains(logArgs, result.Offer.String()) {
		t.Fatalf("price or public history incorrect: %d %q %s", price, logText, logArgs)
	}
	guarded(ownerToken, guardedBody(f.actor, f.market, srd521.OfferSells, potion, "7777"), http.StatusConflict)
	deny(ownerToken, deletePath)
	get(path, active(result.Offer))
}
