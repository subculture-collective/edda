//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Activate the actual qualified Druid form through the encounter owner, defeat
// the known foe and leave the saved shape active for its printed duration.
func specialDruid(t *testing.T) (*featureTable, uuid.UUID, *srd521.WildShapeReceipt) {
	t.Helper()
	ctx := context.Background()
	f := newResourceTable(t, "druid", 20, 10)
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	f.openFoe()
	f.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, f.target)
	f.spend(map[string]any{"known_forms": []string{srd521.RidingHorseForm}})
	var gate uuid.UUID
	f.must(testPool.QueryRow(ctx, `SELECT current_location_id FROM player_characters WHERE id=$1`, f.actor).Scan(&gate))
	f.exec(`UPDATE locations SET player_known=true WHERE id=$1`, gate)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	shape := receiptAs[srd521.WildShapeReceipt](t, f.act(combat.EncounterWildShape, srd521.RidingHorseForm, uuid.Nil))
	if shape.SpeedFeet != 60 || shape.EndsAt-shape.StartedAt != 10*3600 {
		t.Fatal("actual sustained form", shape)
	}
	f.act(combat.EncounterWildShape, "form-attack:hooves", f.target, 15, 1)
	if enc, err := game.ReadEncounter(ctx, testPool, f.campaign); err != nil || enc == nil || enc.Status == "active" {
		t.Fatalf("encounter remains active: %+v %v", enc, err)
	}
	if f.ledger().WildShape == nil {
		t.Fatal("actual form not saved")
	}
	return f, gate, &shape
}

