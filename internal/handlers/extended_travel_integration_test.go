//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationExtendedTravel(t *testing.T) {
	ctx := context.Background()
	f := newResourceTable(t, "barbarian", 4, 10)
	raw, err := os.ReadFile("../rules/srd521/testdata/barbarian5_fast_movement.json")
	f.must(err)
	f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=41,max_hp=41,experience=2700 WHERE id=$1`, f.actor, string(raw))
	var gate, camp, trail, member, absentee uuid.UUID
	f.must(testPool.QueryRow(ctx, `SELECT current_location_id FROM player_characters WHERE id=$1`, f.actor).Scan(&gate))
	for i, dest := range []*uuid.UUID{&camp, &trail} {
		f.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,player_known)VALUES($1,$2,true)RETURNING id`, f.campaign, fmt.Sprintf("Trail %d", i)).Scan(dest))
	}
	for i, id := range []*uuid.UUID{&absentee, &member} {
		f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id)SELECT campaign_id,user_id,$2,stats,hp,max_hp,experience,level,status,abilities,current_location_id FROM player_characters WHERE id=$1 RETURNING id`, f.actor, fmt.Sprintf("Member %d", i)).Scan(id))
	}
	for _, route := range []struct {
		from, to uuid.UUID
		facts    string
	}{
		{gate, camp, `{"profile":"travel-route-v1","distance_feet":126720,"terrain":"grassland","good_road":true,"scale":"day"}`},
		{camp, trail, `{"profile":"travel-route-v1","distance_feet":7920,"terrain":"grassland","good_road":true}`},
	} {
		f.exec(`INSERT INTO location_connections(campaign_id,from_location_id,to_location_id,bidirectional,srd521_route)VALUES($1,$2,$3,true,$4)`, f.campaign, route.from, route.to, route.facts)
	}
	e := f.featureEngine()
	if _, err := e.DeclareTravelParty(ctx, f.campaign, uuid.New(), engine.TravelPartyDeclaration{Actor: f.actor, Location: gate, Members: []uuid.UUID{f.actor, member}}); err == nil {
		t.Fatal("foreign enrol")
	}
	party, err := e.DeclareTravelParty(ctx, f.campaign, testUserID, engine.TravelPartyDeclaration{Actor: f.actor, Location: gate, Members: []uuid.UUID{f.actor, member}})
	f.must(err)
	p := func(actor uuid.UUID, entry string) *game.ActionPreview {
		c, pc, err := game.ReadActionSnapshot(ctx, testPool, f.campaign, actor, testUserID, false)
		f.must(err)
		stored, err := game.PrepareStoredAction(ctx, testPool, c, pc, game.ActionIntent{ActorID: actor, Kind: srd521.TravelHour, EntryID: entry}, false)
		f.must(err)
		return stored.Preview
	}
	ledger := func(id uuid.UUID) (*srd521.TravelDay, srd521.Exhaustion, uuid.UUID) {
		var stats []byte
		var loc uuid.UUID
		f.must(testPool.QueryRow(ctx, `SELECT stats,current_location_id FROM player_characters WHERE id=$1`, id).Scan(&stats, &loc))
		day, err := game.ReadTravelDay(stats)
		f.must(err)
		exhaustion, err := srd521.DecodeExhaustion(stats)
		f.must(err)
		return day, exhaustion, loc
	}
	if p(absentee, "extended:normal").Available {
		t.Fatal("unenrolled extended travel")
	}
	receipt := receiptAs[srd521.TravelReceipt](t, f.roll(f.request(p(f.actor, "scaled:normal"), camp)))
	if receipt.TimeAfter-receipt.TimeBefore != 8*3600 || len(receipt.ExtendedSaves) != 0 {
		t.Fatal("through hour eight", receipt)
	}
	for _, id := range []uuid.UUID{f.actor, member} {
		d, x, loc := ledger(id)
		if d.Seconds != 8*3600 || len(d.Saves) != 0 || x.Level() != 0 || loc != camp {
			t.Fatal("no save through hour eight")
		}
	}
	if p(f.actor, "normal").Available {
		t.Fatal("ordinary action bypassed explicit extension")
	}
	travel := func(to uuid.UUID, wantHour int, faces ...int) *engine.TurnResult {
		preview := p(f.actor, "extended:normal")
		if !preview.Available {
			t.Fatalf("extended preview %+v", preview)
		}
		if wantHour > 0 {
			label := ""
			for _, dest := range preview.Targets {
				if dest.ID == to {
					label = dest.Label
				}
			}
			if !strings.Contains(label, fmt.Sprintf("hour %d", wantHour)) || !strings.Contains(label, fmt.Sprintf("DC %d", 10+wantHour-8)) {
				t.Fatal("missing own boundary", label)
			}
		}
		req := f.request(preview, to)
		result := f.roll(req, faces...)
		r := receiptAs[srd521.TravelReceipt](t, result)
		if !r.ExtendedTravel || len(r.ExtendedSaves) != len(faces)/2 || r.TimeAfter-r.TimeBefore != 1800 {
			t.Fatalf("receipt %+v", r)
		}
		return result
	}
	travel(trail, 0)
	d, x, _ := ledger(f.actor)
	if d.Seconds != 8*3600+1800 || len(d.Saves) != 0 || x.Level() != 0 {
		t.Fatal("partial hour rolled")
	}
	preview := p(f.actor, "extended:normal")
	tui, err := e.PreviewTravel(engine.WithActor(ctx, f.actor), f.campaign, "extended:normal")
	f.must(err)
	if tui.ExpectedRevision != preview.ExpectedRevision {
		t.Fatal("TUI revision differed")
	}
	req := f.request(preview, camp)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_travel,seconds}','30601'::jsonb),updated_at=clock_timestamp() WHERE id=$1`, member)
	if _, err := e.ConfirmAction(ctx, f.campaign, req); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatal("changed member ledger confirmed", err)
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_travel,seconds}','30600'::jsonb),updated_at=clock_timestamp() WHERE id=$1`, member)
	req = f.request(p(f.actor, "extended:normal"), camp)
	before := campaignSnapshot(t, f.campaign)
	savedParty, err := game.ReadTravelParty(ctx, testPool, f.campaign, false)
	f.must(err)
	// Inject failure after the acting traveller moved and gained Exhaustion.
	f.exec(fmt.Sprintf("ALTER TABLE player_characters ADD CONSTRAINT extended_member_failure CHECK(id<>'%s'::uuid OR current_location_id<>'%s'::uuid) NOT VALID", member, camp))
	f.faces.faces = []int{1, 20}
	f.faces.calls = 0
	_, failure := f.featureEngine().ConfirmAction(ctx, f.campaign, req)
	f.exec("ALTER TABLE player_characters DROP CONSTRAINT extended_member_failure")
	if failure == nil || campaignSnapshot(t, f.campaign) != before {
		t.Fatal("nonactor write rollback failed", failure)
	}
	// A failure in the nonactor's location update or final public history
	// must roll back the acting character's independently gained exhaustion.
	f.rollsBack(req, []int{1, 20}, [2]string{"session_logs", "INSERT"})
	if campaignSnapshot(t, f.campaign) != before {
		t.Fatal("rollback changed member state")
	}
	roster, err := game.ReadTravelParty(ctx, testPool, f.campaign, false)
	f.must(err)
	if !reflect.DeepEqual(roster, savedParty) {
		t.Fatal("partial party movement")
	}
	req, result := f.races(req, 1, 20)
	f.replays(req, result)
	r9 := receiptAs[srd521.TravelReceipt](t, result)
	if len(r9.ExtendedSaves) != 1 || r9.ExtendedSaves[0].DC != 11 || r9.ExtendedSaves[0].Hour != 9 || r9.ExtendedSaves[0].Check.Outcome != "failure" || r9.ExtendedSaves[0].Exhaustion == nil {
		t.Fatal("own ninth-hour source receipt", r9)
	}
	data, err := json.Marshal(result)
	f.must(err)
	if strings.Contains(string(data), member.String()) || strings.Contains(string(data), "Member 1") {
		t.Fatal("private member identity leaked")
	}
	own, ownEx, _ := ledger(f.actor)
	other, otherEx, _ := ledger(member)
	if own.Seconds != 9*3600 || other.Seconds != 9*3600 || ownEx.Level() != 1 || otherEx.Level() != 0 || len(other.Saves) != 1 || other.Saves[0].Check.Outcome != "success" {
		t.Fatal("individual saves", own, other)
	}
	travel(trail, 0)
	r10 := receiptAs[srd521.TravelReceipt](t, travel(camp, 10, 1, 1))
	if len(r10.ExtendedSaves) != 1 || r10.ExtendedSaves[0].DC != 12 || r10.ExtendedSaves[0].Hour != 10 || r10.ExtendedSaves[0].Check.Modifier.Value != r9.ExtendedSaves[0].Check.Modifier.Value-2 || r10.ExtendedSaves[0].Exhaustion.After != 2 {
		t.Fatal("tenth hour with actual exhaustion penalty", r10)
	}
	own, ownEx, _ = ledger(f.actor)
	other, otherEx, _ = ledger(member)
	if own.Seconds != 10*3600 || other.Seconds != 10*3600 || ownEx.Level() != 2 || otherEx.Level() != 1 || len(own.Saves) != 2 || len(other.Saves) != 2 {
		t.Fatal("individual ten-hour ledger")
	}
	absent, _, absentLoc := ledger(absentee)
	if absent != nil || absentLoc != gate {
		t.Fatal("absentee trained or moved")
	}
	scene, err := e.RulingScene(ctx, f.campaign, testUserID, member)
	f.must(err)
	if scene.TravelRecord == nil || !reflect.DeepEqual(scene.TravelRecord, other) {
		t.Fatal("private member record not reloaded")
	}
	if _, err := e.RulingScene(ctx, f.campaign, uuid.New(), member); err == nil {
		t.Fatal("private record foreign read")
	}
	// Current character is newest member; raw generic response removes prior
	// history and private individual roll receipts.
	var response struct {
		Stats map[string]json.RawMessage `json:"stats"`
	}
	f.must(json.Unmarshal([]byte(f.characterBody()), &response))
	if len(response.Stats["srd521_travel"]) == 0 || strings.Contains(string(response.Stats["srd521_travel"]), "saves") || strings.Contains(string(response.Stats["srd521_travel"]), "previous") {
		t.Fatal("private ledger exposed")
	}
	// A trusted fixture's clock skips non-travel time; the next actual route
	// crosses midnight, retaining old receipts, charging each calendar day.
	f.exec(`UPDATE campaign_time SET hour=23,minute=45,second=0 WHERE campaign_id=$1`, f.campaign)
	rollover := receiptAs[srd521.TravelReceipt](t, travel(trail, 0))
	if rollover.DayTravelAfter != 900 || len(rollover.ExtendedSaves) != 0 {
		t.Fatal("wrong rollover", rollover)
	}
	for _, id := range []uuid.UUID{f.actor, member} {
		d, _, _ := ledger(id)
		if d.Day != 2 || d.Seconds != 900 || len(d.Previous) != 1 || d.Previous[0].Seconds != 10*3600+900 || len(d.Previous[0].Saves) != 2 {
			t.Fatal("rollover lost ledger", d)
		}
	}
	// A member with actual Exhaustion 2 would force a Slow pace if the
	// ninth hour failed before arrival. No unsupported midroute geometry.
	f.exec(`UPDATE campaign_time SET hour=23,minute=45,second=0 WHERE campaign_id=$1`, f.campaign)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_travel,seconds}','31500'::jsonb),updated_at=clock_timestamp() WHERE id=$1`, f.actor)
	if p(f.actor, "extended:normal").Available {
		t.Fatal("unsafe midroute pace change allowed")
	}
	if !p(f.actor, "extended:slow").Available {
		t.Fatal("safe Slow continuation refused")
	}
	// Roster revision changed only through actual successful movement.
	final, err := game.ReadTravelParty(ctx, testPool, f.campaign, false)
	f.must(err)
	if final.Revision == party.Revision || final.Location != trail {
		t.Fatal("party position not saved")
	}
	// A forged or changed revision never commits.
	stale := f.request(p(f.actor, "extended:slow"), camp)
	stale.ExpectedRevision += "x"
	if _, err := e.ConfirmAction(ctx, f.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatal("stale extended route confirmed", err)
	}
	independent := receiptAs[srd521.TravelReceipt](t, f.roll(f.request(p(f.actor, "extended:slow"), camp), 1))
	if len(independent.ExtendedSaves) != 1 || independent.ExtendedSaves[0].DC != 11 || independent.ExtendedSaves[0].Hour != 9 || independent.ExtendedSaves[0].Day != 2 || independent.ExtendedSaves[0].At != 2*86400 || independent.DayTravelAfter != 1800 {
		t.Fatal("wrong reset boundary", independent)
	}
	own, ownEx, _ = ledger(f.actor)
	other, otherEx, _ = ledger(member)
	if own.Day != 3 || own.Seconds != 1800 || ownEx.Level() != 3 || len(own.Saves) != 0 || len(own.Previous) != 2 || own.Previous[1].Seconds != 9*3600 || len(own.Previous[1].Saves) != 1 || other.Day != 3 || other.Seconds != 1800 || len(other.Saves) != 0 || otherEx.Level() != 1 || len(other.Previous) != 2 || other.Previous[1].Seconds != 1800 || len(other.Previous[1].Saves) != 0 {
		t.Fatal("independent member daily boundaries", own, other)
	}

}
