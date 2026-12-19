//go:build integration

package handlers_test

import (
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

func TestIntegrationSpriteNeedleSwordAndRoster(t *testing.T) {
	e := newCircleEnv(t, "Exact Sprite Needle Sword")
	sprite := e.startRoster("Sprite", srd521.FoeSprite, 10, 5)
	if a := e.actorOf(sprite); a.Size != "tiny" || a.HP != 10 || a.MaxHP != 10 || a.Initiative != 5 || a.Speed != 10 {
		t.Fatalf("Sprite stats %+v", a)
	}
	intent := game.ActionIntent{Kind: combat.EncounterEndTurn, ActorID: e.mira}
	before := campaignSnapshot(t, e.campaign)
	p := e.prepare(intent)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Needle Sword") || campaignSnapshot(t, e.campaign) != before {
		t.Fatalf("inert preview %+v", p)
	}
	req := e.request(intent)
	hp := e.playerHP()
	for _, stage := range [][2]string{{"player_characters", "UPDATE"}, {"session_logs", "INSERT"}, {"turn_attempts", "INSERT"}} {
		restore := rejectWrite(t, stage[0], stage[1])
		e.dice.queue = []int{18, 4}
		_, err := e.engine().ConfirmAction(t.Context(), e.campaign, req)
		restore()
		if err == nil || campaignSnapshot(t, e.campaign) != before || e.playerHP() != hp {
			t.Fatalf("rollback %v: %v", stage, err)
		}
	}
	other := req
	other.ActionID = uuid.New()
	reqs := []engine.PreparedAction{req, other}
	results := make([]*engine.TurnResult, 2)
	fail := make([]error, 2)
	var wg sync.WaitGroup
	for i, r := range reqs {
		en, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(&fallFaces{faces: []int{18, 4}}))
		e.must(err)
		wg.Add(1)
		go func() { defer wg.Done(); results[i], fail[i] = en.ConfirmAction(t.Context(), e.campaign, r) }()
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
	hits := payloadOf(t, results[win]).NPC
	if len(hits) != 1 || hits[0].Weapon != "Needle Sword" || hits[0].Modifier.Value != 6 || hits[0].Damage != 8 || hits[0].DamageType != "piercing" || hits[0].SaveRider != nil || hits[0].Condition != "" || e.mira2().Has(srd521.ConditionCharmed) || e.playerHP() != hp-8 {
		t.Fatalf("real Needle Sword %+v %s", hits, results[win].Narrative)
	}
	calls := e.dice.calls
	if !jsonEqual(t, e.confirm(reqs[win]), results[win]) || e.dice.calls != calls || e.playerHP() != hp-8 {
		t.Fatal("replay changed")
	}
}
