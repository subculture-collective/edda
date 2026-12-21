package handlers

import (
	"context"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"github.com/google/uuid"
)

func (h *ActionHandlers) VesselDeckhands(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	vessel, ok := urlID(w, r, "vessel")
	if !ok {
		return
	}
	s, ok := h.Engine.(interface {
		ReadVesselDeckhands(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) ([]engine.VesselDeckhandView, error)
		ChangeVesselDeckhand(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, engine.VesselDeckhandRequest, bool) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	if r.Method == http.MethodGet {
		actor, err := uuid.Parse(r.URL.Query().Get("actor_id"))
		if err != nil || actor == uuid.Nil {
			writeError(w, http.StatusBadRequest, "actor_id is required")
			return
		}
		out, err := s.ReadVesselDeckhands(r.Context(), campaign, owner, vessel, actor)
		if err != nil {
			h.writeRulingError(w, err, "vessel or assignment unavailable")
			return
		}
		writeJSON(w, http.StatusOK, struct {
			Deckhands []engine.VesselDeckhandView `json:"deckhands"`
		}{out})
		return
	}
	var request engine.VesselDeckhandRequest
	if !decodeRuling(w, r, &request) {
		return
	}
	if err := s.ChangeVesselDeckhand(r.Context(), campaign, owner, vessel, request, r.Method == http.MethodDelete); err != nil {
		h.writeRulingError(w, err, "vessel or assignment unavailable")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Recorded bool `json:"recorded"`
	}{true})
}
