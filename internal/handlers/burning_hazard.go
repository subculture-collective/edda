package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

func (h *ActionHandlers) DeclareBurningContact(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	svc, ok := h.Engine.(interface {
		DeclareBurningContact(context.Context, uuid.UUID, uuid.UUID, game.BurningContactDeclaration) (*game.BurningHazard, error)
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Burning ruling unavailable")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var d game.BurningContactDeclaration
	if err != nil || dec.Decode(&d) != nil || dec.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusUnprocessableEntity, "Invalid Burning ruling")
		return
	}
	if _, err := svc.DeclareBurningContact(r.Context(), campaign, owner, d); err != nil {
		h.writeRulingError(w, err, "Burning ruling unavailable")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
