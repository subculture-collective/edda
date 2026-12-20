package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

func (h *ActionHandlers) DeclareDispelDepiction(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	svc, ok := h.Engine.(interface {
		DeclareDispelDepiction(context.Context, uuid.UUID, uuid.UUID, game.DispelDepictionRuling) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var d game.DispelDepictionRuling
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if dec.Decode(&d) != nil || dec.Decode(new(any)) != io.EOF || !d.Valid() {
		writeError(w, http.StatusUnprocessableEntity, "A current known Major Image within 120 feet and a clear path are required.")
		return
	}
	if err := svc.DeclareDispelDepiction(r.Context(), campaign, owner, d); err != nil {
		h.writeRulingError(w, err, "Character not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