func TestIntegrationSpecialTravelForm(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		pace               string
		hours, feet, speed int
	}{
		{"normal", 1, 6 * 5280, 60}, {"normal", 8, 48 * 5280, 60}, {"fast", 8, 64 * 5280, 60}, {"slow", 8, 32 * 5280, 60},
		{"normal", 1, 29040, 55}, {"fast", 8, 58 * 5280, 55}, {"slow", 8, 29 * 5280, 55},
	} {
		t.Run(fmt.Sprintf("%s/%dh/speed%d", tc.pace, tc.hours, tc.speed), func(t *testing.T) {
			f, gate, shape := specialDruid(t)
			if tc.speed == 55 {
				tx, err := testPool.Begin(ctx)
				f.must(err)
				defer tx.Rollback(ctx)
				gain, err := engine.GainExhaustion(ctx, tx, f.campaign, f.actor, nil, srd521.ExhaustionLevel{ID: "prior-travel-exhaustion", Source: srd521.ExtendedTravelSource}, f.clock())
				f.must(err)
				if gain.After != 1 {
					t.Fatal("actual exhaustion source")
				}
				f.must(tx.Commit(ctx))
			}
			var to uuid.UUID
			f.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,player_known)VALUES($1,'Special destination',true)RETURNING id`, f.campaign).Scan(&to))
			f.exec(`INSERT INTO location_connections(campaign_id,from_location_id,to_location_id,bidirectional)VALUES($1,$2,$3,true)`, f.campaign, gate, to)
			road := true
			facts, err := json.Marshal(srd521.TravelRoute{Profile: srd521.TravelRouteProfile, DistanceFeet: &tc.feet, GoodRoad: &road, Terrain: "grassland", SpecialHours: &tc.hours})
			f.must(err)
			e := f.featureEngine()
			if _, err := e.DeclareRoute(ctx, f.campaign, uuid.New(), gate, to, facts); err == nil {
				t.Fatal("foreign declaration")
			}
			_, err = e.DeclareRoute(ctx, f.campaign, testUserID, gate, to, facts)
			f.must(err)
			p := func(entry string) *game.ActionPreview {
				return f.previewIntent(game.ActionIntent{Kind: srd521.TravelHour, EntryID: entry})
			}
			if p("special:" + tc.pace).Available {
				t.Fatal("implicit enrollment")
			}
			party, err := e.DeclareTravelParty(ctx, f.campaign, testUserID, engine.TravelPartyDeclaration{Actor: f.actor, Location: gate, Members: []uuid.UUID{f.actor}})
			f.must(err)
			if p(tc.pace).Available || p("scaled:"+tc.pace).Available || p("extended:"+tc.pace).Available || p("special:scaled:"+tc.pace).Available {
				t.Fatal("ordinary or forged mode bypass")
			}
			if tc.pace == "normal" && tc.speed == 60 && tc.hours == 1 {
				// A co-located qualified ordinary walker cannot inherit the
				// form's Speed, even if explicitly enrolled.
				raw, err := os.ReadFile("../rules/srd521/testdata/barbarian5_fast_movement.json")
				f.must(err)
				var walker uuid.UUID
				f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id)VALUES($1,$2,'Walker',$3,41,41,2700,4,'active','[]',$4)RETURNING id`, f.campaign, testUserID, string(raw), gate).Scan(&walker))
				mixed, err := e.DeclareTravelParty(ctx, f.campaign, testUserID, engine.TravelPartyDeclaration{Actor: f.actor, Location: gate, Members: []uuid.UUID{f.actor, walker}, ExpectedRevision: party.Revision})
				f.must(err)
				if p("special:" + tc.pace).Available {
					t.Fatal("ordinary member borrowed Speed")
				}
				party, err = e.DeclareTravelParty(ctx, f.campaign, testUserID, engine.TravelPartyDeclaration{Actor: f.actor, Location: gate, Members: []uuid.UUID{f.actor}, ExpectedRevision: mixed.Revision})
				f.must(err)
			}
			preview := p("special:" + tc.pace)
			if !preview.Available {
				t.Fatalf("preview %+v, source %+v", preview, shape)
			}
			tui, err := e.PreviewTravel(engine.WithActor(ctx, f.actor), f.campaign, "special:"+tc.pace)
			f.must(err)
			if tui.ExpectedRevision != preview.ExpectedRevision {
				t.Fatal("TUI revision differs")
			}
			req := f.request(preview, to)
			if tc.hours == 1 && tc.pace == "normal" && tc.speed == 60 {
				depart := f.clock()
				setClock := func(at int) {
					f.exec(`UPDATE campaign_time SET day=$2,hour=$3,minute=$4,second=$5 WHERE campaign_id=$1`, f.campaign, at/86400+1, at%86400/3600, at%3600/60, at%60)
				}
				setClock(shape.EndsAt - 1)
				expired := p("special:normal")
				if expired.Available || !strings.Contains(fmt.Sprint(expired.Targets), "expire") {
					t.Fatalf("source expiry unavailable %+v", expired)
				}
				if _, err := e.ConfirmAction(ctx, f.campaign, req); !errors.Is(err, engine.ErrActionRefresh) {
					t.Fatal("stale source expiry accepted", err)
				}
				setClock(shape.EndsAt)
				if p("special:normal").Available {
					t.Fatal("expired form supplied Speed")
				}
				// The trusted fixture rewinds its own simulated clock; no
				// real route was taken during either negative preview.
				setClock(depart)
				req = f.request(p("special:normal"), to)
			}
			before := campaignSnapshot(t, f.campaign)
			var result *engine.TurnResult
			if tc.pace == "normal" && tc.hours == 1 && tc.speed == 60 {
				f.rollsBack(req, nil, [2]string{"session_logs", "INSERT"})
				if campaignSnapshot(t, f.campaign) != before {
					t.Fatal("partial special leg")
				}
				req, result = f.races(req)
				f.replays(req, result)
			} else {
				result = f.roll(req)
			}
			receipt := receiptAs[srd521.TravelReceipt](t, result)
			if receipt.Plan.SpecialSpeed != tc.speed || receipt.Plan.SpecialMPH != float64(tc.speed)/10 || receipt.Plan.DistanceFeet != tc.feet || receipt.Plan.SpecialHours != tc.hours || receipt.Plan.TerrainException || receipt.TimeAfter-receipt.TimeBefore != tc.hours*3600 || receipt.TimeAfter > shape.EndsAt {
				t.Fatalf("receipt %+v", receipt)
			}
			saved, err := game.ReadTravelParty(ctx, testPool, f.campaign, false)
			f.must(err)
			if saved.Location != to || saved.Revision == party.Revision {
				t.Fatal("party not persisted")
			}
			if next := p("special:" + tc.pace); next.Available {
				t.Fatal("a second daily special block could round a daily fraction again")
			}

		})
	}
}

