//go:build integration

package handlers_test

import (
	"context"
	"reflect"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationSoloOrdinaryTravelSplitsMidnight(t *testing.T) {
	for _, tc := range []struct {
		name                             string
		minute, spent, nextDay, priorDay int
	}{
		{"first-segment-crosses", 45, 0, 900, 900},
		{"departure-cap-ends-at-midnight", 45, 27900, 900, 28800},
		{"arrives-exactly-at-midnight", 30, 0, 0, 1800},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			f := newClassTable(t, "barbarian5_fast_movement.json", 5, 50, 6500, nil)
			var arrival uuid.UUID
			f.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,player_known) VALUES($1,'Midnight crossing',true) RETURNING id`, f.campaign).Scan(&arrival))
			f.exec(`INSERT INTO location_connections(from_location_id,to_location_id,campaign_id,bidirectional) VALUES($1,$2,$3,true)`, f.location, arrival, f.campaign)
			_, err := f.engine().DeclareRoute(ctx, f.campaign, testUserID, f.location, arrival, []byte(`{"profile":"travel-route-v1","distance_feet":7920,"terrain":"forest","good_road":false}`))
			f.must(err)
			f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,1,23,$2,0) ON CONFLICT(campaign_id) DO UPDATE SET day=1,hour=23,minute=$2,second=0`, f.campaign, tc.minute)
			if tc.spent != 0 {
				f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_travel}',jsonb_build_object('day',1,'seconds',$2::int)) WHERE id=$1`, f.actor, tc.spent)
			}
			r := f.request(game.ActionIntent{Kind: srd521.TravelHour, EntryID: srd521.PaceNormal}, arrival)
			read := func() (*srd521.TravelDay, uuid.UUID, int) {
				var raw []byte
				var loc uuid.UUID
				f.must(testPool.QueryRow(ctx, `SELECT stats,current_location_id FROM player_characters WHERE id=$1`, f.actor).Scan(&raw, &loc))
				day, err := game.ReadTravelDay(raw)
				f.must(err)
				sec, err := game.ReadSpellClock(ctx, testPool, f.campaign)
				f.must(err)
				return day, loc, sec
			}
			before, from, start := read()
			if before.TravelledOn(start) != tc.spent || from != f.location || start != (23*3600+tc.minute*60) {
				t.Fatalf("initial ledger=%+v loc=%s time=%d", before, from, start)
			}
			f.rollsBack(r, nil, [2]string{"session_logs", "INSERT"})
			rolledBack, sameLoc, sameClock := read()
			if !reflect.DeepEqual(before, rolledBack) || sameLoc != from || sameClock != start {
				t.Fatal("failed confirmation settled some travel")
			}
			first := f.confirm(r)
			day, loc, after := read()
			if loc != arrival || after != start+1800 || day == nil || day.Day != 2 || day.Seconds != tc.nextDay || len(day.Previous) != 1 || day.Previous[0].Day != 1 || day.Previous[0].Seconds != tc.priorDay {
				t.Fatalf("fresh solo midnight ledger=%+v location=%s time=%d", day, loc, after)
			}
			visit, err := game.ReadConfirmedTravelVisit(ctx, testPool, f.campaign, f.actor, testUserID, arrival)
			f.must(err)
			if !visit {
				t.Fatal("confirmed visit missing")
			}
			again := f.confirm(r)
			if again.Narrative != first.Narrative || !jsonEqual(t, again.AppliedToolCalls, first.AppliedToolCalls) {
				t.Fatal("same-ID durable travel receipt was not replayed")
			}
			replay, loc, sec := read()
			if !reflect.DeepEqual(day, replay) || loc != arrival || sec != after {
				t.Fatal("replay accumulated travel")
			}
		})
	}
}

