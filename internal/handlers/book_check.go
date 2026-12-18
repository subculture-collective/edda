package handlers

import (
	"context"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

func (h *ActionHandlers) DeclareBookCheck(w http.ResponseWriter, r *http.Request) {
	campaign, user, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	gm, ok := h.Engine.(interface {
		DeclareBookCheck(context.Context, uuid.UUID, uuid.UUID, game.BookRuling) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Book checks unavailable")
		return
	}
	var b game.BookRuling
	if !decodeRuling(w, r, &b) {
		return
	}
	if b.Actor == uuid.Nil || b.Item == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "actor_id and item_id are required")
		return
	}
	if err := gm.DeclareBookCheck(r.Context(), campaign, user, b); err != nil {
		h.writeRulingError(w, err, "Book not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
