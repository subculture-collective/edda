//go:build integration

package handlers_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationPurchasedSignalWhistle(t *testing.T) {
	f := newCoinFixture(t, fighterStats(t), `{"srd521_gold":0,"srd521_cp":5}`)
	q := statedb.New(testPool)
	e, err := engine.New(testPool, nil, config.LLMConfig{})
	f.must(err)
	l := log.New(io.Discard)
	a := &handlers.ActionHandlers{Engine: e, Queries: q, Logger: l}
	c := &handlers.CampaignHandlers{Queries: q, Logger: l}
	const key = "isolated-purchased-whistle"
	token, err := auth.GenerateToken(testUserID, key, time.Hour)
	f.must(err)
	r := chi.NewRouter()
	r.Use(auth.NewJWTMiddleware(key, q, nil).Authenticate)
	r.Route("/campaigns/{id}", func(r chi.Router) {
		campaign := c.CampaignRoutes(r)
		campaign.Post("/economy/offers", handlers.AnyRulesWrite, a.OpenOffer)
		campaign.Post("/action/confirm", handlers.AnyRulesWrite, a.ConfirmAction)
	})
	call := func(path, body string, signed bool, status int) []byte {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if signed {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s: HTTP %d, want %d: %s", path, rec.Code, status, rec.Body)
		}
		return rec.Body.Bytes()
	}
	var offer game.EconomyRecord
	f.must(json.Unmarshal(call("/economy/offers", fmt.Sprintf(`{"location_id":%q,"direction":"sells","identity":%q}`, f.market, game.PurchasedSignalIdentity), true, http.StatusOK), &offer))
	confirm := func(req engine.PreparedAction, signed bool, status int) []byte {
		t.Helper()
		raw, err := json.Marshal(req)
		f.must(err)
		return call("/action/confirm", string(raw), signed, status)
	}
	buy := f.request(f.ready(coinQuery(srd521.TradeBuy, offer.ID.String(), "paid", "5cp")), uuid.Nil)
	confirm(buy, true, http.StatusOK)
	f.wantHolding(srd521.Coins{})
	var id uuid.UUID
	var props string
	f.must(testPool.QueryRow(f.ctx, `SELECT id,properties::text FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties->>'srd521_item'=$3`,
		f.campaign, f.actor, game.PurchasedSignalIdentity).Scan(&id, &props))
	if strings.Contains(props, "srd521_id") || !strings.Contains(props, buy.ActionID.String()) {
		t.Fatalf("unexpected acquisition: %s", props)
	}
	copyID := f.item("Other Signal Whistle", "misc", props, false, 1)
	f.unavailable(coinQuery(srd521.ItemUse, copyID.String()), "purchased Signal Whistle")
	before := f.snapshot()
	preview := f.preview(coinQuery(srd521.ItemUse, id.String()))
	if !preview.Available || preview.ExpectedRevision == "" || f.snapshot() != before ||
		len(preview.Costs) != 1 || preview.Costs[0].ResourceID != "utilize-action" || preview.Costs[0].Amount != 1 || len(preview.Targets) != 0 || len(preview.Options) != 1 || !strings.Contains(preview.Options[0], "600 feet") {
		t.Fatalf("no-target portable signal preview %+v", preview)
	}
	use := f.request(preview, uuid.Nil)
	confirm(use, false, http.StatusUnauthorized)
	f.rollsBack(use, "INSERT session_logs", "UPDATE campaigns")
	raw := confirm(use, true, http.StatusOK)
	again := confirm(use, true, http.StatusOK)
	if !jsonEqual(t, json.RawMessage(raw), json.RawMessage(again)) || !strings.Contains(string(raw), "can carry up to 600 feet") {
		t.Fatalf("wrong native result/replay: %s / %s", raw, again)
	}
	var history string
	f.must(testPool.QueryRow(f.ctx, `SELECT row_to_json(session_logs)::text FROM session_logs WHERE campaign_id=$1 ORDER BY turn_number DESC LIMIT 1`, f.campaign).Scan(&history))
	for _, private := range []string{id.String(), buy.ActionID.String(), "price_cp", "srd521_acquisition", "distance_feet", "heard"} {
		if strings.Contains(string(raw), private) || strings.Contains(history, private) {
			t.Fatalf("private fact or listener inference in receipt: %s", private)
		}
	}
	if !strings.Contains(history, "can carry up to 600 feet") || f.count(`SELECT quantity FROM items WHERE id=$1`, id) != 1 ||
		f.count(`SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND llm_response LIKE '%can carry up to 600 feet%'`, f.campaign) != 1 {
		t.Fatal("whistle should add one ordinary audible-range event and remain usable")
	}
}