// A preserved past day should not make an otherwise lawful crossing
// charge the entire segment against the departure day's allowance.
func TestIntegrationEnrichedSoloTravelChecksEachDayAcrossMidnight(t *testing.T) {
	ctx := context.Background()
	f := newClassTable(t, "barbarian5_fast_movement.json", 5, 50, 6500, nil)
	f.exec(`UPDATE locations SET player_known=true WHERE id=$1 AND campaign_id=$2`, f.location, f.campaign)
	var end uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,player_known) VALUES($1,'Crossing',true) RETURNING id`, f.campaign).Scan(&end))
	f.exec(`INSERT INTO location_connections(from_location_id,to_location_id,campaign_id,bidirectional) VALUES($1,$2,$3,true)`, f.location, end, f.campaign)
	_, err := f.engine().DeclareRoute(ctx, f.campaign, testUserID, f.location, end, []byte(`{"profile":"travel-route-v1","distance_feet":7920,"terrain":"forest","good_road":false}`))
	f.must(err)
	f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,1,23,45,0) ON CONFLICT(campaign_id) DO UPDATE SET day=1,hour=23,minute=45,second=0`, f.campaign)
	intent := game.ActionIntent{Kind: srd521.TravelHour, EntryID: srd521.PaceNormal}
	destination := end
	// All travel is confirmed through the real action service. First cross
	// midnight, then travel 15 more half-hour legs. Do not seed a past ledger.
	for i := 0; i < 16; i++ {
		f.confirm(f.request(intent, destination))
		if destination == end {
			destination = f.location
		} else {
			destination = end
		}
	}
	read := func() (*srd521.TravelDay, uuid.UUID, int) {
		var raw []byte
		var loc uuid.UUID
		f.must(testPool.QueryRow(ctx, `SELECT stats,current_location_id FROM player_characters WHERE id=$1`, f.actor).Scan(&raw, &loc))
		day, err := game.ReadTravelDay(raw)
		f.must(err)
		at, err := game.ReadSpellClock(ctx, testPool, f.campaign)
		f.must(err)
		return day, loc, at
	}
	past, at, _ := read()
	if past == nil || past.Day != 2 || past.Seconds != 27900 || len(past.Previous) != 1 || past.Previous[0].Day != 1 || past.Previous[0].Seconds != 900 || at != f.location {
		t.Fatalf("wanted real earned prior-day ledger and 7h45m today, got %+v", past)
	}
	// The final leg has its own known destination. Its visit should not be
	// present when history rolls back the otherwise valid midnight settlement.
	f.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,player_known) VALUES($1,'New midnight destination',true) RETURNING id`, f.campaign).Scan(&destination))
	f.exec(`INSERT INTO location_connections(from_location_id,to_location_id,campaign_id,bidirectional) VALUES($1,$2,$3,true)`, at, destination, f.campaign)
	_, err = f.engine().DeclareRoute(ctx, f.campaign, testUserID, at, destination, []byte(`{"profile":"travel-route-v1","distance_feet":7920,"terrain":"forest","good_road":false}`))
	f.must(err)
	// Set only the clock for a late-night departure; the earned ledger is unchanged.
	f.exec(`UPDATE campaign_time SET day=2,hour=23,minute=40,second=0 WHERE campaign_id=$1`, f.campaign)
	if p := f.prepare(intent); p.Available {
		t.Fatal("the 20-minute portion exceeds today's remaining 15-minute allowance")
	}
	f.exec(`UPDATE campaign_time SET day=2,hour=23,minute=45,second=0 WHERE campaign_id=$1`, f.campaign)
	req := f.request(intent, destination)
	f.rollsBack(req, nil, [2]string{"session_logs", "INSERT"})
	if afterFail, loc, sec := read(); !reflect.DeepEqual(past, afterFail) || loc != at || sec != 2*86400-900 {
		t.Fatal("history error settled travel")
	}
	if ok, err := game.ReadConfirmedTravelVisit(ctx, testPool, f.campaign, f.actor, testUserID, destination); err != nil || ok {
		t.Fatalf("failed confirmation recorded a visit: %v %v", ok, err)
	}
	first := f.confirm(req)
	after, arrived, clock := read()
	if after == nil || after.Day != 3 || after.Seconds != 900 || len(after.Previous) != 2 ||
		after.Previous[0].Day != 1 || after.Previous[0].Seconds != 900 || after.Previous[1].Day != 2 || after.Previous[1].Seconds != 28800 ||
		arrived != destination || clock != 2*86400+900 {
		t.Fatalf("bad enriched travel settlement: %+v", after)
	}
	ok, err := game.ReadConfirmedTravelVisit(ctx, testPool, f.campaign, f.actor, testUserID, destination)
	f.must(err)
	if !ok {
		t.Fatal("confirmed destination visit missing")
	}
	replay := f.confirm(req)
	if again, loc, sec := read(); !reflect.DeepEqual(after, again) || loc != arrived || sec != clock || replay.Narrative != first.Narrative || !jsonEqual(t, replay.AppliedToolCalls, first.AppliedToolCalls) {
		t.Fatal("same-ID replay changed the settled result")
	}
}
