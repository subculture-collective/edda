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

func (h *ActionHandlers) DeclareSummonsHandoff(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	svc, ok := h.Engine.(interface {
		DeclareSummonsHandoff(context.Context, uuid.UUID, uuid.UUID, game.SummonsHandoff) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Handoff ruling unavailable")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var d game.SummonsHandoff
	if err != nil || dec.Decode(&d) != nil || dec.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusUnprocessableEntity, "Invalid Handoff ruling")
		return
	}
	if err := svc.DeclareSummonsHandoff(r.Context(), campaign, owner, d); err != nil {
		h.writeRulingError(w, err, "Handoff ruling unavailable")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
