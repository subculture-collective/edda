//go:build integration

package handlers_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestIntegrationReviewedBookStudyCompareAndSet(t *testing.T) {
	ctx := t.Context()
	c := newNativeWarlock(t)
	native := c.engine()
	c.confirm(c.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "b"}, uuid.Nil))
	product := srd521.EquipmentIdentityForSlug("book")
	offer, err := native.OpenOffer(ctx, c.campaign, testUserID, game.OfferFacts{LocationID: c.location, Direction: srd521.OfferSells, Identity: product})
	c.must(err)
	buy := c.request(game.ActionIntent{
		Kind: srd521.TradeBuy, EntryID: offer.ID.String(), Coins: &srd521.CoinTender{Paid: srd521.Coins{GP: 25}},
	}, uuid.Nil)
	c.confirm(buy)
	var book uuid.UUID
	c.must(testPool.QueryRow(ctx, `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties#>>'{srd521_acquisition,receipt}'=$3`,
		c.campaign, c.actor, buy.ActionID.String()).Scan(&book))
	c.item("Copied receipt Book", "misc", `{"srd521_item":"`+product+`","srd521_acquisition":{"kind":"purchase","receipt":"`+buy.ActionID.String()+`","price_cp":2500}}`, false)

	read := func(expectedPrior bool) *engine.BookStudyReview {
		t.Helper()
		snapshot := campaignSnapshot(t, c.campaign)
		r, err := native.ReadBookStudyReview(ctx, c.campaign, testUserID, c.actor)
		c.must(err)
		name, choices, replaces := r.Options()
		if name != "Native Warlock" || len(choices) != 1 || choices[0] != "Book" || replaces != expectedPrior {
			t.Fatalf("unexpected projected exact choices: %q %v replace=%v", name, choices, replaces)
		}
		if campaignSnapshot(t, c.campaign) != snapshot {
			t.Fatal("read wrote to campaign")
		}
		return r
	}
	for _, tc := range [][2]uuid.UUID{{uuid.Nil, c.actor}, {uuid.New(), c.actor}, {testUserID, uuid.Nil}, {testUserID, uuid.New()}} {
		if _, err := native.ReadBookStudyReview(ctx, c.campaign, tc[0], tc[1]); !errors.Is(err, engine.ErrRulingNotFound) {
			t.Fatalf("owner/actor fallback: %v", err)
		}
	}
	empty := read(false)
	study := srd521.BookStudy{Accurate: true, Nonfiction: true, Subject: "occult-lore", Topic: "occult-lore", Skill: "arcana", DC: 14}
	declare := func(review *engine.BookStudyReview, value srd521.BookStudy) error {
		return native.DeclareReviewedBookCheck(ctx, c.campaign, testUserID, c.actor, review, 1, value)
	}
	stale := func(review *engine.BookStudyReview) {
		t.Helper()
		before := campaignSnapshot(t, c.campaign)
		if err := declare(review, study); err == nil || !strings.Contains(err.Error(), "reviewed Book ruling changed") ||
			campaignSnapshot(t, c.campaign) != before {
			t.Fatalf("stale review was not refused atomically: %v", err)
		}
	}

	logger := log.New(io.Discard)
	h := &handlers.ActionHandlers{Engine: native, Queries: c.queries, Logger: logger}
	owner := &handlers.CampaignHandlers{Queries: c.queries, Logger: logger}
	router := chi.NewRouter()
	const secret = "isolated-reviewed-book-legacy-compatibility"
	router.Use(auth.NewJWTMiddleware(secret, c.queries, nil).Authenticate)
	router.Route("/campaigns/{id}", func(r chi.Router) {
		owner.CampaignRoutes(r).Post("/character/book-check", handlers.AnyRulesWrite, h.DeclareBookCheck)
	})
	token, err := auth.GenerateToken(testUserID, secret, time.Hour)
	c.must(err)
	legacy := func(study srd521.BookStudy) {
		t.Helper()
		raw := encodeJSON(t, game.BookRuling{Actor: c.actor, Item: book, BookStudy: study})
		req := httptest.NewRequest(http.MethodPost, "/campaigns/"+c.campaign.String()+"/character/book-check", strings.NewReader(raw))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req)
		if out.Code != http.StatusNoContent {
			t.Fatalf("legacy signed POST: %d %s", out.Code, out.Body)
		}
	}
	legacy(study)
	stale(empty)
	intent := game.ActionIntent{Kind: srd521.ItemUse, EntryID: book.String() + ":consult"}
	c.confirm(c.request(intent, uuid.Nil), 12)
	reopened := read(false)
	if empty.Matches(reopened, 1) {
		t.Fatal("absent → set → consumed ABA accepted")
	}
	stale(empty)
	c.must(declare(reopened, study))

	ready := read(true)
	previous := c.request(intent, uuid.Nil)
	study.DC = 15
	legacy(study)
	stale(ready)
	fresh := read(true)
	study.DC = 18
	c.must(declare(fresh, study))
	c.refused(previous, engine.ErrActionRefresh)
	action := c.request(intent, uuid.Nil)
	first := c.confirm(action, 12)
	second := c.confirm(action)
	if first.TurnNumber != second.TurnNumber || !strings.Contains(first.Narrative, "DC 18") ||
		!strings.Contains(first.Narrative, "Includes +5") || c.prepare(intent).Available {
		t.Fatalf("guarded replacement did not yield a single native Consult: %s", first.Narrative)
	}
	read(false)
}
