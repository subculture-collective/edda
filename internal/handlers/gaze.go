package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

func (h *ActionHandlers) SetGazeRuling(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	svc, ok := h.Engine.(interface {
		SetGazeRuling(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, game.GazeRuling) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var req struct {
		Actor  uuid.UUID       `json:"actor_id"`
		Ruling game.GazeRuling `json:"ruling"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF || req.Actor == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid Gaze ruling")
		return
	}
	if err := svc.SetGazeRuling(r.Context(), campaign, owner, req.Actor, req.Ruling); err != nil {
		h.writeRulingError(w, err, "Gaze ruling unavailable")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
