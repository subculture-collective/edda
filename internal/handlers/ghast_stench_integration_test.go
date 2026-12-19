//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"fmt"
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

func (e *circleEnv) placeStenchGhast(name string, distance int, group string) uuid.UUID {
	e.t.Helper()
	id := e.creature(name, 36, distance, "none")
	raw := rosterRuling(e.t, e.mira, srd521.FoeGhast, distance)
	if group != "" {
		raw = strings.TrimSuffix(raw, "}") + fmt.Sprintf(`,"encounter_group":%q}`, group)
	}
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, id, raw)
	return id
}

type stenchResult struct {
	Saves []struct {
		Save    srd521.SaveRoll `json:"save"`
		Outcome string          `json:"outcome"`
	} `json:"ghast_stench_saves"`
}

func stenchOf(t *testing.T, turn *engine.TurnResult) stenchResult {
	t.Helper()
	var r stenchResult
	if err := json.Unmarshal(turn.AppliedToolCalls[0].Result, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func (e *circleEnv) stenchClock(now int) {
	e.t.Helper()
	e.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,$2,$3,$4,$5)
		ON CONFLICT(campaign_id) DO UPDATE SET day=EXCLUDED.day,hour=EXCLUDED.hour,minute=EXCLUDED.minute,second=EXCLUDED.second`,
		e.campaign, now/86400+1, now/3600%24, now/60%60, now%60)
}

func (e *circleEnv) stenchImmunity(source, target uuid.UUID) string {
	e.t.Helper()
	return e.scalar(`SELECT COALESCE((SELECT expires_at::text FROM srd521_ghast_stench_immunities
		WHERE campaign_id=$1 AND source_id=$2 AND recipient_id=$3),'')`, e.campaign, source, target)
}

func TestIntegrationGhastStenchFirstTurnAndSources(t *testing.T) {
	ctx := t.Context()
	e := newCircleEnv(t, "Two Ghasts")
	a := e.placeStenchGhast("First Ghast", 5, "pair")
	b := e.placeStenchGhast("Second Ghast", 5, "pair")
	intent := game.ActionIntent{Kind: combat.EncounterStart, ActorID: e.mira}
	first := e.request(intent, a)
	before := campaignSnapshot(t, e.campaign)
	if !e.prepare(intent).Available || e.dice.calls != 0 || campaignSnapshot(t, e.campaign) != before {
		t.Fatal("inert preview")
	}
	// Player first: exact DC10 rolls at five feet. 8+2 succeeds against A
	// while 7+2 fails against B. Neither a second target nor B gets immunity.
	for _, stage := range [][2]string{{"srd521_ghast_stench_immunities", "INSERT"}, {"session_logs", "INSERT"}, {"turn_attempts", "INSERT"}} {
		restore := rejectWrite(t, stage[0], stage[1])
		e.dice.queue = []int{18, 2, 1, 8, 7}
		_, err := e.engine().ConfirmAction(ctx, e.campaign, first)
		restore()
		if err == nil || e.stenchImmunity(a, e.mira) != "" || campaignSnapshot(t, e.campaign) != before {
			t.Fatalf("rollback %v: %v", stage, err)
		}
	}
	second := first
	second.ActionID = uuid.New()
	requests := []engine.PreparedAction{first, second}
	results := make([]*engine.TurnResult, 2)
	fail := make([]error, 2)
	var wg sync.WaitGroup
	for i, req := range requests {
		en, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(&fallFaces{faces: []int{18, 2, 1, 8, 7}}))
		e.must(err)
		wg.Add(1)
		go func() { defer wg.Done(); results[i], fail[i] = en.ConfirmAction(ctx, e.campaign, req) }()
	}
	wg.Wait()
	winner := -1
	for i, err := range fail {
		if err == nil {
			if winner >= 0 {
				t.Fatal("double commit")
			}
			winner = i
		} else if !errors.Is(err, engine.ErrActionRefresh) && !errors.Is(err, engine.ErrTurnInProgress) {
			t.Fatal(err)
		}
	}
	if winner < 0 {
		t.Fatal(fail)
	}
	r := stenchOf(t, results[winner])
	if len(r.Saves) != 2 || r.Saves[0].Save.DC != 10 || r.Saves[0].Save.Total != 10 || r.Saves[0].Outcome != "immune-to-this-ghast" || r.Saves[1].Save.Total != 9 || r.Saves[1].Outcome != "poisoned" || !e.mira2().Has(srd521.ConditionPoisoned) {
		t.Fatalf("first own turn: %+v %s", r, results[winner].Narrative)
	}
	if e.stenchImmunity(a, e.mira) != "115200" || e.stenchImmunity(b, e.mira) != "" || e.stenchImmunity(a, e.bram) != "" {
		t.Fatal("misbound immunity")
	}
	calls := e.dice.calls
	if replay := e.confirm(requests[winner]); !jsonEqual(t, replay, results[winner]) || e.dice.calls != calls {
		t.Fatal("replayed stench")
	}
	e.dice.queue = []int{2, 2, 20} // two missed bites, then B's only save
	turn := e.action(combat.EncounterEndTurn)
	if r := stenchOf(t, turn); len(r.Saves) != 1 || !r.Saves[0].Save.Success || e.mira2().Has(srd521.ConditionPoisoned) || e.stenchImmunity(b, e.mira) == "" {
		t.Fatalf("next own turn: %+v %s", r, turn.Narrative)
	}
}

func TestIntegrationGhastStenchDistanceAndExactImmunityBoundary(t *testing.T) {
	for _, secondsEarly := range []int{1, 0} {
		t.Run(fmt.Sprintf("expiry-%d", secondsEarly), func(t *testing.T) {
			e := newCircleEnv(t, "Ghast boundary")
			ghast := e.placeStenchGhast("Ghast", 6, "")
			e.dice.queue = []int{18, 1}
			turn := e.confirm(e.request(game.ActionIntent{Kind: combat.EncounterStart, ActorID: e.mira}, ghast))
			if len(stenchOf(t, turn).Saves) != 0 || e.dice.calls != 2 {
				t.Fatalf("six feet: %s", turn.Narrative)
			}
			// Actual approach to the Ghast enters the area but spends no die.
			e.dice.calls = 0
			moved := e.action(combat.EncounterApproach)
			if e.encounter().DistanceTo(ghast) > 5 || e.dice.calls != 0 || len(stenchOf(t, moved).Saves) > 0 {
				t.Fatalf("entry: %s", moved.Narrative)
			}
			e.dice.queue = []int{2, 20}
			success := e.action(combat.EncounterEndTurn)
			if r := stenchOf(t, success); len(r.Saves) != 1 || r.Saves[0].Outcome != "immune-to-this-ghast" {
				t.Fatalf("success: %+v %s", r, success.Narrative)
			}
			expires, err := strconv.Atoi(e.stenchImmunity(ghast, e.mira))
			e.must(err)
			now, err := game.ReadSpellClock(t.Context(), testPool, e.campaign)
			e.must(err)
			if expires-now != 86400 {
				t.Fatalf("expiry %d now %d", expires, now)
			}

			// Seed the authoritative campaign time, then the genuine next
			// combat round adds six seconds and starts the recipient's turn.
			e.stenchClock(expires - 6 - secondsEarly)
			e.dice.calls = 0
			e.dice.queue = []int{2, 7}
			end := e.request(game.ActionIntent{Kind: combat.EncounterEndTurn, ActorID: e.mira})
			next := e.confirmTwice(end)
			count := 1 - secondsEarly
			if r := stenchOf(t, next); len(r.Saves) != count || e.dice.calls != 1+count || e.mira2().Has(srd521.ConditionPoisoned) != (count != 0) {
				t.Fatalf("time boundary: %+v %s %d rolls", r, next.Narrative, e.dice.calls)
			}
		})
	}
}

func TestIntegrationGhastStenchOnOtherCreatureOwnTurn(t *testing.T) {
	e := newCircleEnv(t, "Ghasts with known adjacency")
	a := e.placeStenchGhast("Ghast A", 5, "pair")
	b := e.placeStenchGhast("Ghast B", 5, "pair")
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,within_5_feet}',jsonb_build_array($2::text)) WHERE id=$1`, a, b.String())
	e.dice.queue = []int{18, 2, 1, 20, 20}
	e.confirm(e.request(game.ActionIntent{Kind: combat.EncounterStart, ActorID: e.mira}, a))
	// Each creature faces the other source at the start of its own turn.
	// A's natural 10 succeeds with CON +0. B's 9 fails, but a Ghast
	// is immune to Poisoned; failure does not give the 24-hour immunity.
	e.dice.queue = []int{10, 2, 9, 2}
	turn := e.action(combat.EncounterEndTurn)
	r := stenchOf(t, turn)
	if len(r.Saves) != 2 || r.Saves[0].Save.Total != 10 || r.Saves[0].Outcome != "immune-to-this-ghast" ||
		r.Saves[1].Save.Total != 9 || r.Saves[1].Outcome != "immune-to-condition" ||
		e.stenchImmunity(b, a) == "" || e.stenchImmunity(a, b) != "" || e.actorOf(b).Has(srd521.ConditionPoisoned) {
		t.Fatalf("NPC own turns %+v %s", r, turn.Narrative)
	}
}

