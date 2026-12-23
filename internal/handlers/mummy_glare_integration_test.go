//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"strconv"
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

func (e *circleEnv) placeMummy(name, size string, distance int) uuid.UUID {
	e.t.Helper()
	id := e.creature(name, 58, distance, "none")
	var ruling map[string]any
	e.must(json.Unmarshal([]byte(rosterRuling(e.t, e.mira, srd521.FoeMummy, distance)), &ruling))
	ruling["foe"].(map[string]any)["size"] = size
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, id, e.encode(ruling))
	return id
}

func (e *circleEnv) startMummy(id uuid.UUID) {
	e.t.Helper()
	e.dice.queue = []int{18, 1}
	e.confirm(e.request(game.ActionIntent{Kind: combat.EncounterStart, ActorID: e.mira}, id))
	if !e.encounter().Active().Player {
		e.t.Fatal("player did not act first")
	}
}

func (e *circleEnv) mummyImmunity(source, target uuid.UUID) string {
	e.t.Helper()
	return e.scalar(`SELECT COALESCE((SELECT expires_at::text FROM srd521_mummy_glare_immunities
		WHERE campaign_id=$1 AND source_id=$2 AND recipient_id=$3),'')`, e.campaign, source, target)
}

func (e *circleEnv) setMummyClock(now int) {
	e.t.Helper()
	e.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,$2,$3,$4,$5)
		ON CONFLICT(campaign_id) DO UPDATE SET day=EXCLUDED.day,hour=EXCLUDED.hour,minute=EXCLUDED.minute,second=EXCLUDED.second`,
		e.campaign, now/86400+1, now/3600%24, now/60%60, now%60)
}

type mummyResult struct {
	Saves []struct {
		Save    srd521.SaveRoll `json:"save"`
		Outcome string          `json:"outcome"`
	} `json:"mummy_glare_saves"`
}

func glareOf(t *testing.T, turn *engine.TurnResult) mummyResult {
	t.Helper()
	var r mummyResult
	if err := json.Unmarshal(turn.AppliedToolCalls[0].Result, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestIntegrationMummyStatsGlareAndCasterNextTurn(t *testing.T) {
	e := newCircleEnv(t, "Mummy exact stats and Glare")
	invalid := e.placeMummy("Unruled size", "huge", 60)
	mummy := e.placeMummy("Mummy", "small", 60)
	p := e.prepare(game.ActionIntent{Kind: combat.EncounterStart, ActorID: e.mira})
	for _, tgt := range p.Targets {
		if tgt.ID == invalid {
			t.Fatal("unknown size offered")
		}
	}
	// Unrelated fear remains after the Mummy's own timed instance expires.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}',$2::jsonb) WHERE id=$1`, e.mira, e.encode(map[string]any{"instances": []map[string]any{{"id": "unrelated", "source": srd521.FearSource, "condition": "frightened", "creator": mummy}}}))
	e.startMummy(mummy)
	a := e.actorOf(mummy)
	if a.HP != 58 || a.MaxHP != 58 || a.Size != "small" || a.Speed != 20 || a.Initiative != 0 {
		t.Fatalf("native stats %+v", a)
	}
	e.dice.queue = []int{18, 18, 1, 1, 3}
	fire := e.cast("fire-bolt", 0, mummy)
	if fire.Total != 5 || e.npcHP(mummy) != 48 {
		t.Fatalf("fire vulnerability %+v hp %d", fire, e.npcHP(mummy))
	}
	intent := game.ActionIntent{Kind: combat.EncounterEndTurn, ActorID: e.mira}
	before := campaignSnapshot(t, e.campaign)
	p = e.prepare(intent)
	calls := e.dice.calls
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "DC 11 Wisdom") || campaignSnapshot(t, e.campaign) != before || e.dice.calls != calls {
		t.Fatalf("preview %+v", p)
	}
	req := e.request(intent)
	restore := rejectWrite(t, "session_logs", "INSERT")
	e.dice.queue = []int{3}
	_, err := e.engine().ConfirmAction(t.Context(), e.campaign, req)
	restore()
	if err == nil || campaignSnapshot(t, e.campaign) != before || e.mira2().HasFromSource(srd521.ConditionFrightened, srd521.MummyGlareSource) {
		t.Fatal("failed-save condition or its expiry escaped a later history failure")
	}
	e.dice.queue = []int{3}
	turn := e.confirmTwice(req)
	r := glareOf(t, turn)
	if len(r.Saves) != 1 || r.Saves[0].Save.DC != 11 || r.Saves[0].Save.Total != 10 || r.Saves[0].Outcome != "frightened" || e.storedPoisonOrParalysis() ||
		!e.mira2().HasFromSource(srd521.ConditionFrightened, srd521.MummyGlareSource) || e.mummyImmunity(mummy, e.mira) != "" ||
		len(payloadOf(t, turn).NPC) != 0 {
		t.Fatalf("glare %+v %s", r, turn.Narrative)
	}
	if timed := e.encounter().Timed; len(timed) != 1 || timed[0].EndsOn != mummy || !timed[0].SkipApplied || timed[0].AtStart {
		t.Fatalf("source timing %+v", timed)
	}
	// Becoming Invisible doesn't end lasting fear. No new Glare can occur next
	// turn, but the source must remove only its old instance.
	e.entitle("invisibility")
	e.cast("invisibility", 2, e.mira)
	if !e.mira2().HasFromSource(srd521.ConditionFrightened, srd521.MummyGlareSource) || e.mira2().SpellInvisible == "" {
		t.Fatal("premature expiry")
	}
	calls = e.dice.calls
	turn = e.action(combat.EncounterEndTurn)
	if e.dice.calls != calls || len(glareOf(t, turn).Saves) != 0 || e.mira2().HasFromSource(srd521.ConditionFrightened, srd521.MummyGlareSource) ||
		!e.mira2().HasFromSource(srd521.ConditionFrightened, srd521.FearSource) || len(e.encounter().Timed) != 0 {
		t.Fatalf("next mummy turn ends source only: %s", turn.Narrative)
	}
}

