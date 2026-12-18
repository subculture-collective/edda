//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"strings"
	"sync"
	"testing"
)

func TestIntegrationMountedTravelHour(t *testing.T) {
	ctx := context.Background()
	c := newClassTable(t, "barbarian5_fast_movement.json", 4, 41, 2700, nil)
	c.exec(`UPDATE player_characters SET stats=stats||'{"srd521_size":"medium"}' WHERE id=$1`, c.actor)
	c.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second)VALUES($1,1,8,0,0) ON CONFLICT(campaign_id) DO UPDATE SET day=1,hour=8,minute=0,second=0`, c.campaign)
	c.exec(`UPDATE locations SET player_known=true,player_visited=true WHERE id=$1`, c.location)
	e := c.engine()
	clone := func(name string) uuid.UUID {
		var id uuid.UUID
		c.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id) SELECT campaign_id,user_id,$2,stats,hp,max_hp,experience,level,status,abilities,current_location_id FROM player_characters WHERE id=$1 RETURNING id`, c.actor, name).Scan(&id))
		return id
	}
	member, absent := clone("Rider Two"), clone("Absentee")
	_, rev, err := srd521.FormRecord(srd521.RidingHorseForm)
	c.must(err)
	form, err := srd521.NewFormSnapshot(srd521.RidingHorseForm, rev, "large")
	c.must(err)
	facts, err := json.Marshal(combat.HorseFacts{Form: form, Willing: true, Anatomy: true})
	c.must(err)
	makeHorse := func(actor uuid.UUID, name string) uuid.UUID {
		h := c.foe(5, "none")
		c.exec(`UPDATE npcs SET hp=$3,name=$4,properties=jsonb_set(properties,'{srd521_target}',(properties->'srd521_target')||jsonb_build_object('side','ally','riding_horse',$2::jsonb,'encounter_group','yard','actor_id',$5::text)) WHERE id=$1`, h, facts, form.HP, name, actor.String())
		return h
	}
	h1, h2, h3 := makeHorse(c.actor, "Chestnut"), makeHorse(member, "Maple"), makeHorse(absent, "Spare")
	makeAnimal := func(actor uuid.UUID, name string) uuid.UUID {
		x, err := e.DeclareTransport(ctx, c.campaign, testUserID, srd521.TransportAnimal, engine.TransportDeclaration{ActorID: actor, Name: name, Row: "horse-riding"})
		c.must(err)
		return x.ID
	}
	a1, a2 := makeAnimal(c.actor, "Owned Chestnut"), makeAnimal(member, "Owned Maple")
	party, err := e.DeclareTravelParty(ctx, c.campaign, testUserID, engine.TravelPartyDeclaration{Actor: c.actor, Location: c.location, Members: []uuid.UUID{c.actor, member}})
	c.must(err)
	if party == nil {
		t.Fatal("party missing")
	}
	scene := func(actor uuid.UUID) *game.RulingScene {
		s, err := e.RulingScene(ctx, c.campaign, testUserID, actor)
		c.must(err)
		if s.TravelMount == nil {
			t.Fatal("known mount unavailable", actor)
		}
		return s
	}
	var destination, wrongDistance, steep uuid.UUID
	route := func(name string, feet int, terrain string, road bool) uuid.UUID {
		var id uuid.UUID
		c.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,player_known)VALUES($1,$2,true) RETURNING id`, c.campaign, name).Scan(&id))
		c.exec(`INSERT INTO location_connections(campaign_id,from_location_id,to_location_id,bidirectional)VALUES($1,$2,$3,true)`, c.campaign, c.location, id)
		facts := []byte(fmt.Sprintf(`{"profile":"travel-route-v1","distance_feet":%d,"terrain":%q,"good_road":%t}`, feet, terrain, road))
		_, err := e.DeclareRoute(ctx, c.campaign, testUserID, c.location, id, facts)
		c.must(err)
		return id
	}
	destination = route("Six mile grassland", 6*5280, "grassland", false)
	wrongDistance = route("Six miles plus one foot", 6*5280+1, "grassland", false)
	steep = route("Six mile mountain", 6*5280, "mountain", false)
	intent := game.ActionIntent{Kind: srd521.TravelHour, EntryID: "mounted:normal"}
	if c.prepare(intent).Available {
		t.Fatal("no explicit mounts/rest qualified")
	}
	if c.prepare(game.ActionIntent{Kind: srd521.TravelHour, EntryID: "normal"}).Available {
		t.Fatal("ordinary route incorrectly doubled")
	}
	yes := true
	bind := func(actor, animal, horse uuid.UUID) {
		s := scene(actor)
		r, err := e.DeclareTravelMount(ctx, c.campaign, testUserID, game.MountDeclaration{Event: uuid.New(), Actor: actor, Location: *s.Location, Revision: s.TravelMount.Revision, Kind: "bind", Animal: &animal, Horse: &horse, SameMount: &yes})
		c.must(err)
		if r.Binding.RestID != nil {
			t.Fatal("binding invented rest")
		}
	}
	bind(c.actor, a1, h1)
	bind(member, a2, h2)
	if c.prepare(intent).Available {
		t.Fatal("binding alone granted boosted travel")
	}
	rest := func(actor uuid.UUID) *game.MountReceipt {
		s := scene(actor)
		r, err := e.DeclareTravelMount(ctx, c.campaign, testUserID, game.MountDeclaration{Event: uuid.New(), Actor: actor, Location: *s.Location, Revision: s.TravelMount.Revision, Kind: "rest", Uninterrupted: &yes})
		c.must(err)
		return r
	}
	first, second := rest(c.actor), (*game.MountReceipt)(nil)
	if c.prepare(intent).Available {
		t.Fatal("one mount rested for both")
	}
	second = rest(member)
	p := c.prepare(intent)
	if !p.Available {
		t.Fatal("qualified mounted route unavailable", p.Reason, p.Targets)
	}
	for _, target := range p.Targets {
		if (target.ID == wrongDistance || target.ID == steep) && target.UnavailableReason == "" {
			t.Fatal("wrong distance/terrain accepted", target)
		}
	}
	req := c.request(intent, destination)
	if req.ExpectedRevision != p.ExpectedRevision {
		t.Fatal("different preview")
	}
	refuse := func(r engine.PreparedAction) {
		t.Helper()
		before := campaignSnapshot(t, c.campaign)
		if _, err := c.engine().ConfirmAction(ctx, c.campaign, r); err == nil {
			t.Fatal("unexpected mount travel success")
		}
		if before != campaignSnapshot(t, c.campaign) {
			t.Fatal("mounted refusal mutated campaign")
		}
	}
	bad := req
	bad.TargetID = wrongDistance
	refuse(bad)
	bad = req
	bad.TargetID = steep
	refuse(bad)
	uses := func() int {
		var n int
		c.must(testPool.QueryRow(ctx, `SELECT count(*) FROM srd521_travel_mount_events WHERE campaign_id=$1 AND receipt->>'kind'='mounted-use'`, c.campaign).Scan(&n))
		return n
	}
	for _, stage := range [][2]string{{"player_characters", "UPDATE"}, {"npcs", "UPDATE"}, {"srd521_travel_mount_bindings", "UPDATE"}, {"srd521_travel_mount_events", "INSERT"}, {"srd521_travel_parties", "UPDATE"}, {"campaign_time", "UPDATE"}, {"session_logs", "INSERT"}} {
		restore := rejectWrite(t, stage[0], stage[1])
		refuse(req)
		restore()
		if !scene(c.actor).TravelMount.RestVerified || !scene(member).TravelMount.RestVerified || uses() != 0 {
			t.Fatal("failed mounted travel spent rest proof")
		}
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); _, err := c.engine().ConfirmAction(ctx, c.campaign, req); errs <- err }()
	}
	wg.Wait()
	close(errs)
	wins := 0
	for err := range errs {
		if err == nil {
			wins++
		} else if !errors.Is(err, engine.ErrTurnInProgress) {
			c.must(err)
		}
	}
	if wins == 0 {
		t.Fatal("no mounted commit")
	}
	r := receiptAs[srd521.TravelReceipt](t, c.confirm(req))
	if !r.Plan.Mounted || r.MountedMountCount != 2 || r.Plan.MilesPerHour != 6 || r.Plan.DistanceFeet != 6*5280 || r.Plan.Seconds != 3600 || r.TimeBefore != 36000 || r.TimeAfter != 39600 || r.DayTravelAfter != 3600 || !sameTurnResult(c.confirm(req), c.confirm(req)) || uses() != 2 {
		t.Fatalf("mounted hour %+v", r)
	}
	locationOf := func(table string, id uuid.UUID) uuid.UUID {
		var pos uuid.UUID
		col := "current_location_id"
		if table == "npcs" {
			col = "location_id"
		}
		c.must(testPool.QueryRow(ctx, "SELECT "+col+" FROM "+table+" WHERE id=$1", id).Scan(&pos))
		return pos
	}
	for _, id := range []uuid.UUID{c.actor, member} {
		if locationOf("player_characters", id) != destination {
			t.Fatal("rider missing arrival", id)
		}
	}
	for _, id := range []uuid.UUID{h1, h2} {
		if locationOf("npcs", id) != destination {
			t.Fatal("living horse missing arrival", id)
		}
	}
	if locationOf("player_characters", absent) != c.location || locationOf("npcs", h3) != c.location {
		t.Fatal("absentee moved")
	}
	for _, ev := range []uuid.UUID{first.Event, second.Event} {
		var n int
		c.must(testPool.QueryRow(ctx, `SELECT count(*) FROM srd521_travel_mount_events WHERE campaign_id=$1 AND receipt->>'spent_rest_id'=$2 AND receipt->>'travel_action_id'=$3`, c.campaign, ev.String(), req.ActionID.String()).Scan(&n))
		if n != 1 {
			t.Fatal("missing unique spent actual rest receipt")
		}
	}
	if c.prepare(intent).Available || scene(c.actor).TravelMount.RestVerified || scene(member).TravelMount.RestVerified {
		t.Fatal("reuse without mount rest")
	}
	// The private spent event independently rejects a stale active binding
	// reintroduced by an incorrect state writer; it cannot become unused.
	c.exec(`UPDATE srd521_travel_mount_bindings SET revision=$2,last_rest_id=$3,last_rest_end=$4 WHERE id=$1`, first.Binding.ID, first.Binding.Revision, first.Event, first.TimeAfter)
	stale, err := game.ReadTravelMountBinding(ctx, testPool, c.campaign, c.actor, false)
	c.must(err)
	verified, err := game.VerifyTravelMountRest(ctx, testPool, c.campaign, c.actor, stale)
	c.must(err)
	if verified {
		t.Fatal("previously spent rest reactivated")
	}
	c.exec(`UPDATE srd521_travel_mount_bindings SET revision=$2,last_rest_id=NULL,last_rest_end=NULL WHERE id=$1`, first.Binding.ID, uuid.New())
	rest(c.actor)
	if c.prepare(intent).Available {
		t.Fatal("one rested mount restored both")
	}
	rest(member)
	if !c.prepare(intent).Available {
		t.Fatal("actual later rest did not restore route", c.prepare(intent).Reason)
	}
	back := receiptAs[srd521.TravelReceipt](t, c.confirm(c.request(intent, c.location)))
	if back.TimeAfter != 50400 || back.DayTravelAfter != 7200 || uses() != 4 || locationOf("npcs", h1) != c.location || locationOf("npcs", h2) != c.location {
		t.Fatalf("rest reset/return %+v", back)
	}
	var leaked bool
	c.must(testPool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND tool_calls::text LIKE '%mounted_mount_count%' AND (tool_calls::text LIKE '%'||$2::text||'%' OR tool_calls::text LIKE '%'||$3::text||'%'))`, c.campaign, h1, h2).Scan(&leaked))
	if leaked || strings.Contains(r.Reason, h1.String()) || strings.Contains(r.Reason, h2.String()) {
		t.Fatal("private mount identity leaked in route receipt")
	}
}
