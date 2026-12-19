package handlers

import (
	"context"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func (h *ActionHandlers) SetArcaneEyeRuling(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		SetArcaneEyeRuling(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.ArcaneEyeRuling) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var req struct {
		Actor  uuid.UUID              `json:"actor_id"`
		Ruling srd521.ArcaneEyeRuling `json:"ruling"`
	}
	if !decodeRuling(w, r, &req) {
		return
	}
	if req.Actor == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid Arcane Eye ruling")
		return
	}
	if err := service.SetArcaneEyeRuling(r.Context(), campaign, owner, req.Actor, req.Ruling); err != nil {
		h.writeRulingError(w, err, "character not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
