package handlers

import (
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"io"
	"net/http"
)

func (h *ActionHandlers) SetMagicMouthObservation(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		SetMagicMouthObservation(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.MagicMouthObservation) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var req struct {
		Actor       uuid.UUID                    `json:"actor_id"`
		Observation srd521.MagicMouthObservation `json:"observation"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF || req.Actor == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid Magic Mouth observation")
		return
	}
	if err := service.SetMagicMouthObservation(r.Context(), campaign, owner, req.Actor, req.Observation); err != nil {
		h.writeRulingError(w, err, "character not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
