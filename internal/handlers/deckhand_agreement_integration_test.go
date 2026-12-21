//go:build integration

package handlers_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationNamedDeckhandDay(t *testing.T) {
	f := newCoinFixture(t, fighterStats(t), `{"srd521_gold":20}`)
	const secret = "isolated-named-deckhand"
	token, err := auth.GenerateToken(testUserID, secret, time.Hour)
	f.must(err)
	q := statedb.New(testPool)
	logger := log.New(io.Discard)
	a := &handlers.ActionHandlers{Engine: f.engine(), Queries: q, Logger: logger}
	c := &handlers.CampaignHandlers{Queries: q, Logger: logger}
	router := chi.NewRouter()
	router.Use(auth.NewJWTMiddleware(secret, q, nil).Authenticate)
	router.Route("/campaigns/{id}", func(r chi.Router) {
		routes := c.CampaignRoutes(r)
		routes.Post("/economy/deckhand-agreements", handlers.AnyRulesWrite, a.OpenDeckhandAgreement)
		routes.Get("/economy/deckhand-agreements/{record}", a.ReadDeckhandAgreement)
		routes.Post("/action/confirm", handlers.AnyRulesWrite, a.ConfirmAction)
		routes.Get("/transport/vessels/{vessel}/deckhands", a.VesselDeckhands)
		routes.Put("/transport/vessels/{vessel}/deckhands", handlers.AnyRulesWrite, a.VesselDeckhands)
		routes.Delete("/transport/vessels/{vessel}/deckhands", handlers.AnyRulesWrite, a.VesselDeckhands)
		routes.Delete("/transport/records/{record}", handlers.AnyRulesWrite, a.WithdrawTransport)
	})
	call := func(path string, data []byte, signed bool) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/campaigns/"+f.campaign.String()+path, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		if signed {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	var npc uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO npcs(campaign_id,name,hp,location_id,properties,stats)
 VALUES($1,'Iona of Salt',10,$2,'{}','{}') RETURNING id`, f.campaign, f.market).Scan(&npc))
	offer := func(rate int, accepted bool) []byte {
		return []byte(fmt.Sprintf(`{"actor_id":%q,"npc_id":%q,"location_id":%q,"rate_cp":%d,"accepted_by_npc":%v,"naval_skill_verified":true}`,
			f.actor, npc, f.market, rate, accepted))
	}
	author := func(data []byte, signed bool, want int) uuid.UUID {
		t.Helper()
		before := f.snapshot()
		rec := call("/economy/deckhand-agreements", data, signed)
		if rec.Code != want || (want != http.StatusCreated && f.snapshot() != before) {
			t.Fatalf("author %d %s want %d", rec.Code, rec.Body, want)
		}
		if want != http.StatusCreated {
			return uuid.Nil
		}
		var result struct {
			ID uuid.UUID `json:"charge_id"`
		}
		f.must(json.Unmarshal(rec.Body.Bytes(), &result))
		if result.ID == uuid.Nil || strings.Contains(rec.Body.String(), npc.String()) || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("author divulged facts: %s", rec.Body)
		}
		return result.ID
	}
	author(offer(200, true), false, http.StatusUnauthorized)
	author(offer(200, true), true, http.StatusNotFound)
	f.must(game.NewNPCService(q).LogNPCDialogue(t.Context(), domain.NPCDialogueLogEntry{CampaignID: f.campaign, LocationID: f.market, NPCID: npc, FormattedDialogue: "Iona of Salt: Welcome."}))

	_, err = testPool.Exec(t.Context(), "UPDATE npcs SET name=$1 WHERE id=$2", "   ", npc)
	f.must(err)
	author(offer(200, true), true, http.StatusNotFound)
	_, err = testPool.Exec(t.Context(), "UPDATE npcs SET name=$1 WHERE id=$2", "Iona of Salt", npc)
	f.must(err)
	author(offer(199, true), true, http.StatusNotFound)
	author(offer(200, false), true, http.StatusNotFound)
	stale := author(offer(200, true), true, http.StatusCreated)
	staleRequest := f.request(f.ready(coinQuery(srd521.CoinPayment, stale.String(), "paid", "2gp")), uuid.Nil)
	_, err = testPool.Exec(t.Context(), "UPDATE npcs SET alive=false,updated_at=clock_timestamp() WHERE id=$1", npc)
	f.must(err)
	f.refused(staleRequest, engine.ErrActionRefresh)
	_, err = testPool.Exec(t.Context(), "UPDATE npcs SET alive=true,updated_at=clock_timestamp() WHERE id=$1", npc)
	f.must(err)
	f.refused(staleRequest, engine.ErrActionRefresh)
	f.withdraw(stale)
	id := author(offer(200, true), true, http.StatusCreated)
	read := func(id uuid.UUID, want int) *httptest.ResponseRecorder {
		t.Helper()
		before := f.snapshot()
		req := httptest.NewRequest(http.MethodGet, "/campaigns/"+f.campaign.String()+"/economy/deckhand-agreements/"+id.String()+"?actor_id="+f.actor.String()+"&location_id="+f.market.String(), nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want || rec.Header().Get("Cache-Control") != "no-store" || f.snapshot() != before {
			t.Fatalf("read %d %s want %d/no writes", rec.Code, rec.Body, want)
		}
		return rec
	}
	view := read(id, http.StatusOK)
	if strings.TrimSpace(view.Body.String()) != `{"npc_name":"Iona of Salt","role":"deckhand","price_cp":200,"duration_seconds":86400}` {
		t.Fatalf("private review: %s", view.Body)
	}

	f.wantHolding(srd521.Coins{GP: 20})
	request := f.request(f.ready(coinQuery(srd521.CoinPayment, id.String(), "paid", "2gp")), uuid.Nil)
	f.rollsBack(request, coinStages...)
	pay := func(request engine.PreparedAction) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(request)
		f.must(err)
		return call("/action/confirm", raw, true)
	}
	rec := pay(request)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), npc.String()) || strings.Contains(rec.Body.String(), "Iona of Salt") || strings.Contains(rec.Body.String(), "deckhand_agreement") {
		t.Fatalf("pay leak/refusal: %d %s", rec.Code, rec.Body)
	}
	again := pay(request)
	if again.Code != http.StatusOK || again.Body.String() != rec.Body.String() {
		t.Fatalf("replay: %d %s", again.Code, again.Body)
	}
	read(id, http.StatusNotFound)
	f.wantHolding(srd521.Coins{GP: 18})
	var raw []byte
	f.must(testPool.QueryRow(t.Context(), `SELECT operands->'deckhand_agreement' FROM srd521_coin_receipts WHERE action_id=$1`, request.ActionID).Scan(&raw))
	var agreement game.PaidDeckhandAgreement
	f.must(json.Unmarshal(raw, &agreement))
	if agreement.NPC != npc || agreement.ChargeID != id || agreement.EndsAt-agreement.StartsAt != 86400 || agreement.RateCP != 200 || agreement.Role != "deckhand" {
		t.Fatalf("private agreement %s", raw)
	}
	overlapping := author(offer(300, true), true, http.StatusCreated)
	f.unavailable(coinQuery(srd521.CoinPayment, overlapping.String(), "paid", "3gp"), "Work agreement unavailable")
	read(overlapping, http.StatusNotFound)
	f.wantHolding(srd521.Coins{GP: 18})
	f.withdraw(overlapping)
	f.setDay(2)
	next := author(offer(200, true), true, http.StatusCreated)
	nextRequest := f.request(f.ready(coinQuery(srd521.CoinPayment, next.String(), "paid", "2gp")), uuid.Nil)
	if rec := pay(nextRequest); rec.Code != http.StatusOK {
		t.Fatalf("expired agreement blocked new day: %d %s", rec.Code, rec.Body)
	}
	f.wantHolding(srd521.Coins{GP: 16})
	testVesselDeckhandAssignment(t, f, token, npc, nextRequest.ActionID, router)
}
