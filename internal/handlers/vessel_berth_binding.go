package handlers

import (
	"context"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"github.com/google/uuid"
)

func (h *ActionHandlers) VesselBerthLocation(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	vessel, ok := urlID(w, r, "vessel")
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		VesselBerthLocation(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) (*engine.VesselBerthView, error)
		BindVesselBerthLocation(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, engine.VesselBerthBinding) (*engine.VesselBerthBinding, error)
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Method == http.MethodGet {
		actor, parseErr := uuid.Parse(r.URL.Query().Get("actor_id"))
		if parseErr != nil || actor == uuid.Nil {
			writeError(w, http.StatusBadRequest, "actor_id is required")
			return
		}
		view, err := service.VesselBerthLocation(r.Context(), campaign, owner, vessel, actor)
		if err != nil {
			h.writeRulingError(w, err, "vessel not found")
			return
		}
		if view != nil {
			writeJSON(w, http.StatusOK, view)
			return
		}
		writeJSON(w, http.StatusOK, struct {
			Binding *engine.VesselBerthBinding `json:"binding"`
		}{nil})
		return
	}
	var binding engine.VesselBerthBinding
	if !decodeRuling(w, r, &binding) {
		return
	}
	result, err := service.BindVesselBerthLocation(r.Context(), campaign, owner, vessel, binding)
	if err != nil {
		h.writeRulingError(w, err, "vessel not found")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Binding *engine.VesselBerthBinding `json:"binding"`
	}{result})
}
