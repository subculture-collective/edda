package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

func (h *ActionHandlers) DragonScene(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		SetDragonScene(context.Context, uuid.UUID, uuid.UUID, game.DragonScene) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var scene game.DragonScene
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	d.DisallowUnknownFields()
	if d.Decode(&scene) != nil || d.Decode(new(any)) != io.EOF || scene.Actor == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid Draconic Spirit scene")
		return
	}
	if err := service.SetDragonScene(r.Context(), campaign, owner, scene); err != nil {
		h.writeRulingError(w, err, "Draconic Spirit unavailable")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
