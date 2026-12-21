package handlers

import (
	"context"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type basicMagicOfferWithdrawer interface {
	WithdrawBasicMagicOffer(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, string, string) error
}

// WithdrawBasicMagicOffer handles DELETE /campaigns/{id}/economy/magic-item-offer/{record}.
func (h *ActionHandlers) WithdrawBasicMagicOffer(w http.ResponseWriter, r *http.Request) {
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
	offer, err := uuid.Parse(chi.URLParam(r, "record"))
	if err != nil || offer == uuid.Nil {
		writeError(w, http.StatusBadRequest, "invalid offer id")
		return
	}
	actor, scene, direction, identity, ok := magicOfferSelection(w, r)
	if !ok {
		return
	}
	writer, ok := h.Engine.(basicMagicOfferWithdrawer)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	if err := writer.WithdrawBasicMagicOffer(r.Context(), campaign, owner, actor, scene, offer, direction, identity); err != nil {
		h.writeRulingError(w, err, "offer selection not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
