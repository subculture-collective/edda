//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/server"
	"github.com/charmbracelet/log"
	"github.com/google/uuid"
)

// paralyze rules a Paralyzed condition on an actor, as another source would.
func (e *circleEnv) paralyze(id uuid.UUID) {
	e.t.Helper()
	e.mutateEncounter(func(enc *combat.Encounter) {
		for i := range enc.Actors {
			if enc.Actors[i].ID != id {
				continue
			}
			held, err := enc.Actors[i].Conditions.WithInstance(srd521.ConditionInstance{ID: "test-hold", Condition: srd521.ConditionParalyzed, Source: "srd-5.2.1:spells/hold-person"})
			e.must(err)
			enc.Actors[i].Conditions = held
		}
	})
}

// #1699, #1701: actual known Ghast in a confirmed encounter, exact resistance
// rather than immunity, and a one-hit mixed damage receipt.
func TestIntegrationGhastStatisticsAndBite(t *testing.T) {
	e := newCircleEnv(t, "Ghast source")
	e.entitle("inflict-wounds")
	ghast := e.placeStenchGhast("Ghast", 5, "")
	e.dice.queue = []int{18, 1, 20}
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, ghast))
	if a := e.actorOf(ghast); a.HP != 36 || a.MaxHP != 36 || a.Speed != 30 {
		t.Fatalf("Ghast actor %+v", a)
	}
	if enc := e.encounter(); enc.Foe == nil || enc.Foe.Slug != srd521.FoeGhast {
		t.Fatal("wrong source")
	}

	// Actual 10 Necrotic from failed CON save loses exactly 5 HP.
	req := e.request(e.spell("inflict-wounds", 1), ghast)
	before, calls := campaignSnapshot(t, e.campaign), e.dice.calls
	if !e.prepare(req.Intent).Available || campaignSnapshot(t, e.campaign) != before || e.dice.calls != calls {
		t.Fatal("preview mutated")
	}
	for _, stage := range [][2]string{{"npcs", "UPDATE"}, {"session_logs", "INSERT"}, {"turn_attempts", "INSERT"}} {
		restore := rejectWrite(t, stage[0], stage[1])
		e.dice.queue = []int{5, 5, 1}
		_, err := e.engine().ConfirmAction(context.Background(), e.campaign, req)
		restore()
		if err == nil || campaignSnapshot(t, e.campaign) != before || e.npcHP(ghast) != 36 {
			t.Fatalf("rollback failed %v %v", stage, err)
		}
	}
	e.dice.queue = []int{5, 5, 1}
	result := e.confirmTwice(req)
	if e.npcHP(ghast) != 31 {
		t.Fatalf("Necrotic did not deal 5: hp=%d %s", e.npcHP(ghast), result.Narrative)
	}

	// The Ghast claws while Mira can be Paralyzed by it, and bites once she
	// is: a ruled Paralyzed condition makes this turn a Bite.
	end := game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterEndTurn}
	if p := e.prepare(end); !strings.Contains(strings.Join(p.Options, " "), "one Ghast Claw") {
		t.Fatalf("claw preview %+v", p)
	}
	e.paralyze(e.mira)

	// Actual end-turn preview uses the same source action, no hidden HP or
	// inferred multiattack. Simultaneous confirmations commit exactly one.
	p := e.prepare(end)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "one Ghast Bite") {
		t.Fatalf("preview %+v", p)
	}
	hp := e.playerHP()
	first := e.request(end)
	second := first
	second.ActionID = uuid.New()
	before = campaignSnapshot(t, e.campaign)
	for _, stage := range [][2]string{{"player_characters", "UPDATE"}, {"session_logs", "INSERT"}} {
		restore := rejectWrite(t, stage[0], stage[1])
		e.dice.queue = []int{15, 15, 4, 4, 4, 4, 4, 4}
		_, err := e.engine().ConfirmAction(context.Background(), e.campaign, first)
		restore()
		if err == nil || campaignSnapshot(t, e.campaign) != before || e.playerHP() != hp {
			t.Fatalf("Bite rollback failed %v %v", stage, err)
		}
	}
	requests := []engine.PreparedAction{first, second}
	results := make([]*engine.TurnResult, 2)
	failures := make([]error, 2)
	var wg sync.WaitGroup
	for i, request := range requests {
		en, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(&fallFaces{faces: []int{15, 15, 4, 4, 4, 4, 4, 4}}))
		e.must(err)
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], failures[i] = en.ConfirmAction(context.Background(), e.campaign, request)
		}()
	}
	wg.Wait()
	winner := -1
	for i, err := range failures {
		if err == nil {
			if winner != -1 {
				t.Fatal("both committed")
			}
			winner = i
		} else if !errors.Is(err, engine.ErrActionRefresh) && !errors.Is(err, engine.ErrTurnInProgress) {
			t.Fatal(err)
		}
	}
	if winner < 0 {
		t.Fatal("neither committed", failures)
	}
	r := payloadOf(t, results[winner]).NPC
	if len(r) != 1 || r[0].Weapon != "Bite" || r[0].Damage != 27 || len(r[0].FoeExtra) != 1 || r[0].FoeExtra[0].Damage != 16 || r[0].SaveRider != nil || e.playerHP() != hp-27 {
		t.Fatalf("single Bite %+v hp %d -> %d", r, hp, e.playerHP())
	}
	calls = e.dice.calls
	replay := e.confirm(requests[winner])
	if !jsonEqual(t, replay, results[winner]) || e.dice.calls != calls || e.playerHP() != hp-27 {
		t.Fatal("replay charged or rerolled")
	}
}

