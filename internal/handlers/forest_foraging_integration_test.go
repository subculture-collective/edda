//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationForestForaging(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		title       string
		face, grant int
	}{{"nine", 7, 0}, {"ten", 8, 1}} {
		t.Run(tc.title, func(t *testing.T) {
			f := &featureTable{spatialFixture: newSpatialFixture(t), faces: &fallFaces{}}
			build, err := srd521.SupportedBuildForConcept("Human Fighter", "Soldier")
			f.must(err)
			stats, err := build.Stats()
			f.must(err)
			f.exec(`UPDATE player_characters SET stats=$2::jsonb WHERE id=$1`, f.actor, string(stats))
			f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,1,8,0,0) ON CONFLICT(campaign_id) DO NOTHING`, f.campaign)
			add := func(slug, name, kind string, n int, equipped bool) uuid.UUID {
				var id uuid.UUID
				f.must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,equipped,properties)VALUES($1,$2,$3,$4,'common',$5,$6,jsonb_build_object('srd521_id',$7::text))RETURNING id`, f.campaign, f.actor, name, kind, n, equipped, slug).Scan(&id))
				return id
			}
			add("chain-mail", "Chain Mail", "armor", 1, true)
			add("shield", "Shield", "armor", 1, true)
			goods := add("rations", "Owned rations", "misc", 87, false)
			var from uuid.UUID
			f.must(testPool.QueryRow(ctx, `SELECT current_location_id FROM player_characters WHERE id=$1`, f.actor).Scan(&from))
			f.exec(`UPDATE locations SET player_known=true,player_visited=true WHERE id=$1`, from)
			destination, secret := uuid.New(), uuid.New()
			f.exec(`INSERT INTO locations(id,campaign_id,name,player_known) VALUES($1,$3,'Known Forest',true),($2,$3,'Secret Grove',false)`, destination, secret, f.campaign)
			f.exec(`INSERT INTO location_connections(campaign_id,from_location_id,to_location_id,bidirectional) VALUES($1,$2,$3,true),($1,$2,$4,false)`, f.campaign, from, destination, secret)
			e := f.featureEngine()
			facts := []byte(`{"profile":"travel-route-v1","distance_feet":5280,"terrain":"forest","good_road":false,"forest_check":"foraging","forage_rations":1}`)
			if _, err = e.DeclareRoute(ctx, f.campaign, uuid.New(), from, destination, facts); err == nil {
				t.Fatal("foreign GM")
			}
			if _, err = e.DeclareRoute(ctx, f.campaign, testUserID, from, destination, []byte(strings.TrimSuffix(string(facts), "}")+`,"forage_declaration":"`+uuid.NewString()+`"}`)); err == nil {
				t.Fatal("client id")
			}
			hidden, err := e.DeclareRoute(ctx, f.campaign, testUserID, from, secret, facts)
			f.must(err)
			known, err := e.DeclareRoute(ctx, f.campaign, testUserID, from, destination, facts)
			f.must(err)
			if hidden.Route.ForageDeclaration == "" || known.Route.ForageDeclaration == "" || hidden.Route.ForageDeclaration == known.Route.ForageDeclaration {
				t.Fatal("invalid server declarations")
			}
			var leakage bool
			f.must(testPool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND (concat(llm_response,tool_calls::text) LIKE '%'||$2::text||'%' OR concat(llm_response,tool_calls::text) LIKE '%'||$3::text||'%' OR concat(llm_response,tool_calls::text) LIKE '%Secret Grove%'))`, f.campaign, secret.String(), hidden.Route.ForageDeclaration).Scan(&leakage))
			if leakage {
				t.Fatal("hidden declaration leaked in history")
			}

			intent := game.ActionIntent{Kind: srd521.TravelHour, EntryID: srd521.PaceNormal}
			p := f.previewIntent(intent)
			if p.Available || len(p.Targets) != 1 || !strings.Contains(p.Targets[0].UnavailableReason, "trusted creature size") {
				t.Fatalf("missing size %+v", p)
			}
			f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_size}','"medium"') WHERE id=$1`, f.actor)
			unknown := add("bogus", "Unknown weight", "misc", 1, false)
			p = f.previewIntent(intent)
			if p.Available || !strings.Contains(p.Targets[0].UnavailableReason, "unknown") {
				t.Fatalf("unknown load %+v", p)
			}
			f.exec(`DELETE FROM items WHERE id=$1`, unknown)
			f.exec(`UPDATE items SET quantity=88 WHERE id=$1`, goods)
			p = f.previewIntent(intent)
			if p.Available || !strings.Contains(p.Targets[0].UnavailableReason, "exceeds") {
				t.Fatalf("over load %+v", p)
			}
			f.exec(`UPDATE items SET quantity=87 WHERE id=$1`, goods)
			var coins uuid.UUID
			f.must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Coins','misc','common',1,'{"srd521_gold":1}') RETURNING id`, f.campaign, f.actor).Scan(&coins))
			p = f.previewIntent(intent)
			if p.Available || !strings.Contains(p.Targets[0].UnavailableReason, "exceeds") {
				t.Fatalf("fractional coin weight at exact boundary: %+v", p)
			}
			f.exec(`DELETE FROM items WHERE id=$1`, coins)
			before := campaignSnapshot(t, f.campaign)
			p = f.previewIntent(intent)
			terminal, err := e.PreviewTravel(ctx, f.campaign, intent.EntryID)
			f.must(err)
			raw, err := json.Marshal(p)
			f.must(err)
			if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != destination || !strings.Contains(p.Targets[0].Label, "DC 10") || !strings.Contains(p.Targets[0].Label, "1 ration") || !jsonEqual(t, p.Targets, terminal.Targets) || strings.Contains(string(raw), "Secret Grove") || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("preview %+v", p)
			}
			req := f.request(p, destination)
			bad := req
			bad.Intent.Quantity = 5
			if _, err = e.ConfirmAction(ctx, f.campaign, bad); err == nil {
				t.Fatal("client supplied yield")
			}
			bad = req
			bad.Intent.ActorID = uuid.New()
			if _, err = e.ConfirmAction(ctx, f.campaign, bad); err == nil {
				t.Fatal("foreign actor")
			}
			// A same-value renewed declaration is a distinct opportunity.
			_, err = e.DeclareRoute(ctx, f.campaign, testUserID, from, destination, facts)
			f.must(err)
			if _, err = e.ConfirmAction(ctx, f.campaign, req); !errors.Is(err, engine.ErrActionRefresh) {
				t.Fatalf("old declaration: %v", err)
			}
			req = f.request(f.previewIntent(intent), destination)
			f.exec(`UPDATE items SET quantity=88 WHERE id=$1`, goods)
			if _, err = e.ConfirmAction(ctx, f.campaign, req); !errors.Is(err, engine.ErrActionRefresh) {
				t.Fatalf("changed load: %v", err)
			}
			f.exec(`UPDATE items SET quantity=87 WHERE id=$1`, goods)
			req = f.request(f.previewIntent(intent), destination)
			stages := [][2]string{{"location_connections", "UPDATE"}, {"player_characters", "UPDATE"}, {"campaign_time", "UPDATE"}, {"session_logs", "INSERT"}}
			if tc.grant > 0 {
				stages = append(stages, [2]string{"items", "INSERT"})
			}
			f.rollsBack(req, []int{tc.face}, stages...)
			winner, result := f.races(req, tc.face)
			f.replays(winner, result)
			r := receiptAs[srd521.TravelReceipt](t, result)
			if r.Check == nil || r.Check.Total != tc.face+2 || r.Check.DC == nil || *r.Check.DC != 10 || r.Foraging == nil || r.Foraging.RationsGranted != tc.grant || r.TimeAfter-r.TimeBefore != 1200 {
				t.Fatalf("foraging %+v", r)
			}
			if got := f.number(`SELECT COALESCE(SUM(quantity),0) FROM items WHERE player_character_id=$1 AND properties#>>'{srd521_acquisition,kind}'='foraging'`, f.actor); got != tc.grant {
				t.Fatal("grant", got)
			}
			back := f.previewIntent(intent)
			if !back.Available || len(back.Targets) != 1 || strings.Contains(back.Targets[0].Label, "Foraging") {
				t.Fatalf("consumed route %+v", back)
			}
		})
	}
}
