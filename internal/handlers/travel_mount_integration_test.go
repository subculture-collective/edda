//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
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
	"sync"
	"testing"
)

func TestIntegrationTravelMountBindingRest(t *testing.T) {
	ctx := context.Background()
	c := newClassTable(t, "barbarian5_fast_movement.json", 4, 41, 2700, nil)
	c.exec(`UPDATE player_characters SET stats=stats||'{"srd521_size":"medium"}' WHERE id=$1`, c.actor)
	c.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second)VALUES($1,1,8,0,0) ON CONFLICT(campaign_id) DO UPDATE SET day=1,hour=8,minute=0,second=0`, c.campaign)
	horse := c.foe(5, "none")
	_, rev, err := srd521.FormRecord(srd521.RidingHorseForm)
	c.must(err)
	form, err := srd521.NewFormSnapshot(srd521.RidingHorseForm, rev, "large")
	c.must(err)
	facts, err := json.Marshal(combat.HorseFacts{Form: form, Willing: true, Anatomy: true})
	c.must(err)
	c.exec(`UPDATE npcs SET hp=$3,name='Chestnut',properties=jsonb_set(properties,'{srd521_target}',(properties->'srd521_target')||jsonb_build_object('side','ally','riding_horse',$2::jsonb,'encounter_group','yard')) WHERE id=$1`, horse, facts, form.HP)
	e := c.engine()
	animal, err := e.DeclareTransport(ctx, c.campaign, testUserID, srd521.TransportAnimal, engine.TransportDeclaration{ActorID: c.actor, Name: "Owned Chestnut", Row: "horse-riding"})
	c.must(err)
	scene := func() *game.RulingScene {
		s, err := e.RulingScene(ctx, c.campaign, testUserID, c.actor)
		c.must(err)
		return s
	}
	if scene().TravelMount != nil {
		t.Fatal("encounter fact alone created travel permission")
	}
	party, err := e.DeclareTravelParty(ctx, c.campaign, testUserID, engine.TravelPartyDeclaration{Actor: c.actor, Location: c.location, Members: []uuid.UUID{c.actor}})
	c.must(err)
	if party == nil {
		t.Fatal("party missing")
	}
	get := func() *game.MountPlan {
		p := scene().TravelMount
		if p == nil {
			t.Fatal("actual mount choices unavailable")
		}
		return p
	}
	p := get()
	if len(p.Horses) != 1 || p.Horses[0].ID != horse || len(p.Animals) != 1 || p.Animals[0].ID != animal.ID || p.Binding != nil || p.CanRest {
		t.Fatalf("actual choices %+v", p)
	}
	yes := true
	decl := game.MountDeclaration{Event: uuid.New(), Actor: c.actor, Location: c.location, Revision: p.Revision, Kind: "bind", Animal: &animal.ID, Horse: &horse, SameMount: &yes}
	refusal := func(d game.MountDeclaration) {
		t.Helper()
		before := campaignSnapshot(t, c.campaign)
		if _, err := e.DeclareTravelMount(ctx, c.campaign, testUserID, d); err == nil {
			t.Fatal("invalid mount action accepted", d)
		}
		if before != campaignSnapshot(t, c.campaign) {
			t.Fatal("mount refusal mutated campaign")
		}
	}
	if _, err := e.DeclareTravelMount(ctx, c.campaign, uuid.New(), decl); err == nil {
		t.Fatal("foreign owner")
	}
	wrong := decl
	wrong.SameMount = nil
	refusal(wrong)
	wrong = decl
	wrong.Revision = "stale"
	refusal(wrong)
	c.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,hidden}','true') WHERE id=$1`, horse)
	if scene().TravelMount != nil {
		t.Fatal("hidden Horse exposed")
	}
	refusal(decl)
	c.exec(`UPDATE npcs SET properties=properties#-'{srd521_target,hidden}' WHERE id=$1`, horse)
	c.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,line_of_sight}','false') WHERE id=$1`, horse)
	if scene().TravelMount != nil {
		t.Fatal("inaccessible Horse exposed")
	}
	refusal(decl)
	c.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,line_of_sight}','true') WHERE id=$1`, horse)
	decl.Revision = get().Revision
	for _, stage := range [][2]string{{"srd521_travel_mount_bindings", "INSERT"}, {"srd521_travel_mount_events", "INSERT"}, {"session_logs", "INSERT"}} {
		restore := rejectWrite(t, stage[0], stage[1])
		refusal(decl)
		restore()
		if get().Binding != nil {
			t.Fatal("failed binding persisted")
		}
	}
	bound, err := e.DeclareTravelMount(ctx, c.campaign, testUserID, decl)
	c.must(err)
	if bound.Binding.Horse != horse || bound.Binding.Animal != animal.ID || bound.TimeAfter != 28800 || bound.Binding.RestID != nil {
		t.Fatal("binding invented rest", bound)
	}
	repeat, err := e.DeclareTravelMount(ctx, c.campaign, testUserID, decl)
	c.must(err)
	if !jsonEqual(t, bound, repeat) {
		t.Fatal("bind replay")
	}
	p = get()
	if !p.CanRest || p.RestVerified || p.Binding == nil {
		t.Fatal("bound rest not ready", p)
	}
	wrong = decl
	wrong.Event = uuid.New()
	wrong.Revision = p.Revision
	refusal(wrong)
	rest := game.MountDeclaration{Event: uuid.New(), Actor: c.actor, Location: c.location, Revision: p.Revision, Kind: "rest", Uninterrupted: &yes}
	wrong = rest
	wrong.Uninterrupted = nil
	refusal(wrong)
	for _, stage := range [][2]string{{"srd521_travel_mount_bindings", "UPDATE"}, {"campaign_time", "UPDATE"}, {"srd521_travel_mount_events", "INSERT"}, {"session_logs", "INSERT"}} {
		restore := rejectWrite(t, stage[0], stage[1])
		refusal(rest)
		restore()
		p = get()
		if p.Binding.RestID != nil || p.RestVerified || p.Now != 28800 {
			t.Fatal("failed rest left proof or clock change", p)
		}
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := c.engine().DeclareTravelMount(ctx, c.campaign, testUserID, rest)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	wins := 0
	for err := range results {
		if err == nil {
			wins++
		} else if !errors.Is(err, engine.ErrTurnInProgress) {
			c.must(err)
		}
	}
	if wins == 0 {
		t.Fatal("no actual rest commit")
	}
	rested, err := e.DeclareTravelMount(ctx, c.campaign, testUserID, rest)
	c.must(err)
	p = get()
	if rested.TimeBefore != 28800 || rested.TimeAfter != 32400 || p.Now != 32400 || !p.RestVerified || p.Binding.RestID == nil || *p.Binding.RestID != rest.Event {
		t.Fatal("wrong rest clock", rested, p)
	}
	var hp int
	c.must(testPool.QueryRow(ctx, `SELECT hp FROM npcs WHERE id=$1`, horse).Scan(&hp))
	if hp != form.HP {
		t.Fatal("rest invented horse healing")
	}
	if again, err := e.DeclareTravelMount(ctx, c.campaign, testUserID, rest); err != nil || !jsonEqual(t, again, rested) || get().Now != 32400 {
		t.Fatal("rest replay advanced clock")
	}
	// Actual rest record is consumed only by an independently implemented
	// future mounted route, never an inferred encounter-control permission.
	broken := rest
	broken.Uninterrupted = nil
	refusal(broken)
	queries := statedb.New(testPool)
	logger := log.New(io.Discard)
	call := func(owner uuid.UUID, body string, want int) {
		t.Helper()
		rr := chi.NewRouter()
		rr.Use(auth.NewNoOpMiddleware(owner).Authenticate)
		handler := &handlers.CampaignHandlers{Queries: queries, Logger: logger}
		action := &handlers.ActionHandlers{Queries: queries, Logger: logger, Engine: e}
		rr.Route("/campaigns/{id}", func(r chi.Router) {
			handler.CampaignRoutes(r).Post("/rulings/travel-mount", handlers.AnyRulesWrite, action.DeclareTravelMount)
		})
		res := httptest.NewRecorder()
		rr.ServeHTTP(res, httptest.NewRequest(http.MethodPost, "/campaigns/"+c.campaign.String()+"/rulings/travel-mount", strings.NewReader(body)))
		if res.Code != want {
			t.Fatalf("HTTP %d != %d: %s", res.Code, want, res.Body.String())
		}
	}
	raw, err := json.Marshal(rest)
	c.must(err)
	call(testUserID, string(raw), 200)
	call(uuid.New(), string(raw), 404)
	call(testUserID, strings.TrimSuffix(string(raw), "}")+`,"rest_hours":8}`, 422)
	c.exec(`UPDATE campaign_time SET hour=23 WHERE campaign_id=$1`, c.campaign)
	if p = get(); p.CanRest {
		t.Fatal("midnight crossing offered")
	}
	c.exec(`UPDATE npcs SET hp=12 WHERE id=$1`, horse)
	if scene().TravelMount != nil {
		t.Fatal("unsupported wounded horse rest offered")
	}
}
