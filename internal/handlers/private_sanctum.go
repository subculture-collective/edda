package handlers

import (
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"io"
	"net/http"
)

func (h *ActionHandlers) SetPrivateSanctumPlacement(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		SetPrivateSanctumPlacement(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, game.SanctumPlacementInput) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var req struct {
		Actor     uuid.UUID                  `json:"actor_id"`
		Placement game.SanctumPlacementInput `json:"placement"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF || req.Actor == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid Private Sanctum placement")
		return
	}
	if err := service.SetPrivateSanctumPlacement(r.Context(), campaign, owner, req.Actor, req.Placement); err != nil {
		h.writeRulingError(w, err, "character not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
