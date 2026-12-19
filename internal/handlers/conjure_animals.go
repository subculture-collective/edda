package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

func (h *ActionHandlers) DeclareSpectralPack(w http.ResponseWriter, r *http.Request) {
	c, o, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	svc, ok := h.Engine.(interface {
		DeclareSpectralPack(context.Context, uuid.UUID, uuid.UUID, game.PackRuling) error
	})
	if !ok {
		writeError(w, 503, "GM rulings unavailable")
		return
	}
	var d game.PackRuling
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if dec.Decode(&d) != nil || dec.Decode(new(any)) != io.EOF || !d.Valid() {
		writeError(w, 422, "Invalid spectral pack ruling")
		return
	}
	if err := svc.DeclareSpectralPack(r.Context(), c, o, d); err != nil {
		h.writeRulingError(w, err, "Character not found")
		return
	}
	w.WriteHeader(204)
}
