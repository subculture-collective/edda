package handlers

import (
	"context"
	"net/http"

	"github.com/google/uuid"
)

func (h *ActionHandlers) SetSphereObjectSize(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		SetSphereObjectSize(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, string) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var req struct {
		Actor  uuid.UUID `json:"actor_id"`
		Object uuid.UUID `json:"object_id"`
		Size   string    `json:"size"`
	}
	if !decodeRuling(w, r, &req) {
		return
	}
	if err := service.SetSphereObjectSize(r.Context(), campaign, owner, req.Actor, req.Object, req.Size); err != nil {
		h.writeRulingError(w, err, "known object not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