func TestIntegrationSpecialTravelTerrainEffect(t *testing.T) {
	ctx := context.Background()
	f, gate, _ := specialDruid(t)
	var to uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,player_known)VALUES($1,'Mountain trail',true)RETURNING id`, f.campaign).Scan(&to))
	f.exec(`INSERT INTO location_connections(campaign_id,from_location_id,to_location_id,bidirectional,srd521_route)VALUES($1,$2,$3,true,'{"profile":"travel-route-v1","distance_feet":42240,"terrain":"mountain","good_road":false,"special_hours":1}')`, f.campaign, gate, to)
	e := f.featureEngine()
	_, err := e.DeclareTravelParty(ctx, f.campaign, testUserID, engine.TravelPartyDeclaration{Actor: f.actor, Location: gate, Members: []uuid.UUID{f.actor}})
	f.must(err)
	p := func() *game.ActionPreview {
		return f.previewIntent(game.ActionIntent{Kind: srd521.TravelHour, EntryID: "special:fast"})
	}
	if normal := p(); normal.Available || !strings.Contains(fmt.Sprint(normal.Targets), "slow pace") {
		t.Fatalf("terrain cap bypassed %+v", normal)
	}
	// Clone only the existing qualified Cleric's initial entitlement, not an
	// effect. Cast Freedom of Movement through the actual spell owner.
	circle := newCircleEnv(t, "Special travel terrain caster template")
	var caster uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id)SELECT $2,user_id,'Caster',stats,hp,max_hp,experience,level,status,abilities,$3 FROM player_characters WHERE id=$1 RETURNING id`, circle.mira, f.campaign, gate).Scan(&caster))
	castEnv := *circle
	castEnv.campaign = f.campaign
	castEnv.location = gate
	castEnv.mira = caster
	castEnv.bram = f.actor
	target := castEnv.encode(castEnv.targetRuling(5, "none", true))
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, f.actor, target)
	castEnv.cast(srd521.FreedomOfMovementSpell, 4, f.actor)
	preview := p()
	if !preview.Available {
		t.Fatalf("actual full effect not admitted %+v", preview)
	}
	old := f.request(preview, to)
	// Advance one second of a trusted fixture clock; effect no longer
	// covers the entire hour. No extension or extrapolation.
	now := f.clock() + 1
	f.exec(`UPDATE campaign_time SET day=$2,hour=$3,minute=$4,second=$5 WHERE campaign_id=$1`, f.campaign, now/86400+1, now%86400/3600, now%3600/60, now%60)
	if p().Available {
		t.Fatal("partial terrain immunity inferred")
	}
	if _, err := e.ConfirmAction(ctx, f.campaign, old); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatal("expired effect revision accepted", err)
	}
	var firstStats []byte
	f.must(testPool.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&firstStats))
	firstEffect, err := srd521.DecodeFreedomOfMovement(firstStats)
	f.must(err)
	end := firstEffect.ExpiresAt
	f.exec(`UPDATE campaign_time SET day=$2,hour=$3,minute=$4,second=$5 WHERE campaign_id=$1`, f.campaign, end/86400+1, end%86400/3600, end%3600/60, end%60)
	if expired := p(); expired.Available || !strings.Contains(fmt.Sprint(expired.Targets), "slow pace") {
		t.Fatalf("expired immunity changed terrain %+v", expired)
	}
	castEnv.cast(srd521.FreedomOfMovementSpell, 4, f.actor)
	result := f.roll(f.request(p(), to))
	r := receiptAs[srd521.TravelReceipt](t, result)
	if !r.Plan.TerrainException || r.Plan.MaximumPace != "fast" || r.Plan.DistanceFeet != 8*5280 || r.TimeAfter-r.TimeBefore != 3600 {
		t.Fatal("terrain certificate receipt", r)
	}
	var stats []byte
	f.must(testPool.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&stats))
	effect, err := srd521.DecodeFreedomOfMovement(stats)
	f.must(err)
	if effect == nil || effect.ExpiresAt != r.TimeAfter || effect.Live(r.TimeAfter) || p().Available {
		t.Fatal("effect expiry at arrival not respected")
	}
}
