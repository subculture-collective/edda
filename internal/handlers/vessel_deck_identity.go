package handlers

import (
	"context"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"github.com/google/uuid"
)

func (h *ActionHandlers) VesselDeckIdentity(w http.ResponseWriter, r *http.Request) {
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
		VesselDeckIdentity(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) (*engine.VesselDeckIdentityView, error)
		DeclareVesselDeckIdentity(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, engine.VesselDeckIdentityDeclaration) (*engine.VesselDeckIdentityView, error)
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var out *engine.VesselDeckIdentityView
	var err error
	if r.Method == http.MethodGet {
		actor, parseErr := uuid.Parse(r.URL.Query().Get("actor_id"))
		if parseErr != nil || actor == uuid.Nil {
			writeError(w, http.StatusBadRequest, "actor_id is required")
			return
		}
		out, err = s.VesselDeckIdentity(r.Context(), campaign, owner, vessel, actor)
	} else {
		var d engine.VesselDeckIdentityDeclaration
		if !decodeRuling(w, r, &d) {
			return
		}
		out, err = s.DeclareVesselDeckIdentity(r.Context(), campaign, owner, vessel, d)
	}
	if err != nil {
		h.writeRulingError(w, err, "vessel or scene unavailable")
		return
	}
	writeJSON(w, http.StatusOK, out)
}
