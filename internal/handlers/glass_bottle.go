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

func (h *ActionHandlers) DeclareGlassBottle(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	svc, ok := h.Engine.(interface {
		DeclareGlassBottle(context.Context, uuid.UUID, uuid.UUID, game.GlassBottleDeclaration) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Glass Bottle ruling unavailable")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var d game.GlassBottleDeclaration
	if err != nil || dec.Decode(&d) != nil || dec.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusUnprocessableEntity, "Invalid Glass Bottle ruling")
		return
	}
	if err := svc.DeclareGlassBottle(r.Context(), campaign, owner, d); err != nil {
		h.writeRulingError(w, err, "Glass Bottle ruling unavailable")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
