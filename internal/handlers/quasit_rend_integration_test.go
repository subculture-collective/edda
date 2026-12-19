//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationQuasitStatsRendAndSourceTurn(t *testing.T) {
	e := newCircleEnv(t, "Quasit exact Rend")
	q := e.startRoster("Quasit", srd521.FoeQuasit, 25, 5)
	if a := e.actorOf(q); a.Size != "tiny" || a.Speed != 40 || a.MaxHP != 25 || a.Initiative != 4 {
		t.Fatalf("pinned Quasit %+v", a)
	}
	e.dice.queue = []int{18, 18, 2, 4, 4}
	fire := e.cast("fire-bolt", 0, q)
	if fire.Total != 10 || e.npcHP(q) != 20 {
		t.Fatalf("actual fire resistance, not immunity: %+v hp=%d", fire, e.npcHP(q))
	}
	p := e.prepare(game.ActionIntent{Kind: combat.EncounterEndTurn, ActorID: e.mira})
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Poisoned condition until the start") {
		t.Fatalf("shared preview %+v", p)
	}
	req := e.request(p.Intent)
	hp := e.playerHP()
	before := campaignSnapshot(t, e.campaign)
	for _, stage := range [][2]string{{"player_characters", "UPDATE"}, {"session_logs", "INSERT"}, {"turn_attempts", "INSERT"}} {
		restore := rejectWrite(t, stage[0], stage[1])
		e.dice.queue = []int{18, 4}
		_, err := e.engine().ConfirmAction(t.Context(), e.campaign, req)
		restore()
		if err == nil || campaignSnapshot(t, e.campaign) != before || e.playerHP() != hp || e.mira2().Has(srd521.ConditionPoisoned) {
			t.Fatalf("rollback %v: %v", stage, err)
		}
	}
	other := req
	other.ActionID = uuid.New()
	reqs := []engine.PreparedAction{req, other}
	turns := make([]*engine.TurnResult, 2)
	fail := make([]error, 2)
	dice := []*fallFaces{{faces: []int{18, 4}}, {faces: []int{18, 4}}}
	var wg sync.WaitGroup
	for i, r := range reqs {
		en, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(dice[i]))
		e.must(err)
		wg.Add(1)
		go func() { defer wg.Done(); turns[i], fail[i] = en.ConfirmAction(t.Context(), e.campaign, r) }()
	}
	wg.Wait()
	win := -1
	for i, err := range fail {
		if err == nil {
			if win != -1 {
				t.Fatal("double commit")
			}
			win = i
		} else if !errors.Is(err, engine.ErrActionRefresh) && !errors.Is(err, engine.ErrTurnInProgress) {
			t.Fatal(err)
		}
	}
	if win < 0 {
		t.Fatal(fail)
	}
	result := turns[win]
	hits := payloadOf(t, result).NPC
	if len(hits) != 1 || hits[0].Weapon != "Rend" || hits[0].Damage != 7 || hits[0].DamageType != "slashing" || hits[0].Modifier.Value != 5 ||
		hits[0].SaveRider != nil || hits[0].Condition != srd521.QuasitRendPoisoned || dice[win].calls != 2 ||
		e.playerHP() != hp-7 || !e.mira2().HasFromSource(srd521.ConditionPoisoned, srd521.QuasitRendSource) {
		t.Fatalf("actual Rend %+v %s", hits, result.Narrative)
	}
	timed := e.encounter().Timed
	if len(timed) != 1 || !timed[0].AtStart || timed[0].EndsOn != q || timed[0].HolderID != e.mira {
		t.Fatalf("source-owned next turn %+v", timed)
	}
	calls := e.dice.calls
	if replay := e.confirm(reqs[win]); !jsonEqual(t, replay, result) || e.dice.calls != calls {
		t.Fatal("replay changed")
	}
	// Its real Magic Resistance uses both saved dice, not Fire immunity or
	// inferred Advantage on a mundane hit. Blight's 24 rolled Damage halves.
	e.dice.queue = []int{3, 3, 3, 3, 3, 3, 3, 3, 3, 20}
	cast := e.cast("blight", 4, q)
	if !strings.Contains(cast.Results[0].Outcome, "succeeds") || e.npcHP(q) != 8 {
		t.Fatalf("Magic Resistance %+v hp=%d", cast, e.npcHP(q))
	}
	miss, _ := e.turnWith(2, 2)
	if len(miss.NPC) != 1 || miss.NPC[0].Outcome != "miss" || miss.NPC[0].Condition != "" || e.mira2().HasFromSource(srd521.ConditionPoisoned, srd521.QuasitRendSource) || len(e.encounter().Timed) != 0 {
		t.Fatalf("source next turn did not expire before a miss: %+v", miss)
	}
}

