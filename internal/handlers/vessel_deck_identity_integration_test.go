//go:build integration

package handlers_test

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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

func TestIntegrationPrivateVesselDeckIdentity(t *testing.T) {
	f := newCoinFixture(t, fighterStats(t), "")
	deck, unknown := f.location("Salt platform"), f.location("Unvisited public scene")
	_, err := testPool.Exec(t.Context(), `UPDATE locations SET player_known=true WHERE campaign_id=$1`, f.campaign)
	f.must(err)
	_, err = testPool.Exec(t.Context(), `INSERT INTO location_connections(from_location_id,to_location_id,bidirectional,campaign_id,srd521_route)
VALUES($1,$2,true,$3,'{"profile":"travel-route-v1","distance_feet":5280,"terrain":"grassland","good_road":true}')`, f.market, deck, f.campaign)
	f.must(err)
	h := &handlers.ActionHandlers{Engine: f.engine(), Logger: log.Default()}
	router := chi.NewRouter()
	const secret = "signed-private-deck-fixture"
	router.Use(auth.NewJWTMiddleware(secret, statedb.New(testPool), nil).Authenticate)
	router.Post("/campaigns/{id}/action/confirm", h.ConfirmAction)
	router.Post("/campaigns/{id}/transport/vessels", h.DeclareTransport(srd521.TransportVessel))
	router.Post("/campaigns/{id}/transport/vessels/{vessel}/berth", h.SetVesselBerth)
	router.Put("/campaigns/{id}/transport/vessels/{vessel}/berth-location", h.VesselBerthLocation)
	router.Get("/campaigns/{id}/transport/vessels/{vessel}/deck-identity", h.VesselDeckIdentity)
	router.Put("/campaigns/{id}/transport/vessels/{vessel}/deck-identity", h.VesselDeckIdentity)
	router.Get("/campaigns/{id}/transport/vessels/{vessel}/gangway-access", h.VesselGangwayAccess)
	router.Put("/campaigns/{id}/transport/vessels/{vessel}/gangway-access", h.VesselGangwayAccess)
	token, err := auth.GenerateToken(testUserID, secret, time.Hour)
	f.must(err)
	call := func(method, path, body, credential string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if credential != "" {
			r.Header.Set("Authorization", "Bearer "+credential)
		}
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, r)
		if resp.Code != want {
			t.Fatalf("%s %s: %d want %d: %s", method, path, resp.Code, want, resp.Body)
		}
		if credential != "" && (strings.Contains(path, "deck-identity") || strings.Contains(path, "gangway-access")) && resp.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("missing private cache policy")
		}
		return resp.Body.String()
	}
	travel := func(dest uuid.UUID) {
		t.Helper()
		p := f.ready(coinQuery(srd521.TravelHour, srd521.PaceNormal))
		r := f.request(p, dest)
		raw, err := json.Marshal(r)
		f.must(err)
		call("POST", "/action/confirm", string(raw), token, 200)
	}
	vessel := func(name string) game.Transport {
		t.Helper()
		var v game.Transport
		f.must(json.Unmarshal([]byte(call("POST", "/transport/vessels", fmt.Sprintf(`{"actor_id":%q,"name":%q,"row":"rowboat"}`, f.actor, name), token, 200)), &v))
		path := "/transport/vessels/" + v.ID.String()
		f.must(json.Unmarshal([]byte(call("POST", path+"/berth", `{"berthed":true}`, token, 200)), &v))
		call("PUT", path+"/berth-location", fmt.Sprintf(`{"actor_id":%q,"location_id":%q,"vessel_revision":%d}`, f.actor, f.market, v.Revision), token, 200)
		return v
	}
	v := vessel("Lark")
	other := vessel("Wren")
	path := "/transport/vessels/" + v.ID.String() + "/deck-identity"
	read := path + "?actor_id=" + f.actor.String()
	d := func(v game.Transport, deck uuid.UUID, affirm bool) string {
		return fmt.Sprintf(`{"actor_id":%q,"shore_id":%q,"deck_id":%q,"vessel_revision":%d,"physical_deck":%v}`, f.actor, f.market, deck, v.Revision, affirm)
	}
	gangwayPath := "/transport/vessels/" + v.ID.String() + "/gangway-access"
	gangwayRead := gangwayPath + "?actor_id=" + f.actor.String()
	var access engine.VesselGangwayView
	checkGangway := func(wantScope bool) {
		t.Helper()
		access = engine.VesselGangwayView{}
		f.must(json.Unmarshal([]byte(call("GET", gangwayRead, "", token, 200)), &access))
		if (access.Scope != nil) != wantScope || access.Policy != nil {
			t.Fatalf("wrong inert gangway read: %+v", access)
		}
	}
	checkGangway(false)
	call("GET", gangwayRead, "", "", 401)
	call("GET", gangwayPath+"?actor_id="+uuid.NewString(), "", token, 404)
	call("GET", read, "", "", 401)
	call("GET", path+"?actor_id="+uuid.NewString(), "", token, 404)
	call("PUT", path, d(v, deck, true), token, 404) // known campaign row, no actor arrival
	travel(deck)
	travel(f.market)
	visited, err := game.ReadConfirmedTravelVisit(t.Context(), testPool, f.campaign, f.actor, testUserID, deck)
	f.must(err)
	if !visited {
		t.Fatal("fixture did not execute actual actor travel")
	}
	var view engine.VesselDeckIdentityView
	f.must(json.Unmarshal([]byte(call("GET", read, "", token, 200)), &view))
	if view.Scope == nil || view.Scope.SceneID != f.market || view.Scope.Revision != v.Revision || view.Deck != nil || len(view.Visited) != 1 || view.Visited[0].ID != deck {
		t.Fatalf("wrong independently known choices: %+v", view)
	}
	call("PUT", path, d(v, f.market, true), token, 422)
	call("PUT", path, d(v, deck, false), token, 422)
	call("PUT", path, d(v, unknown, true), token, 404)
	before := f.snapshot()
	saved := call("PUT", path, d(v, deck, true), token, 200)
	if saved != call("PUT", path, d(v, deck, true), token, 200) || saved != call("GET", read, "", token, 200) {
		t.Fatal("deck identity read/replay mismatch")
	}
	if f.snapshot() != before {
		t.Fatal("identity changed shared scene, travel, transport or history")
	}
	checkGangway(true)
	if access.Scope.DeckID != deck || access.Scope.ShoreID != f.market || access.Scope.VesselRevision != v.Revision {
		t.Fatalf("incorrect exact gangway endpoints: %+v", access.Scope)
	}
	gangway := func(expected int, event, endpoint uuid.UUID, present, shoreToDeck, deckToShore bool) string {
		return fmt.Sprintf(`{"vessel_id":%q,"actor_id":%q,"shore_id":%q,"deck_id":%q,"vessel_revision":%d,"event_id":%q,"expected_policy_revision":%d,"gangway_present":%v,"shore_to_deck":%v,"deck_to_shore":%v}`, v.ID, f.actor, f.market, endpoint, v.Revision, event, expected, present, shoreToDeck, deckToShore)
	}
	edgeCount := f.count("SELECT count(*) FROM location_connections WHERE campaign_id=$1", f.campaign)
	accessBefore := f.snapshot()
	call("PUT", gangwayPath, gangway(0, uuid.New(), unknown, true, true, false), token, 409)
	call("PUT", gangwayPath, gangway(0, uuid.New(), deck, false, true, false), token, 422)
	event := uuid.New()
	open := gangway(0, event, deck, true, true, false)
	first := call("PUT", gangwayPath, open, token, 200)
	if first != call("PUT", gangwayPath, open, token, 200) || first != call("GET", gangwayRead, "", token, 200) {
		t.Fatal("exact one-way access replay/readback changed")
	}
	f.must(json.Unmarshal([]byte(first), &access))
	if access.Policy == nil || !access.Policy.Present || !access.Policy.ShoreToDeck || access.Policy.DeckToShore || access.Policy.Revision != 1 {
		t.Fatalf("one-way access lost: %+v", access.Policy)
	}
	call("PUT", gangwayPath, gangway(0, uuid.New(), deck, true, false, true), token, 409)
	call("PUT", gangwayPath, gangway(1, event, deck, true, false, true), token, 409)
	closed := call("PUT", gangwayPath, gangway(1, uuid.New(), deck, true, false, false), token, 200)
	f.must(json.Unmarshal([]byte(closed), &access))
	if access.Policy == nil || !access.Policy.Present || access.Policy.ShoreToDeck || access.Policy.DeckToShore || access.Policy.Revision != 2 {
		t.Fatalf("closed policy not preserved: %+v", access.Policy)
	}
	call("PUT", gangwayPath, open, token, 409)
	if f.snapshot() != accessBefore || f.count("SELECT count(*) FROM location_connections WHERE campaign_id=$1", f.campaign) != edgeCount {
		t.Fatal("gangway authority mutated shared state, history, or route")
	}
	call("PUT", "/transport/vessels/"+other.ID.String()+"/deck-identity", d(other, deck, true), token, 409)
	call("POST", "/transport/vessels/"+v.ID.String()+"/berth", `{"berthed":false}`, token, 200)
	checkGangway(false)
	f.must(json.Unmarshal([]byte(call("GET", read, "", token, 200)), &view))
	if view.Scope != nil || view.Deck != nil || len(view.Visited) != 0 {
		t.Fatal("stale deck exposed")
	}
	// Another scene becomes genuinely visited, but is not a replacement
	// for the previously designated physical deck at a new berth revision.
	_, err = testPool.Exec(t.Context(), `INSERT INTO location_connections(from_location_id,to_location_id,bidirectional,campaign_id,srd521_route)
VALUES($1,$2,true,$3,'{"profile":"travel-route-v1","distance_feet":5280,"terrain":"grassland","good_road":true}')`, f.market, unknown, f.campaign)
	f.must(err)
	travel(unknown)
	travel(f.market)
	vesselPath := "/transport/vessels/" + v.ID.String()
	f.must(json.Unmarshal([]byte(call("POST", vesselPath+"/berth", `{"berthed":true}`, token, 200)), &v))
	call("PUT", vesselPath+"/berth-location", fmt.Sprintf(`{"actor_id":%q,"location_id":%q,"vessel_revision":%d}`, f.actor, f.market, v.Revision), token, 200)
	view = engine.VesselDeckIdentityView{}
	f.must(json.Unmarshal([]byte(call("GET", read, "", token, 200)), &view))
	if view.Scope == nil || view.Scope.Revision != v.Revision || view.Deck != nil || view.PriorDeck == nil || view.PriorDeck.ID != deck || len(view.Visited) != 2 {
		t.Fatalf("old deck must be historical only at end of berth transition: %+v", view)
	}
	call("PUT", path, d(v, unknown, true), token, 409)
	checkGangway(false)
	reaffirmed := call("PUT", path, d(v, deck, true), token, 200)
	checkGangway(true)
	call("PUT", gangwayPath, open, token, 409)
	view = engine.VesselDeckIdentityView{}
	f.must(json.Unmarshal([]byte(reaffirmed), &view))
	if view.Deck == nil || view.Deck.ID != deck || view.PriorDeck != nil || reaffirmed != call("GET", read, "", token, 200) {
		t.Fatalf("same scene did not become current after explicit re-attestation: %+v", view)
	}

}
