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

func TestIntegrationOwnedVesselBerthLocation(t *testing.T) {
	f := newCoinFixture(t, fighterStats(t), "")
	h := &handlers.ActionHandlers{Engine: f.engine(), Logger: log.Default()}
	r := chi.NewRouter()
	const secret = "native-signed-test-vessel-berth"
	r.Use(auth.NewJWTMiddleware(secret, statedb.New(testPool), nil).Authenticate)
	r.Post("/campaigns/{id}/vessels", h.DeclareTransport(srd521.TransportVessel))
	r.Post("/campaigns/{id}/vessels/{vessel}/berth", h.SetVesselBerth)
	r.Get("/campaigns/{id}/vessels/{vessel}/berth-location", h.VesselBerthLocation)
	r.Put("/campaigns/{id}/vessels/{vessel}/berth-location", h.VesselBerthLocation)
	token, err := auth.GenerateToken(testUserID, secret, time.Hour)
	f.must(err)
	base := "/campaigns/" + f.campaign.String() + "/vessels"
	call := func(method, path, body, credential string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if credential != "" {
			req.Header.Set("Authorization", "Bearer "+credential)
		}
		out := httptest.NewRecorder()
		r.ServeHTTP(out, req)
		if want == 200 && strings.Contains(path, "/berth-location") && out.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("berth response must not be cached")
		}
		if out.Code != want {
			t.Fatalf("%s %s: %d, want %d: %s", method, path, out.Code, want, out.Body.String())
		}
		return out.Body.String()
	}
	var vessel game.Transport
	f.must(json.Unmarshal([]byte(call("POST", base, fmt.Sprintf(`{"actor_id":%q,"name":"Farshore","row":"rowboat"}`, f.actor), token, 200)), &vessel))
	path := base + "/" + vessel.ID.String()
	read := path + "/berth-location?actor_id=" + f.actor.String()
	write := path + "/berth-location"
	body := func(actor, location uuid.UUID, revision int) string {
		return fmt.Sprintf(`{"actor_id":%q,"location_id":%q,"vessel_revision":%d}`, actor, location, revision)
	}
	absent := func() {
		t.Helper()
		if got := strings.TrimSpace(call("GET", read, "", token, 200)); got != `{"binding":null}` {
			t.Fatalf("expected absent binding: %s", got)
		}
	}
	absent()
	call("PUT", write, body(f.actor, f.market, vessel.Revision), token, 409)
	f.must(json.Unmarshal([]byte(call("POST", path+"/berth", `{"berthed":true}`, token, 200)), &vessel))
	call("GET", read, "", "", 401)
	call("GET", path+"/berth-location?actor_id="+uuid.NewString(), "", token, 404)
	other := newCoinFixture(t, fighterStats(t), "")
	call("GET", path+"/berth-location?actor_id="+other.actor.String(), "", token, 404)
	call("PUT", write, body(f.actor, other.market, vessel.Revision), token, 404)
	call("PUT", write, body(f.actor, uuid.New(), vessel.Revision), token, 404)
	call("PUT", write, body(f.actor, f.market, vessel.Revision-1), token, 409)
	var view engine.VesselBerthView
	f.must(json.Unmarshal([]byte(call("GET", read, "", token, 200)), &view))
	if view.Binding != nil || view.VesselID != vessel.ID || view.ActorID != f.actor || view.CurrentSceneID != f.market || view.Revision != vessel.Revision || view.VesselName != vessel.Title() {
		t.Fatalf("wrong initial binding operands: %+v", view)
	}
	binding := body(view.ActorID, view.CurrentSceneID, view.Revision)
	var before string
	f.must(testPool.QueryRow(t.Context(), `SELECT to_jsonb(t)::text FROM srd521_transports t WHERE id=$1`, vessel.ID).Scan(&before))
	created := call("PUT", write, binding, token, 200)
	if !strings.Contains(created, f.market.String()) || created != call("PUT", write, binding, token, 200) {
		t.Fatal("expected exact idempotent binding and readback")
	}
	f.must(json.Unmarshal([]byte(call("GET", read, "", token, 200)), &view))
	if view.Binding == nil || view.Binding.LocationID != f.market || view.Binding.ActorID != f.actor || view.Binding.Revision != vessel.Revision {
		t.Fatalf("wrong active binding: %+v", view.Binding)
	}
	var after string
	f.must(testPool.QueryRow(t.Context(), `SELECT to_jsonb(t)::text FROM srd521_transports t WHERE id=$1`, vessel.ID).Scan(&after))
	if before != after {
		t.Fatal("binding mutated shared transport")
	}
	if count := f.count("SELECT count(*) FROM srd521_vessel_berth_bindings WHERE vessel_id=$1", vessel.ID); count != 1 {
		t.Fatalf("got %d bindings", count)
	}
	call("POST", path+"/berth", `{"berthed":false}`, token, 200)
	absent()
	call("PUT", write, binding, token, 409)
	call("POST", path+"/berth", `{"berthed":true}`, token, 200)
	f.must(json.Unmarshal([]byte(call("GET", read, "", token, 200)), &view))
	if view.Binding != nil || view.Revision <= vessel.Revision {
		t.Fatalf("stale binding still visible: %+v", view)
	}
	call("PUT", write, binding, token, 409)
}
