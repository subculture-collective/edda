//go:build integration

package handlers_test

import (
	"errors"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationAgreedGlassBottleShatter(t *testing.T) {
	e := newCircleEnv(t, "Agreed Glass Bottle")
	e.entitle("shatter")
	bottle := e.object("Glass Bottle", 30, false, false)
	e.setMagical(bottle, false)
	declaration := game.GlassBottleDeclaration{Actor: e.mira, Object: bottle, Location: e.location, Profile: game.GlassBottleProfile}
	en := e.engine()
	if err := en.DeclareGlassBottle(t.Context(), e.campaign, testUserID, declaration); !errors.Is(err, engine.ErrRulingNotFound) {
		t.Fatalf("unagreed AC: %v", err)
	}
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_object,armor_class}','13'::jsonb) WHERE id=$1`, bottle)
	if err := en.DeclareGlassBottle(t.Context(), e.campaign, uuid.New(), declaration); !errors.Is(err, engine.ErrRulingNotFound) {
		t.Fatalf("foreign ruling: %v", err)
	}
	e.area("shatter", areaOptions{distance: 30, size: 10, objects: []uuid.UUID{bottle}})
	before := e.request(e.spell("shatter", 2), e.mira)
	e.must(en.DeclareGlassBottle(t.Context(), e.campaign, testUserID, declaration))
	hp := func() string {
		return e.scalar(`SELECT properties#>>'{srd521_agreed_glass_bottle,hp}' FROM npcs WHERE id=$1`, bottle)
	}
	if hp() != "2" {
		t.Fatalf("new profile HP %s", hp())
	}
	if _, err := en.ConfirmAction(t.Context(), e.campaign, before); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("profile did not stale cast: %v", err)
	}
	req := e.request(e.spell("shatter", 2), e.mira)
	if hp() != "2" {
		t.Fatal("preview damaged object")
	}
	for _, stage := range [][2]string{{"npcs", "UPDATE"}, {"session_logs", "INSERT"}} {
		snapshot := campaignSnapshot(t, e.campaign)
		inject := rejectWrite(t, stage[0], stage[1])
		_, err := en.ConfirmAction(t.Context(), e.campaign, req)
		inject()
		if err == nil || !strings.Contains(err.Error(), "injected stage failure") || hp() != "2" || campaignSnapshot(t, e.campaign) != snapshot {
			t.Fatalf("incomplete rollback at %v: %v", stage, err)
		}
	}
	e.dice.queue = []int{1, 1, 1}
	competing := req
	competing.ActionID = uuid.New()
	type attempt struct {
		request engine.PreparedAction
		result  *engine.TurnResult
		err     error
	}
	ch := make(chan attempt, 2)
	for _, proposal := range []engine.PreparedAction{req, competing} {
		go func() {
			result, err := en.ConfirmAction(t.Context(), e.campaign, proposal)
			ch <- attempt{proposal, result, err}
		}()
	}
	one, two := <-ch, <-ch
	if (one.err == nil) == (two.err == nil) {
		t.Fatalf("expected one winner: %v %v", one.err, two.err)
	}
	if one.err != nil {
		one, two = two, one
	}
	if _, err := en.ConfirmAction(t.Context(), e.campaign, two.request); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("loser could still act after winner: %v (raced error: %v)", err, two.err)
	}
	req = one.request
	r := receiptAs[srd521.CohortCastReceipt](t, one.result)
	if len(r.Results) != 1 || !strings.Contains(r.Results[0].Outcome, "Glass Bottle breaks") || hp() != "0" {
		t.Fatalf("persistent damage: %+v HP=%s", r, hp())
	}
	r = receiptAs[srd521.CohortCastReceipt](t, e.confirm(req))
	if len(r.Results) != 1 || !strings.Contains(r.Results[0].Outcome, "Glass Bottle breaks") || hp() != "0" {
		t.Fatalf("replay: %+v HP=%s", r, hp())
	}
	if e.prepare(e.spell("shatter", 2)).Available {
		t.Fatal("destroyed object offered")
	}
	if err := en.DeclareGlassBottle(t.Context(), e.campaign, testUserID, declaration); !errors.Is(err, engine.ErrRulingNotFound) {
		t.Fatalf("destroyed bottle reset: %v", err)
	}
}
