//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"github.com/go-chi/chi/v5"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"github.com/google/uuid"
)

func TestIntegrationDruidicPrivateAuthoredInscription(t *testing.T) {
	e := newDruidEnv(t, "Druidic writing", druidOptions{level: 1, wisdom: 16}, "cure-wounds")
	e.exec(`UPDATE locations SET player_known=true WHERE id=$1`, e.location)
	ne := e.engine()
	ctx := t.Context()
	pre := func(actor uuid.UUID) engine.DruidicPreview {
		p, err := ne.PreviewDruidic(ctx, e.campaign, testUserID, actor)
		e.must(err)
		return p
	}
	conf := func(req engine.DruidicRequest) engine.DruidicReceipt {
		r, err := ne.ConfirmDruidic(ctx, e.campaign, testUserID, req)
		e.must(err)
		return r
	}
	counts := func() (string, string) {
		return e.scalar(`SELECT COUNT(*)::text FROM srd521_druidic_inscriptions WHERE campaign_id=$1`, e.campaign), e.scalar(`SELECT COUNT(*)::text FROM srd521_druidic_receipts WHERE campaign_id=$1`, e.campaign)
	}
	left := pre(e.mira)
	stranger := pre(e.bram)
	if !left.Known || left.Source == nil || stranger.Known || len(stranger.Text) != 0 || len(left.Text) != 0 {
		t.Fatalf("previews %+v %+v", left, stranger)
	}
	secret := "Heron waits by the alder. <not markup>"
	draft := engine.DruidicRequest{Actor: e.mira, ID: uuid.New(), Revision: left.Revision, Kind: "write", Text: secret}
	reject := rejectWrite(t, "session_logs", "INSERT")
	_, err := ne.ConfirmDruidic(ctx, e.campaign, testUserID, draft)
	reject()
	if err == nil || !strings.Contains(err.Error(), "injected stage failure") {
		t.Fatalf("rollback error %v", err)
	}
	if i, r := counts(); i != "0" || r != "0" {
		t.Fatalf("rollback %s inscriptions %s receipts", i, r)
	}
	// Distinct actions sharing one source revision may not both commit.
	var wg sync.WaitGroup
	outcomes := make([]error, 2)
	requests := []engine.DruidicRequest{draft, draft}
	requests[1].ID = uuid.New()
	for i := range requests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, outcomes[i] = e.engine().ConfirmDruidic(ctx, e.campaign, testUserID, requests[i])
		}()
	}
	wg.Wait()
	winner := -1
	for i, result := range outcomes {
		if result == nil {
			if winner >= 0 {
				t.Fatal("both writers committed")
			}
			winner = i
		} else if !errors.Is(result, engine.ErrActionRefresh) && !errors.Is(result, engine.ErrTurnInProgress) {
			t.Fatal(result)
		}
	}
	if winner < 0 {
		t.Fatalf("no winner %v", outcomes)
	}
	if !conf(requests[winner]).Written {
		t.Fatal("same-ID replay not confirmed")
	}
	if i, r := counts(); i != "1" || r != "1" {
		t.Fatalf("replay %s inscriptions %s receipts", i, r)
	}
	changed := requests[winner]
	changed.Text = "different"
	if _, err = ne.ConfirmDruidic(ctx, e.campaign, testUserID, changed); !errors.Is(err, engine.ErrActionIDConflict) {
		t.Fatalf("different payload %v", err)
	}
	readHTTP := func(owner, actor uuid.UUID) (int, string) {
		h := &handlers.ActionHandlers{Engine: ne}
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(owner).Authenticate)
		router.Get("/campaigns/{id}/character/druidic", h.Druidic)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/campaigns/"+e.campaign.String()+"/character/druidic?actor_id="+actor.String(), nil))
		return w.Code, w.Body.String()
	}
	if code, body := readHTTP(testUserID, e.mira); code != 200 || !strings.Contains(body, "Heron") {
		t.Fatalf("known HTTP %d %s", code, body)
	}
	if code, body := readHTTP(testUserID, e.bram); code != 200 || strings.Contains(body, "Heron") {
		t.Fatalf("nonknower HTTP %d %s", code, body)
	}
	if code, body := readHTTP(uuid.New(), e.mira); code != 404 || strings.Contains(body, "Heron") {
		t.Fatalf("foreign HTTP %d %s", code, body)
	}
	if p := pre(e.mira); len(p.Text) != 1 || p.Text[0] != secret {
		t.Fatalf("automatic knower read %+v", p)
	}
	if p := pre(e.bram); p.Revision != stranger.Revision || len(p.Text) != 0 {
		t.Fatalf("hidden existence oracle %+v", p)
	}
	blocked := engine.DruidicRequest{Actor: e.bram, ID: uuid.New(), Revision: stranger.Revision, Kind: "write", Text: secret}
	if _, err = ne.ConfirmDruidic(ctx, e.campaign, testUserID, blocked); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("nonknower write %v", err)
	}
	mod := e.sheetOf(e.bram).Skills["investigation"].Value
	e.dice.face = 14 - mod
	fail := engine.DruidicRequest{Actor: e.bram, ID: uuid.New(), Revision: stranger.Revision, Kind: "search"}
	if r := conf(fail); r.Presence || len(r.Text) != 0 || r.Check == nil || r.Check.Total != 14 {
		t.Fatalf("failed discovery %+v", r)
	}
	e.dice.face = 15 - mod
	find := engine.DruidicRequest{Actor: e.bram, ID: uuid.New(), Revision: pre(e.bram).Revision, Kind: "search"}
	if r := conf(find); !r.Presence || len(r.Text) != 0 || r.Check == nil || r.Check.Total != 15 {
		t.Fatalf("presence-only discovery %+v", r)
	}
	if calls := e.dice.calls; conf(find).Check.Total != 15 || e.dice.calls != calls {
		t.Fatal("replay rerolled")
	}
	if r, err := ne.DruidicResult(ctx, e.campaign, uuid.New(), e.bram, find.ID); err != nil || r != nil {
		t.Fatalf("foreign receipt %+v %v", r, err)
	}
	if r, err := ne.DruidicResult(ctx, e.campaign, testUserID, e.mira, find.ID); err != nil || r != nil {
		t.Fatalf("wrong actor receipt %+v %v", r, err)
	}
	if _, err = ne.PreviewDruidic(ctx, e.campaign, uuid.New(), e.mira); !errors.Is(err, engine.ErrRulingNotFound) {
		t.Fatalf("foreign preview %v", err)
	}
	if raw := e.scalar(`SELECT jsonb_agg(to_jsonb(l))::text FROM session_logs l WHERE campaign_id=$1`, e.campaign); strings.Contains(raw, secret) || strings.Contains(raw, "Heron") || strings.Contains(raw, "Druidic") {
		t.Fatal("public history disclosed hidden content")
	}
	var moved uuid.UUID
	e.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,player_known) VALUES ($1,'Clearing',true) RETURNING id`, e.campaign).Scan(&moved))
	stale := engine.DruidicRequest{Actor: e.mira, ID: uuid.New(), Revision: pre(e.mira).Revision, Kind: "search"}
	e.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, e.mira, moved)
	if _, err = ne.ConfirmDruidic(ctx, e.campaign, testUserID, stale); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("stale location action %v", err)
	}
	if p := pre(e.mira); len(p.Text) != 0 {
		raw, _ := json.Marshal(p)
		t.Fatalf("outside location %s", raw)
	}
}