// The actual server and trusted terminal share this existing end-turn owner.
// The terminal witness uses the already qualified Spirit Guardians fixture,
// not a new caster grant. No new client behavior or public admission.
func TestIntegrationGhastWebAndTUI(t *testing.T) {
	g := newGuardianTable(t, 5)
	g.exec(`UPDATE npcs SET hp=36,name='Ghast' WHERE id=$1`, g.foe)
	g.setTarget(rosterRuling(t, g.cleric, srd521.FoeGhast, 5))
	g.start(19, 0, 19)
	ctx := engine.WithActor(context.Background(), g.cleric)
	intent := game.ActionIntent{Kind: combat.EncounterEndTurn}
	en := g.engine()
	before := campaignSnapshot(t, g.campaign)
	terminal, err := en.PreviewSpiritGuardians(ctx, g.campaign, intent)
	g.must(err)
	if !terminal.Available || !strings.Contains(strings.Join(terminal.Options, " "), "one Ghast Claw") {
		t.Fatalf("terminal %+v", terminal)
	}
	cfg := config.Config{}
	cfg.Server.JWTSecret = "ghast-transport-test"
	router := server.NewRouterWithProvider(log.New(io.Discard), en, g.queries, nil, testPool, testUserID, cfg, nil)
	call := func(user uuid.UUID, method, path, body string, status int) string {
		token, err := auth.GenerateToken(user, cfg.Server.JWTSecret, time.Hour)
		g.must(err)
		req := httptest.NewRequest(method, "/api/v1/campaigns/"+g.campaign.String()+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("HTTP %d %s", rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	path := "/character/action-preview?actor_id=" + g.cleric.String() + "&kind=" + combat.EncounterEndTurn
	if strings.Contains(call(uuid.New(), "GET", path, "", http.StatusNotFound), "Ghast") {
		t.Fatal("foreign preview leaked")
	}
	var web game.ActionPreview
	g.must(json.Unmarshal([]byte(call(testUserID, "GET", path, "", 200)), &web))
	if !web.Available || web.ExpectedRevision != terminal.ExpectedRevision || !jsonEqual(t, web.Options, terminal.Options) || campaignSnapshot(t, g.campaign) != before {
		t.Fatalf("client agreement web=%+v terminal=%+v", web, terminal)
	}
	request := engine.PreparedAction{ActionID: uuid.New(), Intent: terminal.Intent, ExpectedRevision: terminal.ExpectedRevision}
	raw, err := json.Marshal(request)
	g.must(err)
	call(uuid.New(), "POST", "/action/confirm", string(raw), http.StatusNotFound)
	if campaignSnapshot(t, g.campaign) != before {
		t.Fatal("foreign/cancel wrote")
	}
	g.dice.calls = 0
	// Claw: d20 15 hits, 2d6 show 6 and 6 (+3 = 15), and the save shows 20.
	g.dice.values = []int{14, 5, 5, 19}
	result := call(testUserID, "POST", "/action/confirm", string(raw), 200)
	if !strings.Contains(result, "Claw") || g.number(`SELECT hp FROM player_characters WHERE id=$1`, g.cleric) != 23 {
		t.Fatalf("Claw via HTTP hp=%d %s", g.number(`SELECT hp FROM player_characters WHERE id=$1`, g.cleric), result)
	}
	calls := g.dice.calls
	replay, err := en.ConfirmAction(ctx, g.campaign, request)
	g.must(err)
	if !strings.Contains(replay.Narrative, "Claw") || g.dice.calls != calls || g.number(`SELECT hp FROM player_characters WHERE id=$1`, g.cleric) != 23 {
		t.Fatal("TUI lost-receipt retry charged/rerolled")
	}
}
