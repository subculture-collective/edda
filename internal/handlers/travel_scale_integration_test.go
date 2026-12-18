//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationScaledTravelWindow(t *testing.T) {
	ctx := context.Background()
	paces := []string{srd521.PaceFast, srd521.PaceNormal, srd521.PaceSlow}
	scales := []string{"minute", "hour", "day"}
	skills := []string{"perception", "survival", "stealth"}
	for pi, pace := range paces {
		for si, scale := range scales {
			skill := skills[(pi+si)%3]
			variants := []bool{false}
			if (pace == srd521.PaceSlow && skill == "perception" && scale == "hour") || (pace == srd521.PaceFast && scale == "minute") {
				variants = append(variants, true)
			}
			for _, poison := range variants {
				t.Run(fmt.Sprintf("%s/%s/%s/poison-%t", pace, scale, skill, poison), func(t *testing.T) {
					f := newResourceTable(t, "barbarian", 4, 10)
					raw, err := os.ReadFile("../rules/srd521/testdata/barbarian5_fast_movement.json")
					f.must(err)
					f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=41,max_hp=41,experience=2700 WHERE id=$1`, f.actor, string(raw))
					var from, to, member, absentee uuid.UUID
					f.must(testPool.QueryRow(ctx, `SELECT current_location_id FROM player_characters WHERE id=$1`, f.actor).Scan(&from))
					f.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,player_known)VALUES($1,'Scaled destination',true)RETURNING id`, f.campaign).Scan(&to))
					f.exec(`INSERT INTO location_connections(from_location_id,to_location_id,campaign_id,bidirectional)VALUES($1,$2,$3,true)`, from, to, f.campaign)
					for i, id := range []*uuid.UUID{&member, &absentee} {
						f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id)SELECT campaign_id,user_id,$2,stats,hp,max_hp,experience,level,status,abilities,current_location_id FROM player_characters WHERE id=$1 RETURNING id`, f.actor, fmt.Sprintf("Member %d", i)).Scan(id))
					}
					feet, seconds, ok := srd521.TravelScaleDistance(pace, scale)
					if !ok {
						t.Fatal("table")
					}
					good := true
					route := srd521.TravelRoute{Profile: srd521.TravelRouteProfile, DistanceFeet: &feet, Terrain: "forest", GoodRoad: &good, Scale: scale, PaceCheck: &srd521.TravelPaceCheck{Skill: skill, DC: 15}}
					facts, err := json.Marshal(route)
					f.must(err)
					e := f.featureEngine()
					if _, err := e.DeclareRoute(ctx, f.campaign, uuid.New(), from, to, facts); err == nil {
						t.Fatal("foreign route authority")
					}
					_, err = e.DeclareRoute(ctx, f.campaign, testUserID, from, to, facts)
					f.must(err)
					p := func(actor uuid.UUID, entry string) *game.ActionPreview {
						c, pc, err := game.ReadActionSnapshot(ctx, testPool, f.campaign, actor, testUserID, false)
						f.must(err)
						s, err := game.PrepareStoredAction(ctx, testPool, c, pc, game.ActionIntent{ActorID: actor, Kind: srd521.TravelHour, EntryID: entry}, false)
						f.must(err)
						return s.Preview
					}
					if p(f.actor, "scaled:"+pace).Available {
						t.Fatal("unenrolled route")
					}
					party, err := e.DeclareTravelParty(ctx, f.campaign, testUserID, engine.TravelPartyDeclaration{Actor: f.actor, Location: from, Members: []uuid.UUID{f.actor, member}})
					f.must(err)
					if p(absentee, "scaled:"+pace).Available {
						t.Fatal("absentee travelled")
					}
					if p(f.actor, pace).Available {
						t.Fatal("legacy hour control exposed scaled route")
					}
					expected := "ordinary"
					if pace == srd521.PaceFast || pace == srd521.PaceNormal && skill == "stealth" {
						expected = "disadvantage"
					}
					if pace == srd521.PaceSlow && skill != "stealth" {
						expected = "advantage"
					}
					// Source-bound Poisoned gives an independent Disadvantage. Slow
					// cancels and Fast never stacks across two sources.
					if poison {
						condition := srd521.Conditions{Instances: []srd521.ConditionInstance{{ID: "poison", Condition: srd521.ConditionPoisoned, Source: "srd-5.2.1:fixture/travel"}}}
						coded, err := json.Marshal(condition)
						f.must(err)
						f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}',$2::jsonb),updated_at=clock_timestamp() WHERE id=$1`, f.actor, coded)
						if pace == srd521.PaceSlow {
							expected = "ordinary"
						}
					}
					genericCheck := func() {
						ability, _ := srd521.AbilityForSkill(skill)
						generic := f.previewIntent(game.ActionIntent{Kind: srd521.AbilityCheck, Ability: ability, Skill: skill})
						receipt := receiptAs[srd521.CheckReceipt](t, f.roll(f.request(generic, uuid.Nil), 12))
						if receipt.Mode != "ordinary" || len(receipt.Dice) != 1 {
							t.Fatal("travel pace leaked to unrelated skill check")
						}
					}
					if pi == 0 && si == 1 {
						genericCheck()
					}
					preview := p(f.actor, "scaled:"+pace)
					if !preview.Available {
						t.Fatalf("scaled preview %+v", preview)
					}
					tui, err := e.PreviewTravel(engine.WithActor(ctx, f.actor), f.campaign, "scaled:"+pace)
					f.must(err)
					if tui.ExpectedRevision != preview.ExpectedRevision {
						t.Fatal("TUI differs")
					}
					before := campaignSnapshot(t, f.campaign)
					req := f.request(preview, to)
					if campaignSnapshot(t, f.campaign) != before {
						t.Fatal("preview wrote")
					}
					faces := []int{7}
					if expected != "ordinary" {
						faces = append(faces, 16)
					}
					var result *engine.TurnResult
					if pi == 0 && si == 2 {
						f.exec(`UPDATE campaign_time SET hour=20 WHERE campaign_id=$1`, f.campaign)
						if p(f.actor, "scaled:"+pace).Available {
							t.Fatal("unsupported day rollover")
						}
						f.exec(`UPDATE campaign_time SET hour=8 WHERE campaign_id=$1`, f.campaign)
						// Actual stale all-member cap and day spending boundary.
						ex := srd521.Exhaustion{Levels: []srd521.ExhaustionLevel{{ID: "1", Source: "srd-5.2.1:fixture/travel"}, {ID: "2", Source: "srd-5.2.1:fixture/travel"}, {ID: "3", Source: "srd-5.2.1:fixture/travel"}}}
						b, err := json.Marshal(ex)
						f.must(err)
						f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_exhaustion}',$2::jsonb),updated_at=clock_timestamp() WHERE id=$1`, member, b)
						if p(f.actor, "scaled:"+pace).Available {
							t.Fatal("all-member half speed ignored")
						}
						if _, err := e.ConfirmAction(ctx, f.campaign, req); !errors.Is(err, engine.ErrActionRefresh) {
							t.Fatal("stale speed accepted", err)
						}
						f.exec(`UPDATE player_characters SET stats=stats-'srd521_exhaustion',updated_at=clock_timestamp() WHERE id=$1`, member)
						f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_travel}','{"day":1,"seconds":60}'::jsonb),updated_at=clock_timestamp() WHERE id=$1`, member)
						if p(f.actor, "scaled:"+pace).Available {
							t.Fatal("member already travelled: full day overspent")
						}
						f.exec(`UPDATE player_characters SET stats=stats-'srd521_travel',updated_at=clock_timestamp() WHERE id=$1`, member)
						req = f.request(p(f.actor, "scaled:"+pace), to)
						f.rollsBack(req, faces, [2]string{"session_logs", "INSERT"})
						afterRollback, err := game.ReadTravelParty(ctx, testPool, f.campaign, false)
						f.must(err)
						if !reflect.DeepEqual(party, afterRollback) {
							t.Fatal("party changed after history rollback")
						}
						req, result = f.races(req, faces...)
						f.replays(req, result)
					} else {
						result = f.roll(req, faces...)
					}
					receipt := receiptAs[srd521.TravelReceipt](t, result)
					if pi == 0 && si == 1 {
						genericCheck()
					}
					if receipt.Plan.DistanceFeet != feet || receipt.Plan.Scale != scale || receipt.TimeAfter-receipt.TimeBefore != seconds || receipt.Check == nil || receipt.Check.Skill != skill || receipt.Check.Mode != expected || len(receipt.Check.Dice) != len(faces) {
						t.Fatalf("receipt %+v check %+v", receipt, receipt.Check)
					}
					kept := 7
					if expected == "advantage" {
						kept = 16
					}
					total := kept + receipt.Check.Modifier.Value
					outcome := "failure"
					if total >= 15 {
						outcome = "success"
					}
					if receipt.Check.Total != total || receipt.Check.Outcome != outcome {
						t.Fatalf("kept die or DC outcome %+v", receipt.Check)
					}

					for _, id := range []uuid.UUID{f.actor, member, absentee} {
						var loc uuid.UUID
						var stats []byte
						f.must(testPool.QueryRow(ctx, `SELECT current_location_id,stats FROM player_characters WHERE id=$1`, id).Scan(&loc, &stats))
						day, err := game.ReadTravelDay(stats)
						f.must(err)
						if id == absentee {
							if loc != from || day != nil {
								t.Fatal("absentee moved")
							}
						} else if loc != to || day.TravelledOn(receipt.TimeAfter) != seconds {
							t.Fatal("party movement/clock mismatch")
						}
					}
				})
			}
		}
	}
}