// #2091, #2103: Brave gives a Halfling Advantage on the save against Dreadful
// Glare, whose failure would be the Frightened condition. A Human rolls once.
func TestIntegrationBraveAgainstDreadfulGlare(t *testing.T) {
	for species, dice := range map[string]int{"halfling": 2, "human": 1} {
		e := createdSpecies(t, "fighter", "criminal", "a", species, "")
		e.startMummy(e.placeMummy("Mummy", "medium", 60))
		e.dice.queue = []int{3, 19}
		turn := e.action(combat.EncounterEndTurn)
		r := glareOf(t, turn)
		if len(r.Saves) != 1 || len(r.Saves[0].Save.Dice) != dice || strings.Contains(turn.Narrative, "(Brave)") != (dice == 2) ||
			e.mira2().HasFromSource(srd521.ConditionFrightened, srd521.MummyGlareSource) != (dice == 1) {
			t.Errorf("%s: %+v %s", species, r, turn.Narrative)
		}
	}
}

func (e *circleEnv) storedPoisonOrParalysis() bool {
	a := e.mira2()
	return a.Has(srd521.ConditionParalyzed) || a.Has(srd521.ConditionPoisoned)
}

func TestIntegrationMummyGlareSightRangeAndImmunityBoundary(t *testing.T) {
	for _, tc := range []struct {
		name      string
		distance  int
		invisible bool
		gap       int
	}{{"one foot too far after moving", 81, false, 0}, {"invisible", 60, true, 0}, {"one second early", 60, false, 1}, {"exact expiry", 60, false, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			e := newCircleEnv(t, tc.name)
			mummy := e.placeMummy("Mummy", "medium", tc.distance)
			e.entitle("invisibility")
			e.startMummy(mummy)
			if tc.invisible {
				e.cast("invisibility", 2, e.mira)
				if e.mira2().SpellInvisible == "" {
					t.Fatal("actual Invisibility not projected")
				}
			}
			intent := game.ActionIntent{Kind: combat.EncounterEndTurn, ActorID: e.mira}
			req := e.request(intent)
			if tc.distance > 60 || tc.invisible {
				calls := e.dice.calls
				if turn := e.confirm(req); len(glareOf(t, turn).Saves) != 0 || e.dice.calls != calls {
					t.Fatalf("invalid target: %s", turn.Narrative)
				}
				return
			}
			before := campaignSnapshot(t, e.campaign)
			// On the Mummy's turn, the exact 4+7 meets DC 11.
			for _, stage := range [][2]string{{"srd521_mummy_glare_immunities", "INSERT"}, {"session_logs", "INSERT"}, {"turn_attempts", "INSERT"}} {
				restore := rejectWrite(t, stage[0], stage[1])
				e.dice.queue = []int{4}
				_, err := e.engine().ConfirmAction(t.Context(), e.campaign, req)
				restore()
				if err == nil || campaignSnapshot(t, e.campaign) != before || e.mummyImmunity(mummy, e.mira) != "" {
					t.Fatalf("rollback %v: %v", stage, err)
				}
			}
			other := req
			other.ActionID = uuid.New()
			reqs := []engine.PreparedAction{req, other}
			results := make([]*engine.TurnResult, 2)
			fail := make([]error, 2)
			var wg sync.WaitGroup
			for i, v := range reqs {
				en, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(&fallFaces{faces: []int{4}}))
				e.must(err)
				wg.Add(1)
				go func() { defer wg.Done(); results[i], fail[i] = en.ConfirmAction(t.Context(), e.campaign, v) }()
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
			success := results[win]
			r := glareOf(t, success)
			if len(r.Saves) != 1 || r.Saves[0].Save.Total != 11 || r.Saves[0].Outcome != "immune-to-this-mummy" || e.mummyImmunity(mummy, e.bram) != "" {
				t.Fatalf("success %+v", r)
			}
			expiry, err := strconv.Atoi(e.mummyImmunity(mummy, e.mira))
			e.must(err)
			if expiry != 28800+srd521.MummyGlareImmunitySeconds {
				t.Fatalf("deadline=%d", expiry)
			}
			calls := e.dice.calls
			if !jsonEqual(t, e.confirm(reqs[win]), success) || e.dice.calls != calls {
				t.Fatal("replay changed")
			}
			e.setMummyClock(expiry - tc.gap)
			e.dice.queue = []int{3}
			next := e.action(combat.EncounterEndTurn)
			if r := glareOf(t, next); len(r.Saves) != 1-tc.gap || e.dice.calls != calls+1-tc.gap || e.mira2().HasFromSource(srd521.ConditionFrightened, srd521.MummyGlareSource) != (tc.gap == 0) {
				t.Fatalf("boundary %d: %+v %s", tc.gap, r, next.Narrative)
			}
		})
	}
}

func TestIntegrationMummyGlareImmunityIsNotShared(t *testing.T) {
	e := newCircleEnv(t, "Two distinct Mummy identities")
	a := e.placeMummy("Mummy A", "medium", 60)
	b := e.placeMummy("Mummy B", "small", 60)
	e.startMummy(a)
	e.dice.queue = []int{20}
	first := e.action(combat.EncounterEndTurn)
	if len(glareOf(t, first).Saves) != 1 || e.mummyImmunity(a, e.mira) == "" || e.mummyImmunity(b, e.mira) != "" {
		t.Fatal(first.Narrative)
	}
	e.dice.queue = []int{18, 10, 10, 10}
	e.cast("fire-bolt", 0, a)
	if e.npcHP(a) != 0 || e.encounter().Status == "active" {
		t.Fatal("A encounter did not end")
	}
	e.startMummy(b)
	e.dice.queue = []int{3}
	second := e.action(combat.EncounterEndTurn)
	if len(glareOf(t, second).Saves) != 1 || !e.mira2().HasFromSource(srd521.ConditionFrightened, srd521.MummyGlareSource) || e.mummyImmunity(b, e.mira) != "" {
		t.Fatalf("other Mummy was prevented from forcing its real save: %s", second.Narrative)
	}
}
