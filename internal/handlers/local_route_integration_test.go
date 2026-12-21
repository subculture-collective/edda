//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/saves"
	"git.subcult.tv/subculture-collective/edda/internal/server"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/google/uuid"
	"io"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

type localRouteOpening struct{ creationProvider }

func (p *localRouteOpening) Complete(ctx context.Context, m []llm.Message, ts []llm.Tool) (*llm.Response, error) {
	r, e := p.creationProvider.Complete(ctx, m, ts)
	if e != nil {
		return r, e
	}
	if p.calls == 1 {
		r.Content = strings.Replace(r.Content, `"location_type":"city"}`, `"location_type":"city"},{"name":"Mill","description":"A private description.","location_type":"city"}`, 1)
	} else {
		r.Content = `{"narrative":"The ledger names the Mill.","choices":["Wait","Look"]}`
	}
	return r, nil
}
func TestIntegrationSignedNameOnlyLocalRoute(t *testing.T) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p := &localRouteOpening{creationProvider{t: t}}
	q := statedb.New(testPool)
	e, err := engine.New(testPool, p, config.LLMConfig{})
	must(err)
	cfg := config.Config{}
	cfg.Server.JWTSecret = "isolated-name-only-local-route"
	own, err := auth.GenerateToken(testUserID, cfg.Server.JWTSecret, time.Hour)
	must(err)
	r := server.NewRouterWithProvider(log.New(io.Discard), e, q, p, testPool, testUserID, cfg, saves.NewStore(testPool))
	call := func(method, path string, v any, status int) []byte {
		t.Helper()
		raw, err := json.Marshal(v)
		must(err)
		req := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
		req.Header.Set("Authorization", "Bearer "+own)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s %s: %d want %d: %s", method, path, rec.Code, status, rec.Body.String())
		}
		return rec.Body.Bytes()
	}
	var created struct{ Campaign struct{ ID uuid.UUID } }
	draft := json.RawMessage(`{"name":"Private one-way route","profile":{"genre":"fantasy","tone":"hopeful","themes":[]},"character_profile":{"name":"Mira","concept":"Human Fighter","background":"Soldier"},"rules_version":"srd-5.2.1","rules_mode":"crunch"}`)
	must(json.Unmarshal(call("POST", "/api/v1/campaigns/start/world", draft, 200), &created))
	c := created.Campaign.ID
	t.Cleanup(func() { _, _ = testPool.Exec(context.Background(), "DELETE FROM campaigns WHERE id=$1", c) })
	var actor, origin, dest uuid.UUID
	must(testPool.QueryRow(ctx, `SELECT id,current_location_id FROM player_characters WHERE campaign_id=$1`, c).Scan(&actor, &origin))
	must(testPool.QueryRow(ctx, `SELECT id FROM locations WHERE campaign_id=$1 AND name='Mill' AND NOT player_known AND NOT player_visited`, c).Scan(&dest))
	root := "/api/v1/campaigns/" + c.String()
	route := root + "/rulings/local-route"
	if !strings.Contains(string(call("GET", root+"/history", nil, 200)), "ledger names the Mill") {
		t.Fatal("GM name must come from the ordinary opening")
	}
	outsider, err := q.CreateUser(ctx, t.Name()+"-outsider")
	must(err)
	t.Cleanup(func() { _, _ = testPool.Exec(context.Background(), "DELETE FROM users WHERE id=$1", outsider.ID) })
	outsiderID, err := uuid.FromBytes(outsider.ID.Bytes[:])
	must(err)
	other, err := auth.GenerateToken(outsiderID, cfg.Server.JWTSecret, time.Hour)
	must(err)
	req := httptest.NewRequest("GET", route+"/availability?actor_id="+actor.String(), nil)
	req.Header.Set("Authorization", "Bearer "+other)
	blocked := httptest.NewRecorder()
	r.ServeHTTP(blocked, req)
	if blocked.Code != 404 || strings.Contains(blocked.Body.String(), origin.String()) {
		t.Fatalf("foreign route leaked: %d %s", blocked.Code, blocked.Body.String())
	}
	call("GET", route+"/availability?actor_id="+uuid.NewString(), nil, 404)
	call("GET", route+"?actor_id="+actor.String()+"&name=Unknown", nil, 404)
	var review game.LocalRouteReview
	read := func() {
		t.Helper()
		raw := call("GET", route+"?actor_id="+actor.String()+"&name="+url.QueryEscape("Mill"), nil, 200)
		if strings.Contains(string(raw), dest.String()) {
			t.Fatal("raw private destination in GM name review")
		}
		must(json.Unmarshal(raw, &review))
	}
	read()
	d := game.LocalRouteIntent{ActorID: actor, LocationID: origin, Name: "Mill", Revision: review.Revision}
	f := d
	f.Facts = json.RawMessage(`{"profile":"travel-route-v1","distance_feet":2640,"terrain":"grassland","good_road":true}`)
	call("PUT", route+"/connect", f, 409)
	call("PUT", route+"/reveal", d, 204)
	call("PUT", route+"/reveal", d, 204)
	call("PUT", route+"/connect", f, 204)
	call("PUT", route+"/connect", f, 204)
	var introduced int
	must(testPool.QueryRow(ctx, `SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND llm_response='The GM reveals the name Mill.'`, c).Scan(&introduced))
	if introduced != 1 {
		t.Fatal("reveal replay duplicated history")
	}
	var known, visited bool
	var edges int
	must(testPool.QueryRow(ctx, `SELECT player_known,player_visited,(SELECT count(*) FROM location_connections WHERE campaign_id=$1) FROM locations WHERE id=$2 AND campaign_id=$1`, c, dest).Scan(&known, &visited, &edges))
	if known || visited || edges != 0 {
		t.Fatal("authoring widened world map or simulated travel")
	}
	var a game.LocalRouteAvailability
	must(json.Unmarshal(call("GET", route+"/availability?actor_id="+actor.String(), nil, 200), &a))
	if a.ActorID != actor || a.LocationID != origin || len(a.Paces) == 0 {
		t.Fatalf("scoped affordance: %+v", a)
	}
	preview := func() game.ActionPreview {
		t.Helper()
		var p game.ActionPreview
		must(json.Unmarshal(call("GET", root+"/character/action-preview?actor_id="+actor.String()+"&kind=travel-hour&entry_id=normal", nil, 200), &p))
		return p
	}
	before := preview()
	if !before.Available || len(before.Targets) != 1 || before.Targets[0].ID != dest {
		t.Fatalf("native preview: %+v", before)
	}
	action := engine.PreparedAction{ActionID: uuid.New(), Intent: before.Intent, ExpectedRevision: before.ExpectedRevision, TargetID: dest}
	_, err = testPool.Exec(ctx, `CREATE FUNCTION fail_local_arrival() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.player_input LIKE 'Confirm % travel-hour' THEN RAISE EXCEPTION 'injected local arrival history failure'; END IF; RETURN NEW; END; $$;
    CREATE TRIGGER fail_local_arrival BEFORE INSERT ON session_logs FOR EACH ROW EXECUTE FUNCTION fail_local_arrival()`)
	must(err)
	call("POST", root+"/action/confirm", action, 500)
	_, err = testPool.Exec(ctx, `DROP TRIGGER fail_local_arrival ON session_logs; DROP FUNCTION fail_local_arrival()`)
	must(err)
	var preArrival uuid.UUID
	must(testPool.QueryRow(ctx, `SELECT current_location_id FROM player_characters WHERE id=$1`, actor).Scan(&preArrival))
	must(testPool.QueryRow(ctx, `SELECT player_known,player_visited FROM locations WHERE id=$1`, dest).Scan(&known, &visited))
	if preArrival != origin || known || visited {
		t.Fatal("failed native arrival persisted")
	}
	first := call("POST", root+"/action/confirm", action, 200)
	if !jsonEqual(t, first, call("POST", root+"/action/confirm", action, 200)) {
		t.Fatal("exact arrival replay drifted")
	}
	var current uuid.UUID
	must(testPool.QueryRow(ctx, `SELECT p.current_location_id,l.player_known,l.player_visited FROM player_characters p JOIN locations l ON l.id=p.current_location_id WHERE p.id=$1`, actor).Scan(&current, &known, &visited))
	if current != dest || !known || !visited {
		t.Fatal("native arrival did not make normal discovery")
	}
	call("PUT", route+"/connect", f, 404)
	stale := action
	stale.ActionID = uuid.New()
	call("POST", root+"/action/confirm", stale, 409)
	after := preview()
	if after.Available || len(after.Targets) != 0 {
		t.Fatalf("one way offered implicit return: %+v", after)
	}
}
