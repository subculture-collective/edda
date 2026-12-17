package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// economyRulingEngine records the GM facts behind coin actions. These routes
// are registered through CampaignRoutes.
type economyRulingEngine interface {
	SetSettlement(context.Context, uuid.UUID, uuid.UUID, game.Settlement) error
	OpenMagicPolicy(context.Context, uuid.UUID, uuid.UUID) (*game.EconomyRecord, error)
	OpenCharge(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, game.ChargeFacts) (*game.EconomyRecord, error)
	OpenOffer(context.Context, uuid.UUID, uuid.UUID, game.OfferFacts) (*game.EconomyRecord, error)
	OpenValuable(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, game.ValuableFacts) (*game.EconomyRecord, error)
	OpenLifestylePeriod(context.Context, uuid.UUID, uuid.UUID, game.LifestylePeriodFacts) (*game.EconomyRecord, error)
	MarkInclusion(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, string) (*game.EconomyRecord, error)
	WithdrawEconomyRecord(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error
}

func (h *ActionHandlers) economyRulingRequest(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, economyRulingEngine, bool) {
	campaignID, user, _, ok := h.rulingRequest(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, nil, false
	}
	rulings, ok := h.Engine.(economyRulingEngine)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return uuid.Nil, uuid.Nil, nil, false
	}
	return campaignID, user, rulings, true
}

// decodeRuling reads exactly one JSON object with known members.
func decodeRuling(w http.ResponseWriter, r *http.Request, into any) bool {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err != nil || decoder.Decode(into) != nil || decoder.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusUnprocessableEntity, "invalid ruling")
		return false
	}
	return true
}

// declareEconomy runs one ruling that opens a record. needsActor requires the
// body's actor_id.
func declareEconomy[T any](h *ActionHandlers, w http.ResponseWriter, r *http.Request, request *T, actor func(*T) uuid.UUID, missing string, open func(economyRulingEngine, uuid.UUID, uuid.UUID) (*game.EconomyRecord, error)) {
	campaignID, user, rulings, ok := h.economyRulingRequest(w, r)
	if !ok || !decodeRuling(w, r, request) {
		return
	}
	if actor != nil && actor(request) == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "actor_id is required")
		return
	}
	record, err := open(rulings, campaignID, user)
	if err != nil {
		h.writeRulingError(w, err, missing)
		return
	}
	writeJSON(w, http.StatusOK, record)
}

// OpenCharge handles POST /campaigns/{id}/economy/charges.
func (h *ActionHandlers) OpenCharge(w http.ResponseWriter, r *http.Request) {
	type body struct {
		ActorID uuid.UUID `json:"actor_id"`
		game.ChargeFacts
	}
	var request body
	declareEconomy(h, w, r, &request, func(b *body) uuid.UUID { return b.ActorID }, "character not found",
		func(rulings economyRulingEngine, campaignID, user uuid.UUID) (*game.EconomyRecord, error) {
			return rulings.OpenCharge(r.Context(), campaignID, user, request.ActorID, request.ChargeFacts)
		})
}

// OpenOffer handles POST /campaigns/{id}/economy/offers.
func (h *ActionHandlers) OpenOffer(w http.ResponseWriter, r *http.Request) {
	var request game.OfferFacts
	declareEconomy(h, w, r, &request, nil, "location or valuable not found",
		func(rulings economyRulingEngine, campaignID, user uuid.UUID) (*game.EconomyRecord, error) {
			return rulings.OpenOffer(r.Context(), campaignID, user, request)
		})
}

// OpenValuable handles POST /campaigns/{id}/economy/valuables.
func (h *ActionHandlers) OpenValuable(w http.ResponseWriter, r *http.Request) {
	type body struct {
		ActorID uuid.UUID `json:"actor_id"`
		game.ValuableFacts
	}
	var request body
	declareEconomy(h, w, r, &request, func(b *body) uuid.UUID { return b.ActorID }, "character or item not found",
		func(rulings economyRulingEngine, campaignID, user uuid.UUID) (*game.EconomyRecord, error) {
			return rulings.OpenValuable(r.Context(), campaignID, user, request.ActorID, request.ValuableFacts)
		})
}

// OpenLifestylePeriod handles POST /campaigns/{id}/economy/lifestyle-periods.
func (h *ActionHandlers) OpenLifestylePeriod(w http.ResponseWriter, r *http.Request) {
	var request game.LifestylePeriodFacts
	declareEconomy(h, w, r, &request, nil, "campaign not found",
		func(rulings economyRulingEngine, campaignID, user uuid.UUID) (*game.EconomyRecord, error) {
			return rulings.OpenLifestylePeriod(r.Context(), campaignID, user, request)
		})
}

// OpenMagicPolicy handles POST /campaigns/{id}/economy/magic-item-policy with
// an empty object. Deleting the returned record turns the policy off.
func (h *ActionHandlers) OpenMagicPolicy(w http.ResponseWriter, r *http.Request) {
	var request struct{}
	declareEconomy(h, w, r, &request, nil, "campaign not found",
		func(rulings economyRulingEngine, campaignID, user uuid.UUID) (*game.EconomyRecord, error) {
			return rulings.OpenMagicPolicy(r.Context(), campaignID, user)
		})
}

// MarkInclusion handles POST /campaigns/{id}/economy/inclusion-marks.
func (h *ActionHandlers) MarkInclusion(w http.ResponseWriter, r *http.Request) {
	type body struct {
		ActorID uuid.UUID `json:"actor_id"`
		Row     string    `json:"row"`
	}
	var request body
	declareEconomy(h, w, r, &request, func(b *body) uuid.UUID { return b.ActorID }, "character not found",
		func(rulings economyRulingEngine, campaignID, user uuid.UUID) (*game.EconomyRecord, error) {
			return rulings.MarkInclusion(r.Context(), campaignID, user, request.ActorID, request.Row)
		})
}

// WithdrawEconomyRecord handles DELETE /campaigns/{id}/economy/records/{record}.
func (h *ActionHandlers) WithdrawEconomyRecord(w http.ResponseWriter, r *http.Request) {
	campaignID, user, rulings, ok := h.economyRulingRequest(w, r)
	if !ok {
		return
	}
	recordID, err := uuid.Parse(chi.URLParam(r, "record"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid record id")
		return
	}
	if err := rulings.WithdrawEconomyRecord(r.Context(), campaignID, user, recordID); err != nil {
		h.writeRulingError(w, err, "record not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ActionHandlers) SetSettlement(w http.ResponseWriter, r *http.Request) {
	campaign, user, gm, ok := h.economyRulingRequest(w, r)
	if !ok {
		return
	}
	var s game.Settlement
	if !decodeRuling(w, r, &s) {
		return
	}
	if err := gm.SetSettlement(r.Context(), campaign, user, s); err != nil {
		h.writeRulingError(w, err, "scene not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
