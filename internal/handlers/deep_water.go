package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"io"
	"net/http"
)

func (h *ActionHandlers) DeclareSwimHour(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		DeclareSwimHour(context.Context, uuid.UUID, uuid.UUID, game.SwimHourDeclaration) (*game.SwimHourRuling, error)
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Swimming rulings unavailable")
		return
	}
	var d game.SwimHourDeclaration
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err != nil || dec.Decode(&d) != nil || dec.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusUnprocessableEntity, "Invalid swimming declaration")
		return
	}
	rule, err := service.DeclareSwimHour(r.Context(), campaign, owner, d)
	if err != nil {
		h.writeRulingError(w, err, "Swimming ruling unavailable")
		return
	}
	writeJSON(w, http.StatusOK, rule)
}