func TestIntegrationGhastStenchImmunitySurvivesNextEncounter(t *testing.T) {
	e := newCircleEnv(t, "Same Ghast in a second encounter")
	e.entitle("inflict-wounds")
	ghast := e.placeStenchGhast("Ghast", 5, "")
	e.exec(`UPDATE npcs SET hp=35 WHERE id=$1`, ghast)
	begin := game.ActionIntent{Kind: combat.EncounterStart, ActorID: e.mira}
	e.dice.queue = []int{18, 1, 20}
	first := e.confirm(e.request(begin, ghast))
	id := e.encounter().ID
	if r := stenchOf(t, first); len(r.Saves) != 1 || r.Saves[0].Outcome != "immune-to-this-ghast" {
		t.Fatal(first.Narrative)
	}
	expires := e.stenchImmunity(ghast, e.mira)
	// Run the actual encounter completion through the owned damage spell.
	e.dice.queue = []int{10, 10, 10, 10, 10, 10, 10, 1}
	e.cast("inflict-wounds", 6, ghast)
	if e.npcHP(ghast) != 0 || e.encounter().Status == "active" {
		t.Fatal("the encounter did not complete")
	}
	// Establish the same world identity alive for the second test encounter.
	// This fixture reset doesn't propose any gameplay resurrection mechanic.
	e.exec(`UPDATE npcs SET hp=35,alive=true WHERE id=$1`, ghast)
	e.dice.calls = 0
	e.dice.queue = []int{18, 1}
	second := e.confirm(e.request(begin, ghast))
	if e.encounter().ID == id || e.dice.calls != 2 || len(stenchOf(t, second).Saves) != 0 || e.stenchImmunity(ghast, e.mira) != expires {
		t.Fatalf("immunity didn't survive a distinct encounter: %s", second.Narrative)
	}
}
