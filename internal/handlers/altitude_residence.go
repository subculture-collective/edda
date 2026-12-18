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

func (h *ActionHandlers) DeclareAltitude(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		DeclareAltitude(context.Context, uuid.UUID, uuid.UUID, game.AltitudeDeclaration) (*game.AltitudeResidence, error)
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Altitude ruling unavailable")
		return
	}
	var d game.AltitudeDeclaration
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err != nil || dec.Decode(&d) != nil || dec.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusUnprocessableEntity, "Invalid altitude declaration")
		return
	}
	rule, err := service.DeclareAltitude(r.Context(), campaign, owner, d)
	if err != nil {
		h.writeRulingError(w, err, "Altitude ruling unavailable")
		return
	}
	writeJSON(w, http.StatusOK, rule)
}
