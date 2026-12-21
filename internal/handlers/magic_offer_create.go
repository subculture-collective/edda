package handlers

import (
	"context"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

type basicPotionOfferWriter interface {
	OpenBasicPotionOffer(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, game.OfferFacts) (uuid.UUID, error)
}

// OpenBasicPotionOffer handles POST /campaigns/{id}/economy/magic-item-offer.
func (h *ActionHandlers) OpenBasicPotionOffer(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	campaign, err := campaignIDFromURL(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid campaign id")
		return
	}
	owner, ok := auth.UserFromContext(r.Context())
	if !ok || owner == uuid.Nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	var selection struct {
		ActorID    uuid.UUID `json:"actor_id"`
		LocationID uuid.UUID `json:"location_id"`
		Direction  string    `json:"direction"`
		Identity   string    `json:"identity"`
		PriceCP    int64     `json:"price_cp"`
	}
	if !decodeRuling(w, r, &selection) {
		return
	}
	if selection.ActorID == uuid.Nil || selection.LocationID == uuid.Nil {
		writeError(w, http.StatusBadRequest, "actor_id and location_id are required")
		return
	}
	writer, ok := h.Engine.(basicPotionOfferWriter)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	id, err := writer.OpenBasicPotionOffer(r.Context(), campaign, owner, selection.ActorID, game.OfferFacts{
		LocationID: selection.LocationID,
		Direction:  selection.Direction,
		Identity:   selection.Identity,
		PriceCP:    selection.PriceCP,
	})
	if err != nil {
		h.writeRulingError(w, err, "offer selection not found")
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		OfferID uuid.UUID `json:"offer_id"`
	}{OfferID: id})
}
