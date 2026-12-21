//go:build integration

package handlers_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationTerminalOwnedInventoryIsExactAndPrivate(t *testing.T) {
	c := newNativeWarlock(t)
	ctx := t.Context()
	e := c.engine()
	const secret = "isolated-owner-inventory"
	token, err := auth.GenerateToken(testUserID, secret, time.Hour)
	c.must(err)
	l := log.New(io.Discard)
	h := &handlers.ActionHandlers{Engine: e, Queries: c.queries, Logger: l}
	owner := &handlers.CampaignHandlers{Queries: c.queries, Logger: l}
	r := chi.NewRouter()
	r.Use(auth.NewJWTMiddleware(secret, c.queries, nil).Authenticate)
	r.Route("/campaigns/{id}", func(r chi.Router) {
		owner.CampaignRoutes(r).Post("/action/confirm", handlers.AnyRulesWrite, h.ConfirmAction)
	})
	request := c.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "b"}, uuid.Nil)
	raw, err := json.Marshal(request)
	c.must(err)
	in := httptest.NewRequest(http.MethodPost, "/campaigns/"+c.campaign.String()+"/action/confirm", bytes.NewReader(raw))
	in.Header.Set("Content-Type", "application/json")
	in.Header.Set("Authorization", "Bearer "+token)
	out := httptest.NewRecorder()
	r.ServeHTTP(out, in)
	if out.Code != http.StatusOK {
		t.Fatalf("signed starting inventory: %d %s", out.Code, out.Body)
	}
	var item uuid.UUID
	c.must(testPool.QueryRow(ctx, `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2`, c.campaign, c.actor).Scan(&item))

	// A separately owned older actor is fixture-only; this does not exercise
	// multi-character creation. The newest character above is genuine startup.
	pc, err := c.queries.CreatePlayerCharacter(ctx, statedb.CreatePlayerCharacterParams{
		CampaignID: dbutil.ToPgtype(c.campaign), UserID: dbutil.ToPgtype(testUserID), Name: "Earlier inventory",
		Status: "active", Hp: 1, MaxHp: 1, Level: 1, Stats: []byte("{}"), Abilities: []byte("[]")})
	c.must(err)
	earlier := dbutil.FromPgtype(pc.ID)
	c.exec(`UPDATE player_characters SET created_at=to_timestamp(1) WHERE id=$1`, earlier)
	var otherItem uuid.UUID
	c.must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,description,properties)
 VALUES($1,$2,'Private Pack','misc','common',2,'Raw description sentinel','{"secret":"raw ledger sentinel"}') RETURNING id`, c.campaign, earlier).Scan(&otherItem))

	before := campaignSnapshot(t, c.campaign)
	newest, err := e.ReadOwnedInventory(ctx, c.campaign, testUserID, c.actor)
	c.must(err)
	earlierView, err := e.ReadOwnedInventory(ctx, c.campaign, testUserID, earlier)
	c.must(err)
	if newest.Actor != c.actor || newest.Campaign != c.campaign || len(newest.Items) != 1 || newest.Items[0].ID != item ||
		earlierView.Actor != earlier || earlierView.Campaign != c.campaign || len(earlierView.Items) != 1 ||
		earlierView.Items[0] != (engine.OwnedInventoryItem{ID: otherItem, Name: "Private Pack", Quantity: 2}) {
		t.Fatal("inventory did not stay exact to chosen character")
	}
	// The typed view neither renders nor retains raw item description/metadata.
	b, err := json.Marshal(earlierView)
	c.must(err)
	if bytes.Contains(b, []byte("sentinel")) {
		t.Fatal("private raw fields escaped the native review")
	}
	records, err := e.PlayerRecords(ctx, c.campaign)
	c.must(err)
	if records.Character == nil || records.Character.ID != c.actor || len(records.Inventory) != 1 || records.Inventory[0].ID != item {
		t.Fatal("named read changed the default actor or inventory")
	}
	for _, args := range [][3]uuid.UUID{{c.campaign, testUserID, uuid.Nil}, {c.campaign, testUserID, uuid.New()}, {c.campaign, uuid.New(), earlier}, {uuid.New(), testUserID, earlier}} {
		if inv, err := e.ReadOwnedInventory(ctx, args[0], args[1], args[2]); inv != nil || !errors.Is(err, engine.ErrRulingNotFound) {
			t.Fatalf("denied scope did not stay neutral: %v", err)
		}
	}
	if campaignSnapshot(t, c.campaign) != before {
		t.Fatal("read changed durable state")
	}
	c.exec(`UPDATE player_characters SET status='inactive' WHERE id=$1`, earlier)
	if inv, err := e.ReadOwnedInventory(ctx, c.campaign, testUserID, earlier); inv != nil || !errors.Is(err, engine.ErrRulingNotFound) {
		t.Fatal("inactive selected actor was available")
	}
}
