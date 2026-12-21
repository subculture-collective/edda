//go:build integration

package handlers_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationNativeWarlockEldritchScribing(t *testing.T) {
	c := newNativeWarlock(t)
	const secret = "isolated-eldritch-scribing"
	token, err := auth.GenerateToken(testUserID, secret, time.Hour)
	c.must(err)
	logger := log.New(io.Discard)
	ah := &handlers.ActionHandlers{Engine: c.engine(), Queries: c.queries, Logger: logger}
	owner := &handlers.CampaignHandlers{Queries: c.queries, Logger: logger}
	router := chi.NewRouter()
	router.Use(auth.NewJWTMiddleware(secret, c.queries, nil).Authenticate)
	router.Route("/campaigns/{id}", func(r chi.Router) {
		owner.CampaignRoutes(r).Post("/action/confirm", handlers.AnyRulesWrite, ah.ConfirmAction)
	})
	confirm := func(request engine.PreparedAction, authHeader bool) *httptest.ResponseRecorder {
		t.Helper()
		data, err := json.Marshal(request)
		c.must(err)
		req := httptest.NewRequest(http.MethodPost, "/campaigns/"+c.campaign.String()+"/action/confirm", bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		if authHeader {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	act := func(request engine.PreparedAction) *httptest.ResponseRecorder {
		t.Helper()
		rec := confirm(request, true)
		if rec.Code != http.StatusOK {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		return rec
	}
	act(c.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "b"}, uuid.Nil))
	start := c.request(game.ActionIntent{Kind: srd521.CraftStart, EntryID: srd521.EldritchScrollIdentity, Coins: &srd521.CoinTender{Paid: srd521.Coins{GP: 15}}}, uuid.Nil)
	if rec := confirm(start, false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unsigned start: %d", rec.Code)
	}
	act(start)
	act(start)
	var paid int
	c.must(testPool.QueryRow(t.Context(), `SELECT count(*) FROM srd521_coin_receipts WHERE campaign_id=$1 AND character_id=$2 AND action_id=$3`, c.campaign, c.actor, start.ActionID).Scan(&paid))
	if paid != 1 {
		t.Fatalf("expected one native payment receipt, got %d", paid)
	}

	var project uuid.UUID
	c.must(testPool.QueryRow(t.Context(), `SELECT id FROM srd521_crafting_projects WHERE campaign_id=$1 AND character_id=$2`, c.campaign, c.actor).Scan(&project))
	work := c.request(game.ActionIntent{Kind: srd521.CraftWorkday, EntryID: project.String(), Craft: &game.CraftSelection{Day: 1, Hours: 8}}, uuid.Nil)
	c.rollsBack(work, nil, [2]string{"items", "INSERT"}, [2]string{"session_logs", "INSERT"})
	act(work)
	act(work)
	var raw []byte
	var count int
	c.must(testPool.QueryRow(t.Context(), `SELECT count(*) FROM items WHERE campaign_id=$1 AND properties->>'srd521_item'=$2`, c.campaign, srd521.EldritchScrollIdentity).Scan(&count))
	c.must(testPool.QueryRow(t.Context(), `SELECT properties FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties->>'srd521_item'=$3`, c.campaign, c.actor, srd521.EldritchScrollIdentity).Scan(&raw))
	var item struct {
		Scribe      srd521.ScribedCantrip `json:"srd521_scribed_cantrip"`
		Slug        string                `json:"srd521_id"`
		Acquisition struct {
			Project uuid.UUID `json:"project"`
			Receipt uuid.UUID `json:"crafting_receipt"`
		} `json:"srd521_acquisition"`
	}
	c.must(json.Unmarshal(raw, &item))
	sheet := c.sheet()
	bonus := sheet.Spellcasting.Modifier.Value + sheet.Proficiency.Value
	if count != 1 || item.Scribe != (srd521.ScribedCantrip{Spell: "eldritch-blast", Class: "warlock", Level: 1, SaveDC: 8 + bonus, AttackBonus: bonus}) ||
		item.Slug != "" || item.Acquisition.Project != project || item.Acquisition.Receipt != work.ActionID {
		t.Fatalf("typed scribe output: count=%d %s", count, raw)
	}
}
