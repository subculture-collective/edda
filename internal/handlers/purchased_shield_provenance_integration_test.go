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

func TestIntegrationOrdinaryShieldUsesActualPurchaseReceipt(t *testing.T) {
	var stats map[string]json.RawMessage
	if err := json.Unmarshal(fighterStats(t), &stats); err != nil {
		t.Fatal(err)
	}
	var build map[string]json.RawMessage
	if err := json.Unmarshal(stats["srd521"], &build); err != nil {
		t.Fatal(err)
	}
	build["shield"] = json.RawMessage("false")
	raw, err := json.Marshal(build)
	if err != nil {
		t.Fatal(err)
	}
	stats["srd521"] = raw
	raw, err = json.Marshal(stats)
	if err != nil {
		t.Fatal(err)
	}
	f := newCoinFixture(t, raw, `{"srd521_gold":20}`)
	f.item("Chain Mail", "armor", `{"srd521_id":"chain-mail"}`, true, 1)
	legacy := f.item("Shield", "armor", `{"srd521_id":"shield"}`, false, 1)
	q := statedb.New(testPool)
	e, err := engine.New(testPool, nil, config.LLMConfig{})
	f.must(err)
	l := log.New(io.Discard)
	h := &handlers.ActionHandlers{Engine: e, Queries: q, Logger: l}
	c := &handlers.CampaignHandlers{Queries: q, Logger: l}
	const key = "isolated-ordinary-shield-provenance"
	token, err := auth.GenerateToken(testUserID, key, time.Hour)
	f.must(err)
	r := chi.NewRouter()
	r.Use(auth.NewJWTMiddleware(key, q, nil).Authenticate)
	r.Route("/campaigns/{id}", func(r chi.Router) {
		camp := c.CampaignRoutes(r)
		camp.Post("/economy/offers", handlers.AnyRulesWrite, h.OpenOffer)
		camp.Post("/action/confirm", handlers.AnyRulesWrite, h.ConfirmAction)
	})
	call := func(path string, body any, status int) []byte {
		t.Helper()
		b, err := json.Marshal(body)
		f.must(err)
		request := httptest.NewRequest(http.MethodPost, "/campaigns/"+f.campaign.String()+path, strings.NewReader(string(b)))
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("Content-Type", "application/json")
		out := httptest.NewRecorder()
		r.ServeHTTP(out, request)
		if out.Code != status {
			t.Fatalf("%s: got %d, want %d: %s", path, out.Code, status, out.Body)
		}
		return out.Body.Bytes()
	}
	offerBody := map[string]any{"location_id": f.market, "direction": "sells", "identity": srd521.ShieldIdentity, "price_cp": 900}
	call("/economy/offers", offerBody, http.StatusUnprocessableEntity)
	delete(offerBody, "price_cp")
	var offer game.EconomyRecord
	f.must(json.Unmarshal(call("/economy/offers", offerBody, http.StatusOK), &offer))
	// The catalogue's 10 GP price is paid from actual holdings, with named change.
	pay := f.request(f.ready(coinQuery(srd521.TradeBuy, offer.ID.String(), "paid", "11gp", "change", "1gp")), uuid.Nil)
	call("/action/confirm", pay, http.StatusOK)
	f.wantHolding(srd521.Coins{GP: 10})
	var id uuid.UUID
	var props string
	f.must(testPool.QueryRow(f.ctx, `SELECT id,properties::text FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties->>'srd521_item'=$3 AND properties#>>'{srd521_acquisition,receipt}'=$4`,
		f.campaign, f.actor, srd521.ShieldIdentity, pay.ActionID.String()).Scan(&id, &props))
	// Defensive fixture only: another ordinary inventory row without a receipt
	// matching its own UUID must remain unusable even when owned by the payer.
	unverified := f.item("Unverified Shield", "armor", props, false, 1)
	f.unavailable(coinQuery(srd521.EquipmentEquip, unverified.String()), "matching paid purchase receipt")
	preview := func(op string, item uuid.UUID) *game.ActionPreview {
		t.Helper()
		p := f.preview(coinQuery(op, item.String()))
		if !p.Available || p.ExpectedRevision == "" {
			t.Fatalf("legitimate use unavailable: %+v", p)
		}
		return p
	}
	don := f.request(preview(srd521.EquipmentEquip, id), uuid.Nil)
	got := call("/action/confirm", don, http.StatusOK)
	replay := call("/action/confirm", don, http.StatusOK)
	if !jsonEqual(t, json.RawMessage(got), json.RawMessage(replay)) {
		t.Fatal("same-ID Shield replay changed")
	}
	saved, err := e.GetActionReceipt(f.ctx, f.campaign, don.ActionID)
	f.must(err)
	receipt := receiptAs[srd521.EquipmentReceipt](t, saved.Result)
	if receipt.ACAfter != receipt.ACBefore+2 || receipt.TimeAfter-receipt.TimeBefore != 6 || f.count(`SELECT count(*) FROM items WHERE id=$1 AND equipped`, id) != 1 {
		t.Fatalf("wrong native Shield effect: %+v", receipt)
	}
	call("/action/confirm", f.request(preview(srd521.EquipmentRemove, id), uuid.Nil), http.StatusOK)
	preview(srd521.EquipmentEquip, legacy)
}
