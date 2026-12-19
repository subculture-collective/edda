//go:build integration

package handlers_test

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationHealersKitStabilizesWithoutRolling(t *testing.T) {
	ctx := t.Context()
	f := newZeroFixture(t)
	exec := func(query string, args ...any) { t.Helper(); _, err := testPool.Exec(ctx, query, args...); f.must(err) }
	buy := &coinFixture{t: t, ctx: ctx, campaign: f.campaign, actor: f.actor}
	buy.must(testPool.QueryRow(ctx, `SELECT current_location_id FROM player_characters WHERE id=$1`, f.actor).Scan(&buy.market))
	buy.pouch = buy.item("Coin pouch", "misc", `{"srd521_gold":20}`, false, 1)
	buy.bindCoinRoutes()
	offer := buy.rule("offers", `{"location_id":%q,"direction":"sells","identity":%q}`, buy.market, srd521.HealersKitSource)
	req := buy.request(buy.ready(coinQuery(srd521.TradeBuy, offer.String(), "paid", "5gp")), uuid.Nil)
	buy.confirm(req)
	var kit, ally uuid.UUID
	buy.must(testPool.QueryRow(ctx, `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties->>'srd521_item'=$3 AND properties#>>'{srd521_acquisition,receipt}'=$4`, f.campaign, f.actor, srd521.HealersKitSource, req.ActionID.String()).Scan(&kit))
	buy.must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,hp,location_id) VALUES($1,'Rowan',8,$2) RETURNING id`, f.campaign, buy.market).Scan(&ally))
	exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved)
		SELECT $1,COALESCE(MAX(turn_number),0)+1,'Meet','game_action','Rowan waits.',ARRAY[$2]::uuid[] FROM session_logs WHERE campaign_id=$1`, f.campaign, ally)
	rule := fmt.Sprintf(`{"profile":"aid-player-v1","actor_id":%q,"location_id":%q,"allied":true,"willing":true,"conscious":true,"hidden":false,"conditions":"ordinary","max_hp":8,"distance_feet":5,"line_of_sight":true,"cover":"none","medicine_modifier":-5}`, f.actor, buy.market)
	setRule := func(s string) {
		exec(`UPDATE npcs SET properties=jsonb_build_object('srd521_ally',$2::jsonb,'secret','unpublished plan'),updated_at=clock_timestamp() WHERE id=$1`, ally, s)
	}
	setRule(rule)
	preview := func(id uuid.UUID) *game.ActionPreview {
		return f.preview(srd521.AllyAid, id.String()+game.HealersKitSuffix, "")
	}
	if p := preview(kit); p.Available || !strings.Contains(p.Reason, "at 0 HP") {
		t.Fatal(p)
	}
	f.dropByFall("healers-kit-fall")
	clock, err := game.ReadSpellClock(ctx, testPool, f.campaign)
	f.must(err)
	unavailable := func(id uuid.UUID, want string) {
		t.Helper()
		p := preview(id)
		if p.Available || !strings.Contains(p.Reason, want) {
			t.Fatal(p)
		}
	}
	unavailable(uuid.New(), "owned")
	impostor := buy.item("Healer’s Kit", "misc", `{"srd521_id":"rope"}`, false, 1)
	unavailable(impostor, "owned")
	for _, n := range []string{"0", "11", "null", "1.5"} {
		stopped := buy.item("Other Healer’s Kit", "misc", fmt.Sprintf(`{"srd521_id":"healers-kit","srd521_healers_kit_uses":%s}`, n), false, 1)
		unavailable(stopped, "uses remaining")
	}
	stack := buy.item("Stack of kits", "misc", `{"srd521_id":"healers-kit"}`, false, 2)
	unavailable(stack, "single")
	setRule(strings.Replace(rule, `"distance_feet":5`, `"distance_feet":6`, 1))
	unavailable(kit, "No ally")
	setRule(strings.Replace(rule, `"willing":true`, `"willing":false`, 1))
	unavailable(kit, "No ally")
	setRule(rule)
	before := campaignSnapshot(t, f.campaign)
	p := preview(kit)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != ally || len(p.Costs) != 1 || p.Costs[0].Amount != 1 || strings.Contains(fmt.Sprint(p), "unpublished") || before != campaignSnapshot(t, f.campaign) {
		t.Fatal(p)
	}
	query := coinQuery(srd521.AllyAid, kit.String()+game.HealersKitSuffix)
	web := buy.preview(query)
	term, err := f.replayEngine().PreviewHealersKitAid(engine.WithActor(ctx, f.actor), f.campaign, kit)
	f.must(err)
	if term == nil || term.ExpectedRevision != p.ExpectedRevision || web.ExpectedRevision != p.ExpectedRevision {
		t.Fatal("HTTP and terminal disagree on the actual kit preview")
	}
	foreign := buy.call(buy.stranger, http.MethodGet, "/character/action-preview?actor_id="+f.actor.String()+"&"+query, "")
	if foreign.Code < 400 || strings.Contains(foreign.Body.String(), "Rowan") {
		t.Fatal("foreign preview exposed the known helper")
	}
	req = engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: ally}
	for _, id := range []uuid.UUID{uuid.Nil, f.actor, uuid.New()} {
		bad := req
		bad.TargetID = id
		if _, err := f.replayEngine().ConfirmAction(ctx, f.campaign, bad); !errors.Is(err, engine.ErrActionRefresh) {
			t.Fatal(err)
		}
	}
	for _, stage := range [][2]string{{"items", "UPDATE"}, {"player_characters", "UPDATE"}, {"campaign_time", "INSERT"}, {"session_logs", "INSERT"}, {"turn_attempts", "INSERT"}} {
		restore := rejectWrite(t, stage[0], stage[1])
		f.faces.faces, f.faces.calls = nil, 0
		_, err := f.replayEngine().ConfirmAction(ctx, f.campaign, req)
		restore()
		if err == nil || f.faces.calls != 0 || before != campaignSnapshot(t, f.campaign) {
			t.Fatalf("rollback %v: %v", stage, err)
		}
	}
	other := req
	other.ActionID = uuid.New()
	requests := []engine.PreparedAction{req, other}
	var wg sync.WaitGroup
	var results [2]*engine.TurnResult
	var failures [2]error
	dices := []*fallFaces{{}, {}}
	for i, request := range requests {
		e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(dices[i]))
		f.must(err)
		wg.Add(1)
		go func() { defer wg.Done(); results[i], failures[i] = e.ConfirmAction(ctx, f.campaign, request) }()
	}
	wg.Wait()
	winner := -1
	for i, err := range failures {
		if err == nil {
			if winner != -1 {
				t.Fatal("double commit")
			}
			winner = i
		} else if !errors.Is(err, engine.ErrActionRefresh) && !errors.Is(err, engine.ErrTurnInProgress) {
			t.Fatal(err)
		}
		if dices[i].calls != 0 {
			t.Fatal("Healer’s Kit rolled dice")
		}
	}
	if winner < 0 {
		t.Fatal(failures)
	}
	r := deathSaveReceipt(t, results[winner])
	got := f.zero()
	if r.Event != srd521.ZeroHPAllyHealersKit || r.HealersKit == nil || r.HealersKit.UsesBefore != 10 || r.HealersKit.UsesAfter != 9 || r.DeathSave != nil || r.Die != 0 || r.TimeBefore != clock || r.TimeAfter != clock+6 || got.hp != 0 || !got.conditions.Unconscious || !got.saves.Stable {
		t.Fatalf("kit %+v, state %+v", r, got)
	}
	var charges, quantity int
	f.must(testPool.QueryRow(ctx, `SELECT (properties->>'srd521_healers_kit_uses')::int,quantity FROM items WHERE id=$1`, kit).Scan(&charges, &quantity))
	if charges != 9 || quantity != 1 {
		t.Fatal(charges, quantity)
	}
	f.faces.faces, f.faces.calls = nil, 0
	replayed, err := f.replayEngine().ConfirmAction(ctx, f.campaign, requests[winner])
	f.must(err)
	if !jsonEqual(t, replayed, results[winner]) || f.faces.calls != 0 {
		t.Fatal("retry didn't recover the same stabilization")
	}
	unavailable(kit, "already Stable")
}