func TestIntegrationQuasitRendOpportunity(t *testing.T) {
	e := newCircleEnv(t, "Quasit opportunity")
	q := e.startRoster("Quasit", srd521.FoeQuasit, 25, 5)
	hp := e.playerHP()
	e.dice.calls = 0
	e.dice.queue = []int{18, 4}
	req := e.request(game.ActionIntent{Kind: combat.EncounterRetreat, ActorID: e.mira})
	result := e.confirmTwice(req)
	hits := opportunityReceipts(t, result)
	if len(hits) != 1 || hits[0].Weapon != "Rend" || hits[0].Condition != srd521.QuasitRendPoisoned || hits[0].Damage != 7 || e.playerHP() != hp-7 ||
		e.dice.calls != 2 || e.encounter().DistanceTo(q) != 10 || !e.mira2().HasFromSource(srd521.ConditionPoisoned, srd521.QuasitRendSource) {
		t.Fatalf("actual opportunity %+v %s", hits, result.Narrative)
	}
	e.dice.queue = []int{2}
	e.action(combat.EncounterEndTurn)
	if e.mira2().HasFromSource(srd521.ConditionPoisoned, srd521.QuasitRendSource) {
		t.Fatal("Opportunity Poisoned did not expire at the source start")
	}
}

func TestIntegrationQuasitRendOnRuledAlly(t *testing.T) {
	e := newCircleEnv(t, "Quasit strikes a ruled nearby ally")
	q := e.creature("Quasit", 25, 30, "none")
	hound := e.creature("Hound", 30, 30, "none")
	var qFacts map[string]any
	e.must(json.Unmarshal([]byte(rosterRuling(t, e.mira, srd521.FoeQuasit, 30)), &qFacts))
	qFacts["encounter_group"] = "pair"
	qFacts["within_5_feet"] = []uuid.UUID{hound}
	_, v, err := srd521.BeastRecord("wolf-v1")
	e.must(err)
	allyFacts := map[string]any{"profile": "wolf-v1", "actor_id": e.mira, "encounter_group": "pair", "side": "ally", "distance_feet": 30,
		"line_of_sight": true, "cover": "none", "pack_ally": map[string]any{"present": false},
		"beast": map[string]any{"version": v, "action_id": "bite", "target_size": "medium"}}
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, q, e.encode(qFacts))
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, hound, e.encode(allyFacts))
	e.dice.queue = []int{18, 2, 1}
	e.confirm(e.request(game.ActionIntent{Kind: combat.EncounterStart, ActorID: e.mira}, q))
	if len(e.encounter().Allies()) != 1 {
		t.Fatal("current ruled ally missing")
	}
	original := e.playerHP()
	e.dice.queue = []int{18, 4, 2, 2}
	result := e.action(combat.EncounterEndTurn)
	hits := payloadOf(t, result).NPC
	if len(hits) != 2 || hits[0].Weapon != "Rend" || hits[0].TargetID != hound.String() || hits[0].Damage != 7 ||
		hits[0].Condition != srd521.QuasitRendPoisoned || hits[1].TargetID != q.String() || hits[1].Outcome != "miss" ||
		!e.actorOf(hound).HasFromSource(srd521.ConditionPoisoned, srd521.QuasitRendSource) || e.mira2().Has(srd521.ConditionPoisoned) || e.playerHP() != original {
		t.Fatalf("ally target and poison %+v %s", hits, result.Narrative)
	}
}
