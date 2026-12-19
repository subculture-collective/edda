//go:build integration

package handlers_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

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

func TestIntegrationDimensionDoorCollisionProof(t *testing.T) {
	f := newSorcererTable(t, 9)
	f.entitleCasting([]string{srd521.DimensionDoorSpell}, nil)
	ctx := t.Context()
	en := f.featureEngine()
	active := engine.WithActor(ctx, f.actor)
	origin := f.location()
	newLocation := func(name string) uuid.UUID {
		var id uuid.UUID
		f.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,player_known) VALUES($1,$2,true) RETURNING id`, f.campaign, name).Scan(&id))
		return id
	}
	first, second, other := newLocation("First Exact Point"), newLocation("Second Exact Point"), newLocation("Unentered Nearby Point")
	var buddy uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,experience,status,current_location_id,abilities) SELECT campaign_id,user_id,'Companion',stats,hp,max_hp,level,experience,'active',current_location_id,abilities FROM player_characters WHERE id=$1 RETURNING id`, f.actor).Scan(&buddy))
	newObject := func(name string, at uuid.UUID) uuid.UUID {
		facts := map[string]any{"profile": "object-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": at, "hidden": true, "distance_feet": 5, "line_of_sight": false, "cover": "none", "armor_class": 15, "flammable": false, "attended": false}
		var id uuid.UUID
		f.must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,location_id,alive,properties) VALUES($1,$2,$3,true,jsonb_build_object('srd521_object',$4::jsonb)) RETURNING id`, f.campaign, name, at, encodeJSON(t, facts)).Scan(&id))
		f.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) SELECT $1,COALESCE(MAX(turn_number),0)+1,'map','meta','A site was surveyed.',ARRAY[$2]::uuid[] FROM session_logs WHERE campaign_id=$1`, f.campaign, id)
		return id
	}
	rawPC := func(id uuid.UUID) (uuid.UUID, int) {
		var at uuid.UUID
		var hp int
		f.must(testPool.QueryRow(ctx, `SELECT current_location_id,hp FROM player_characters WHERE id=$1`, id).Scan(&at, &hp))
		return at, hp
	}
	yes, no := true, false
	freeSurvey := &srd521.DoorObjectFill{Complete: &no, Objects: []uuid.UUID{}}
	down, near := srd521.DoorVector{0, 0, -200}, srd521.DoorVector{5, 0, 0}
	cast := castIntent(srd521.DimensionDoorSpell, 4)
	offer := srd521.DimensionDoorRuling{Actor: f.actor, Origin: origin, Arrival: first, Mode: "mapped", Offset: &down, Fill: freeSurvey,
		Companion: &srd521.DimensionDoorCompanion{Actor: buddy, Arrival: second, FromCaster: &near, FromArrival: &near, Fill: freeSurvey}}
	routerFor := func(user uuid.UUID) http.Handler {
		q, logger := statedb.New(testPool), log.New(io.Discard)
		h := &handlers.ActionHandlers{Queries: q, Logger: logger, Engine: en}
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(user).Authenticate)
		router.Route("/campaigns/{id}", func(r chi.Router) {
			routes := (&handlers.CampaignHandlers{Queries: q, Logger: logger}).CampaignRoutes(r)
			routes.Post("/rulings/dimension-door", handlers.AnyRulesWrite, h.DeclareDimensionDoor)
			routes.Get("/action", h.GetActionReceipt)
		})
		return router
	}
	call := func(router http.Handler, method, path string, input any) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		raw, _ := json.Marshal(input)
		router.ServeHTTP(rec, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, bytes.NewReader(raw)))
		return rec
	}
	owner, foreign := routerFor(testUserID), routerFor(uuid.New())
	declare := func(d srd521.DimensionDoorRuling) (uuid.UUID, error) {
		_, actor, err := game.ReadActionSnapshot(ctx, testPool, f.campaign, f.actor, testUserID, false)
		f.must(err)
		d.Revision = game.DoorPose(actor)
		return en.DeclareDimensionDoor(ctx, f.campaign, testUserID, d)
	}
	_, actual, err := game.ReadActionSnapshot(ctx, testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	offer.Revision = game.DoorPose(actual)
	rulePath := "/rulings/dimension-door"
	if rec := call(foreign, "POST", rulePath, offer); rec.Code < 400 {
		t.Fatalf("foreign surveyed declaration: %d", rec.Code)
	}
	if rec := call(owner, "POST", rulePath, offer); rec.Code != 204 {
		t.Fatalf("surveyed declaration: %d %s", rec.Code, rec.Body)
	}
	_, actual, err = game.ReadActionSnapshot(ctx, testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	rule, ok := game.ReadDoorOffer(actual)
	if !ok {
		t.Fatal("survey not persisted")
	}
	id := rule.ID
	f.refused(cast, "separately accept")
	f.must(en.ConsentDimensionDoor(ctx, f.campaign, testUserID, buddy, f.actor, id, true))
	empty := f.previewIntent(cast)
	if !empty.Available {
		t.Fatalf("empty preview: %+v", empty)
	}
	var blocker uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,location_id,alive,hp,properties) VALUES($1,'Secret Creature',$2,true,35, '{"srd521_target":{"hidden":true}}') RETURNING id`, f.campaign, second).Scan(&blocker))
	occupied, err := en.PreviewSpellCohort(active, f.campaign, srd521.DimensionDoorSpell, 4)
	f.must(err)
	jsonEmpty, _ := json.Marshal(empty)
	jsonOccupied, _ := json.Marshal(occupied)
	if string(jsonEmpty) != string(jsonOccupied) || strings.Contains(string(jsonOccupied), blocker.String()) || strings.Contains(string(jsonOccupied), "Secret Creature") {
		t.Fatalf("preview differed on hidden occupancy: %s / %s", jsonEmpty, jsonOccupied)
	}
	req := f.request(empty, f.actor)
	faces := []int{1, 2, 3, 4, 5, 6, 5, 6}
	_, casterBefore := rawPC(f.actor)
	_, buddyBefore := rawPC(buddy)
	f.rollsBack(req, faces, [2]string{"player_characters", "UPDATE"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
	req, result := f.races(req, faces...)
	rc := receiptAs[srd521.CohortCastReceipt](t, result)
	proof := rc.DimensionDoor
	if rc.SlotLevel != 4 || rc.SlotsBefore-rc.SlotsAfter != 1 || rc.TimeAfter != rc.TimeBefore || proof == nil || !proof.Failed || len(proof.Collision) != 2 ||
		!slices.Equal(proof.Collision[0].Rolled.Dice, faces[:4]) || !slices.Equal(proof.Collision[1].Rolled.Dice, faces[4:]) ||
		proof.Collision[0].Rolled.Type != "force" || proof.Collision[1].Rolled.Type != "force" || proof.Collision[1].Taken != nil {
		t.Fatalf("not exact two-packet private receipt: %+v", rc)
	}
	if at, hp := rawPC(f.actor); at != origin || hp != casterBefore-10 {
		t.Fatalf("caster moved or damage mismatched %v %d", at, hp)
	}
	if at, hp := rawPC(buddy); at != origin || hp != buddyBefore-22 {
		t.Fatalf("companion moved or damage mismatched %v %d", at, hp)
	}
	if f.number(`SELECT hp FROM npcs WHERE id=$1`, blocker) != 35 {
		t.Fatal("obstruction was damaged")
	}
	if first == other || second == other {
		t.Fatal("fixture positions are not distinct")
	}
	var public string
	f.must(testPool.QueryRow(ctx, `SELECT llm_response||tool_calls::text FROM session_logs WHERE campaign_id=$1 ORDER BY turn_number DESC LIMIT 1`, f.campaign).Scan(&public))
	private, _ := json.Marshal(rc)
	if !strings.Contains(public, "Dimension Door confirmed") || strings.Contains(public, "4d6") || strings.Contains(public, buddy.String()) ||
		strings.Contains(public, blocker.String()) || strings.Contains(string(private), "Secret Creature") || strings.Contains(string(private), blocker.String()) {
		t.Fatalf("hidden obstruction disclosure: %s / %s", public, private)
	}
	f.replays(req, result)
	receiptPath := "/action?action_id=" + req.ActionID.String()
	if rec := call(owner, "GET", receiptPath, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "No traveler moved") || strings.Contains(rec.Body.String(), blocker.String()) {
		t.Fatalf("owner reconnect: %d %s", rec.Code, rec.Body)
	}
	if rec := call(foreign, "GET", receiptPath, nil); rec.Code < 400 {
		t.Fatalf("foreign private receipt: %d", rec.Code)
	}

	f.exec(`UPDATE npcs SET location_id=$2,updated_at=clock_timestamp() WHERE id=$1`, blocker, other)
	secret := newObject("Secret Filling Object", first)
	secondBlock := newObject("Second Filling Object", first)
	otherObject := newObject("Wrong Exact Point", other)
	offer.Companion = nil
	offer.Fill = &srd521.DoorObjectFill{Complete: &yes, Objects: []uuid.UUID{otherObject}}
	if _, err := declare(offer); err == nil {
		t.Fatal("foreign geometry was accepted")
	}
	offer.Fill = &srd521.DoorObjectFill{Complete: &yes, Objects: []uuid.UUID{}}
	if _, err := declare(offer); err == nil {
		t.Fatal("phantom full cover was accepted")
	}
	offer.Fill = &srd521.DoorObjectFill{Complete: &yes, Objects: []uuid.UUID{secret, secondBlock}}
	_, err = declare(offer)
	f.must(err)
	solo := castIntent(srd521.DimensionDoorSpell, 5)
	soloPrep := f.previewIntent(solo)
	stale := f.request(soloPrep, f.actor)
	f.exec(`UPDATE npcs SET location_id=$2,updated_at=clock_timestamp() WHERE id=$1`, secret, other)
	if _, err := en.ConfirmAction(ctx, f.campaign, stale); err == nil {
		t.Fatal("stale object proof used")
	}
	f.exec(`UPDATE npcs SET location_id=$2,updated_at=clock_timestamp() WHERE id=$1`, secret, first)
	_, err = declare(offer)
	f.must(err)
	soloPrep = f.previewIntent(solo)
	_, casterBefore = rawPC(f.actor)
	one := f.roll(f.request(soloPrep, f.actor), 6, 1, 6, 1)
	single := receiptAs[srd521.CohortCastReceipt](t, one)
	if single.DimensionDoor == nil || !single.DimensionDoor.Failed || len(single.DimensionDoor.Collision) != 1 || single.DimensionDoor.Collision[0].Rolled.Total != 14 {
		t.Fatalf("bad fully filled solo resolution: %+v", single)
	}
	if at, hp := rawPC(f.actor); at != origin || hp != casterBefore-14 {
		t.Fatal("solo full object teleport/damage incorrect")
	}
	f.exec(`INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,experience,status,current_location_id,abilities)
	 SELECT campaign_id,user_id,'Saved Dead PC',stats||'{"srd521_death_saves":{"failures":3,"dead":true}}'::jsonb,0,max_hp,level,experience,'active',$2,abilities FROM player_characters WHERE id=$1`, f.actor, first)
	f.exec(`UPDATE npcs SET location_id=$2,updated_at=clock_timestamp() WHERE id=ANY($1)`, []uuid.UUID{secret, secondBlock}, other)
	partialObject := newObject("Secret Low Object", first)
	offer.Fill = &srd521.DoorObjectFill{Complete: &no, Objects: []uuid.UUID{partialObject}}
	_, err = declare(offer)
	f.must(err)
	partialPrep := f.previewIntent(cast)
	if !slices.Equal(soloPrep.Options, partialPrep.Options) || soloPrep.Available != partialPrep.Available {
		t.Fatal("object fullness leaked in preview")
	}
	partial := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(partialPrep, f.actor)))
	fullRaw, _ := json.Marshal(single)
	partialRaw, _ := json.Marshal(partial)
	if strings.Contains(string(fullRaw), secret.String()) || strings.Contains(string(partialRaw), partialObject.String()) || strings.Contains(string(fullRaw), "Secret Filling Object") {
		t.Fatal("physical object's identity leaked")
	}
	if partial.DimensionDoor == nil || partial.DimensionDoor.Failed || len(partial.DimensionDoor.Collision) != 0 {
		t.Fatal("partial obstruction should not damage")
	}
	if at, hp := rawPC(f.actor); at != first || hp != casterBefore-14 {
		t.Fatalf("partial point not reached: %v %d", at, hp)
	}
	if at, hp := rawPC(buddy); at != origin || hp != buddyBefore-22 {
		t.Fatal("solo affected companion")
	}
}
