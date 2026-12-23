package handlers

import (
	"context"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

// DeclareSpace records a teleport's free space or room to become Large.
func (h *ActionHandlers) DeclareSpace(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		DeclareSpace(context.Context, uuid.UUID, uuid.UUID, game.SpaceRuling) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var d game.SpaceRuling
	if !decodeRuling(w, r, &d) {
		return
	}
	if err := service.DeclareSpace(r.Context(), campaign, owner, d); err != nil {
		h.writeRulingError(w, err, "character not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
