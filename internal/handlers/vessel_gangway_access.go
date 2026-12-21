package handlers

import (
	"context"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"github.com/google/uuid"
)

func (h *ActionHandlers) VesselGangwayAccess(w http.ResponseWriter, r *http.Request) {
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
		VesselGangwayAccess(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) (*engine.VesselGangwayView, error)
		DeclareVesselGangwayAccess(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, engine.VesselGangwayDeclaration) (*engine.VesselGangwayView, error)
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var view *engine.VesselGangwayView
	var err error
	if r.Method == http.MethodGet {
		actor, parseErr := uuid.Parse(r.URL.Query().Get("actor_id"))
		if parseErr != nil || actor == uuid.Nil {
			writeError(w, http.StatusBadRequest, "actor_id is required")
			return
		}
		view, err = s.VesselGangwayAccess(r.Context(), campaign, owner, vessel, actor)
	} else {
		var d engine.VesselGangwayDeclaration
		if !decodeRuling(w, r, &d) {
			return
		}
		view, err = s.DeclareVesselGangwayAccess(r.Context(), campaign, owner, vessel, d)
	}
	if err != nil {
		h.writeRulingError(w, err, "vessel or access unavailable")
		return
	}
	writeJSON(w, http.StatusOK, view)
}
