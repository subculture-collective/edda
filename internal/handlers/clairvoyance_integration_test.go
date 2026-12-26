//go:build integration

package handlers_test

import (
	"context"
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
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIntegrationClairvoyanceFixedSensor(t *testing.T) {
	f := newCoverage5Table(t, srd521.ClairvoyanceSpell)
	ctx := context.Background()
	eng := f.featureEngine()
	seeing := castIntent("clairvoyance:seeing", 3)
	hearing := castIntent("clairvoyance:hearing", 3)
	f.refused(seeing, "needs a glass eye")
	var remote, known, door uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'PRIVATE VAULT','room') RETURNING id`, f.campaign).Scan(&remote))
	f.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,location_type,player_known,player_visited) VALUES($1,'Known distant grove','room',true,true) RETURNING id`, f.campaign).Scan(&known))
	facts := map[string]any{"profile": "ordinary-door-v1", "actor_id": f.actor, "hidden": false, "state": "closed", "locked": false, "distance_feet": 5}
	f.must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,hp,location_id,properties) VALUES($1,'Known closed door',1,$2,jsonb_build_object('srd521_door',$3::jsonb)) RETURNING id`, f.campaign, f.location(), encodeJSON(t, facts)).Scan(&door))
	f.exec(`UPDATE session_logs SET npcs_involved=array_append(npcs_involved,$2) WHERE campaign_id=$1 AND turn_number=1`, f.campaign, door)
	distance := 6
	r := srd521.ClairvoyanceRuling{Profile: "clairvoyance-location-v1", CasterLocation: f.location(), Destination: remote, DistanceFeet: &distance, Familiarity: "obvious-behind-door", Door: door}
	// The source cannot invent a remote location connection.
	if err := eng.SetClairvoyanceRuling(ctx, f.campaign, testUserID, f.actor, r); err == nil {
		t.Fatal("unconnected location accepted")
	}
	f.exec(`INSERT INTO location_connections(campaign_id,from_location_id,to_location_id,description) VALUES($1,$2,$3,'Behind the door')`, f.campaign, f.location(), remote)
	routerFor := func(user uuid.UUID) http.Handler {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		owner := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		action := &handlers.ActionHandlers{Engine: eng, Queries: q, Logger: logger}
		character := &handlers.CharacterHandlers{Queries: q, Logger: logger}
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(user).Authenticate)
		router.Route("/campaigns/{id}", func(r chi.Router) {
			routes := owner.CampaignRoutes(r)
			routes.Put("/character/clairvoyance", handlers.AnyRulesWrite, action.SetClairvoyanceRuling)
			routes.Get("/character", character.GetCharacter)
			routes.Get("/action", action.GetActionReceipt)
		})
		return router
	}
	call := func(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body)))
		return rec
	}
	owner, foreign := routerFor(testUserID), routerFor(uuid.New())
	body := string(encodeJSON(t, map[string]any{"actor_id": f.actor, "ruling": r}))
	if rec := call(foreign, "PUT", "/character/clairvoyance", body); rec.Code < 400 {
		t.Fatal("foreign ruling accepted")
	}
	if rec := call(owner, "PUT", "/character/clairvoyance", body); rec.Code != 204 {
		t.Fatalf("owner ruling %d %s", rec.Code, rec.Body)
	}
	f.refused(seeing, "at 100 GP or more")
	item := func(id string, q, gp int) uuid.UUID {
		var key uuid.UUID
		f.must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,$3,'misc','common',$4,jsonb_build_object('srd521_id',$3::text,'value_gp',$5::int)) RETURNING id`, f.campaign, f.actor, id, q, gp).Scan(&key))
		return key
	}
	item("glass-eye", 1, 99)
	item("glass-eye", 2, 100)
	horn := item("jeweled-horn", 1, 100)
	f.refused(seeing, "sk the storyteller")
	eye := item("glass-eye", 1, 100)
	if p := f.previewIntent(castIntent("clairvoyance:move", 3)); p.Available {
		t.Fatal("moving sensor offered")
	}
	bad := r
	tooFar := 5281
	bad.DistanceFeet = &tooFar
	if err := eng.SetClairvoyanceRuling(ctx, f.campaign, testUserID, f.actor, bad); err == nil {
		t.Fatal("5281 feet accepted")
	}
	bad = r
	bad.Familiarity = "seen"
	bad.Door = uuid.Nil
	if err := eng.SetClairvoyanceRuling(ctx, f.campaign, testUserID, f.actor, bad); err == nil {
		t.Fatal("unknown location treated as familiar")
	}
	p := f.previewIntent(seeing)
	if !p.Available {
		t.Fatalf("long cast %+v", p)
	}
	before := campaignSnapshot(t, f.campaign)
	terminal, err := eng.PreviewSpellCohort(engine.WithActor(ctx, f.actor), f.campaign, "clairvoyance:seeing", 3)
	if err != nil || !terminal.Available || terminal.ExpectedRevision != p.ExpectedRevision || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("terminal %+v %v", terminal, err)
	}
	if raw := string(encodeJSON(t, p)); strings.Contains(raw, remote.String()) || strings.Contains(raw, "PRIVATE VAULT") {
		t.Fatal("preview exposed hidden location")
	}
	npcsBefore := f.number(`SELECT count(*) FROM npcs WHERE campaign_id=$1`, f.campaign)
	itemsBefore := f.number(`SELECT count(*) FROM items WHERE campaign_id=$1`, f.campaign)
	req := f.request(p, f.actor)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if receipt.After == nil || receipt.TimeAfter-receipt.TimeBefore != 600 || receipt.After.ExpiresAt-receipt.TimeAfter != 600 || receipt.SlotLevel != 3 || !strings.Contains(receipt.Results[0].Outcome, "fixed invisible") {
		t.Fatalf("receipt %+v", receipt)
	}
	if f.number(`SELECT quantity FROM items WHERE id=$1`, eye) != 1 || f.number(`SELECT quantity FROM items WHERE id=$1`, horn) != 1 {
		t.Fatal("focus consumed")
	}
	read := func(now int) *srd521.ClairvoyanceSensor {
		var stats []byte
		f.must(testPool.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&stats))
		s, err := srd521.DecodeClairvoyanceSensor(stats, f.actor, f.concentrationOf(), now)
		f.must(err)
		return s
	}
	if f.number(`SELECT count(*) FROM npcs WHERE campaign_id=$1`, f.campaign) != npcsBefore || f.number(`SELECT count(*) FROM items WHERE campaign_id=$1`, f.campaign) != itemsBefore {
		t.Fatal("sensor became attackable/transferable entity")
	}
	sensor := read(receipt.TimeAfter)
	if sensor == nil || sensor.Destination != remote || sensor.Mode != "seeing" || sensor.Cast != req.ActionID {
		t.Fatalf("sensor %+v", sensor)
	}
	if read(receipt.TimeAfter+600) != nil {
		t.Fatal("sensor survived expiry")
	}
	// New ruling cannot move the live sensor; only a new actual cast replaces it.
	limit := 5280
	newR := srd521.ClairvoyanceRuling{Profile: r.Profile, CasterLocation: f.location(), Destination: known, DistanceFeet: &limit, Familiarity: "visited"}
	f.must(eng.SetClairvoyanceRuling(ctx, f.campaign, testUserID, f.actor, newR))
	if got := read(receipt.TimeAfter); got == nil || got.Destination != remote {
		t.Fatal("live sensor moved with ruling")
	}
	for _, path := range []string{"/character", "/action?action_id=" + req.ActionID.String()} {
		rec := call(owner, "GET", path, "")
		if rec.Code != 200 || strings.Contains(rec.Body.String(), remote.String()) || strings.Contains(rec.Body.String(), "PRIVATE VAULT") {
			t.Fatalf("private state exposed %s %d", path, rec.Code)
		}
	}
	if n := f.number(`SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND (llm_response LIKE '%PRIVATE VAULT%' OR tool_calls::text LIKE '%'||$2||'%')`, f.campaign, remote.String()); n != 0 {
		t.Fatal("history exposed private location")
	}
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.EndConcentration}), uuid.Nil))
	if read(receipt.TimeAfter) != nil {
		t.Fatal("dismissed sensor alive")
	}
	p = f.previewIntent(hearing)
	if !p.Available {
		t.Fatalf("hearing %+v", p)
	}
	second := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, f.actor)))
	if got := read(second.TimeAfter); got == nil || got.Mode != "hearing" || got.Destination != known {
		t.Fatalf("second sensor %+v", got)
	}
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.LongRest}), uuid.Nil))
	now, err := game.ReadSpellClock(ctx, testPool, f.campaign)
	f.must(err)
	if now < second.TimeAfter+600 || read(now) != nil {
		t.Fatal("sensor survived actual elapsed time")
	}
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(seeing, "casting")
}
