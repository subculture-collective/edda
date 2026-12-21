package handlers

import (
	"context"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"github.com/google/uuid"
)

type magicPolicyReader interface {
	ReadMagicPolicy(context.Context, uuid.UUID, uuid.UUID) (*uuid.UUID, error)
}

// ReadMagicPolicy handles GET /campaigns/{id}/economy/magic-item-policy.
func (h *ActionHandlers) ReadMagicPolicy(w http.ResponseWriter, r *http.Request) {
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
	reader, ok := h.Engine.(magicPolicyReader)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	id, err := reader.ReadMagicPolicy(r.Context(), campaign, owner)
	if err != nil {
		h.writeRulingError(w, err, "campaign not found")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Active   bool       `json:"active"`
		PolicyID *uuid.UUID `json:"policy_id,omitempty"`
	}{Active: id != nil, PolicyID: id})
}
