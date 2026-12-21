//go:build integration

package handlers_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationNativeBoughtBookStudy(t *testing.T) {
	c := newNativeWarlock(t)
	logger := log.New(io.Discard)
	h := &handlers.ActionHandlers{Engine: c.engine(), Queries: c.queries, Logger: logger}
	ch := &handlers.CharacterHandlers{Pool: testPool, Queries: c.queries, Logger: logger}
	owner := &handlers.CampaignHandlers{Queries: c.queries, Logger: logger}
	const secret = "isolated-native-paid-book-study"
	r := chi.NewRouter()
	r.Use(auth.NewJWTMiddleware(secret, c.queries, nil).Authenticate)
	r.Route("/campaigns/{id}", func(r chi.Router) {
		g := owner.CampaignRoutes(r)
		g.Get("/character/inventory", ch.GetCharacterInventory)
		g.Get("/character/action-preview", ch.PreviewAction)
		g.Post("/character/book-check", handlers.AnyRulesWrite, h.DeclareBookCheck)
		g.Post("/economy/offers", handlers.AnyRulesWrite, h.OpenOffer)
		g.Post("/action/confirm", handlers.AnyRulesWrite, h.ConfirmAction)
	})
	token, err := auth.GenerateToken(testUserID, secret, time.Hour)
	c.must(err)
	outsider, err := c.queries.CreateUser(t.Context(), "paid-book-study-outsider")
	c.must(err)
	foreign, err := auth.GenerateToken(dbutil.FromPgtype(outsider.ID), secret, time.Hour)
	c.must(err)
	call := func(method, path, signed, body string, status int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, "/campaigns/"+c.campaign.String()+path, strings.NewReader(body))
		if signed != "" {
			req.Header.Set("Authorization", "Bearer "+signed)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		out := httptest.NewRecorder()
		r.ServeHTTP(out, req)
		if out.Code != status {
			t.Fatalf("%s %s got %d want %d: %s", method, path, out.Code, status, out.Body)
		}
		return out.Body.Bytes()
	}
	confirm := func(action engine.PreparedAction, status int) string {
		t.Helper()
		return string(call(http.MethodPost, "/action/confirm", token, encodeJSON(t, action), status))
	}
	confirm(c.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "b"}, uuid.Nil), 200)
	product := srd521.EquipmentIdentityForSlug("book")
	var offer game.EconomyRecord
	offerBody := encodeJSON(t, game.OfferFacts{LocationID: c.location, Direction: srd521.OfferSells, Identity: product})
	c.must(json.Unmarshal(call(http.MethodPost, "/economy/offers", token, offerBody, 200), &offer))
	buy := c.request(game.ActionIntent{
		Kind: srd521.TradeBuy, EntryID: offer.ID.String(), Coins: &srd521.CoinTender{Paid: srd521.Coins{GP: 25}},
	}, uuid.Nil)
	confirm(buy, 200)

	readBook := func() api.ItemResponse {
		t.Helper()
		var items []api.ItemResponse
		c.must(json.Unmarshal(call(http.MethodGet, "/character/inventory", token, "", 200), &items))
		for _, item := range items {
			if item.Properties["srd521_item"] != product {
				continue
			}
			acquisition, ok := item.Properties["srd521_acquisition"].(map[string]any)
			if !ok || acquisition["kind"] != "purchase" || acquisition["receipt"] != buy.ActionID.String() || acquisition["price_cp"] != float64(2500) ||
				item.PlayerCharacterID == nil || *item.PlayerCharacterID != c.actor.String() || item.CampaignID != c.campaign.String() ||
				item.ItemType != "misc" || item.Rarity != "common" || item.Equipped || item.Quantity != 1 {
				t.Fatalf("signed inventory did not carry exact selector proof: %+v", item)
			}
			return item
		}
		t.Fatal("signed inventory did not return the purchased Book")
		return api.ItemResponse{}
	}
	book := readBook()
	if book.CanConsult {
		t.Fatal("purchase alone granted Consult")
	}
	bookID, err := uuid.Parse(book.ID)
	c.must(err)
	intent := game.ActionIntent{Kind: srd521.ItemUse, EntryID: book.ID + ":consult"}
	ruling := game.BookRuling{Actor: c.actor, Item: bookID, BookStudy: srd521.BookStudy{
		Accurate: true, Nonfiction: true, Subject: "occult-lore", Topic: "occult-lore", Skill: "arcana", DC: 15,
	}}
	body := encodeJSON(t, ruling)
	call(http.MethodPost, "/character/book-check", "", body, 401)
	call(http.MethodPost, "/character/book-check", foreign, body, 404)
	wrong := ruling
	wrong.Subject = "unrelated-subject"
	call(http.MethodPost, "/character/book-check", token, encodeJSON(t, wrong), 422)
	call(http.MethodPost, "/character/book-check", token, body, 204)

	if !readBook().CanConsult {
		t.Fatal("exact approved Book did not expose the native Consult action")
	}
	before := c.request(intent, uuid.Nil)
	ruling.DC = 16
	call(http.MethodPost, "/character/book-check", token, encodeJSON(t, ruling), 204)
	confirm(before, 409)
	var preview game.ActionPreview
	previewURL := "/character/action-preview?actor_id=" + c.actor.String() + "&" + coinQuery(srd521.ItemUse, intent.EntryID)
	c.must(json.Unmarshal(call(http.MethodGet, previewURL, token, "", 200), &preview))
	if !preview.Available || preview.Modifier == nil || preview.Modifier.Value != 7 {
		t.Fatalf("expected Intelligence (Arcana) +2 and authentic Book +5: %+v", preview)
	}
	action := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: preview.ExpectedRevision, Intent: preview.Intent}
	c.dice.calls, c.dice.values = 0, []int{12}
	first := confirm(action, 200)
	second := confirm(action, 200)
	if c.dice.calls != 1 || !strings.Contains(first, "DC 16") || !strings.Contains(first, "Includes +5 for accurate nonfiction") ||
		!strings.Contains(second, "Includes +5 for accurate nonfiction") || readBook().CanConsult {
		t.Fatalf("expected one spent ruling, one roll, and reusable Book: first=%s replay=%s", first, second)
	}
}
