//go:build integration

package handlers_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func testVesselDeckhandAssignment(t *testing.T, f *coinFixture, token string, npc, payment uuid.UUID, router http.Handler) {
	t.Helper()
	e := f.engine()
	declare := func(name string) *game.Transport {
		t.Helper()
		v, err := e.DeclareTransport(t.Context(), f.campaign, testUserID, srd521.TransportVessel, engine.TransportDeclaration{ActorID: f.actor, Name: name, Row: "rowboat"})
		f.must(err)
		v, err = e.SetVesselBerth(t.Context(), f.campaign, testUserID, v.ID, game.VesselBerth{Berthed: true})
		f.must(err)
		_, err = e.BindVesselBerthLocation(t.Context(), f.campaign, testUserID, v.ID, engine.VesselBerthBinding{ActorID: f.actor, LocationID: f.market, Revision: v.Revision})
		f.must(err)
		return v
	}
	v, other := declare("First vessel"), declare("Other vessel")
	call := func(method string, vessel uuid.UUID, req *engine.VesselDeckhandRequest, credential string, want int) string {
		t.Helper()
		path := fmt.Sprintf("/campaigns/%s/transport/vessels/%s/deckhands", f.campaign, vessel)
		var b []byte
		if req != nil {
			var err error
			b, err = json.Marshal(req)
			f.must(err)
		} else {
			path += "?actor_id=" + f.actor.String()
		}
		r := httptest.NewRequest(method, path, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		if credential != "" {
			r.Header.Set("Authorization", "Bearer "+credential)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want || strings.Contains(w.Body.String(), npc.String()) || strings.Contains(w.Body.String(), "rate_cp") {
			t.Fatalf("%s %d (want %d): %s", method, w.Code, want, w.Body)
		}
		if want == 200 && w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("missing private cache policy")
		}
		return w.Body.String()
	}
	id := uuid.New()
	r := engine.VesselDeckhandRequest{ActorID: f.actor, SceneID: f.market, Revision: v.Revision, PaymentID: payment, EventID: id, AssignmentID: id}
	call("GET", v.ID, nil, "", 401)
	var view engine.VesselDeckhandList
	f.must(json.Unmarshal([]byte(call("GET", v.ID, nil, token, 200)), &view))
	if view.Scope == nil || *view.Scope != (engine.VesselDeckhandScope{VesselID: v.ID, ActorID: f.actor, SceneID: f.market, Revision: v.Revision}) ||
		len(view.Deckhands) != 1 || view.Deckhands[0].PaymentID != payment || view.Deckhands[0].AssignmentID != nil {
		t.Fatalf("missing exact scoped private eligible offer: %+v", view)
	}
	wrong := r
	wrong.PaymentID = uuid.New()
	call("PUT", v.ID, &wrong, token, 404)
	before := f.snapshot()
	history := f.history()
	call("PUT", v.ID, &r, token, 200)
	call("PUT", v.ID, &r, token, 200)
	if f.snapshot() != before || f.history() != history {
		t.Fatal("assignment touched shared state or history")
	}
	if out := call("GET", v.ID, nil, token, 200); !strings.Contains(out, id.String()) {
		t.Fatalf("missing exact active assignment: %s", out)
	}
	rival := r
	rival.EventID = uuid.New()
	rival.AssignmentID = rival.EventID
	rival.Revision = other.Revision
	call("PUT", other.ID, &rival, token, 409)
	if count := f.count("SELECT count(*) FROM srd521_vessel_deckhand_assignments WHERE campaign_id=$1", f.campaign); count != 1 {
		t.Fatalf("assignment duplicated: %d", count)
	}
	// A moved actor must not see or silently revive the exact older assignment.
	otherScene := f.location("Other dock")
	_, err := testPool.Exec(t.Context(), `UPDATE player_characters SET current_location_id=$1,updated_at=clock_timestamp() WHERE id=$2`, otherScene, f.actor)
	f.must(err)
	if out := strings.TrimSpace(call("GET", v.ID, nil, token, 200)); out != `{"scope":null,"deckhands":[]}` {
		t.Fatalf("previous scene appeared: %s", out)
	}
	_, err = testPool.Exec(t.Context(), `UPDATE player_characters SET current_location_id=$1,updated_at=clock_timestamp() WHERE id=$2`, f.market, f.actor)
	f.must(err)
	f.must(json.Unmarshal([]byte(call("GET", v.ID, nil, token, 200)), &view))
	if view.Scope == nil || len(view.Deckhands) != 0 {
		t.Fatal("older assignment revived")
	}
	_, err = e.SetVesselBerth(t.Context(), f.campaign, testUserID, v.ID, game.VesselBerth{Berthed: false})
	f.must(err)
	if out := strings.TrimSpace(call("GET", v.ID, nil, token, 200)); out != `{"scope":null,"deckhands":[]}` {
		t.Fatalf("stale assignment: %s", out)
	}
	withdraw := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/campaigns/%s/transport/records/%s", f.campaign, v.ID), nil)
	withdraw.Header.Set("Authorization", "Bearer "+token)
	withdrawn := httptest.NewRecorder()
	router.ServeHTTP(withdrawn, withdraw)
	if withdrawn.Code != http.StatusNoContent {
		t.Fatalf("native withdrawal: %d %s", withdrawn.Code, withdrawn.Body.String())
	}
	call("GET", v.ID, nil, token, 404)
	call("PUT", v.ID, &r, token, 404)
	release := r
	release.EventID = uuid.New()
	wrongRelease := release
	wrongRelease.SceneID = uuid.New()
	call("DELETE", v.ID, &wrongRelease, token, 404)
	wrongRelease = release
	wrongRelease.ActorID = uuid.New()
	call("DELETE", v.ID, &wrongRelease, token, 404)
	call("DELETE", v.ID, &release, "", 401)
	withdrawnState := f.snapshot()
	call("DELETE", v.ID, &release, token, 200)
	call("DELETE", v.ID, &release, token, 200)
	if f.snapshot() != withdrawnState {
		t.Fatal("historical release altered shared state")
	}
	call("PUT", other.ID, &rival, token, 200)
	if out := call("GET", other.ID, nil, token, 200); !strings.Contains(out, rival.AssignmentID.String()) {
		t.Fatalf("explicit reassignment failed: %s", out)
	}
	f.setDay(3)
	f.must(json.Unmarshal([]byte(call("GET", other.ID, nil, token, 200)), &view))
	if view.Scope == nil || view.Scope.VesselID != other.ID || len(view.Deckhands) != 0 {
		t.Fatal("expired agreement remained eligible")
	}
	expired := rival
	expired.EventID = uuid.New()
	expired.AssignmentID = expired.EventID
	call("PUT", other.ID, &expired, token, 404)
}
