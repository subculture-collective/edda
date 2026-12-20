package handlers

import (
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"io"
	"net/http"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// RegisterCircleFloor accepts the GM's actual surveyed Circle floor via the
// same authenticated campaign-owner gate used by other explicit rulings.
func (h *ActionHandlers) RegisterCircleFloor(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		RegisterCircleFloor(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, time.Time, srd521.CircleFloorDeclaration) (*srd521.CircleFloor, error)
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var req struct {
		Actor    uuid.UUID                     `json:"actor_id"`
		Revision time.Time                     `json:"actor_revision"`
		Floor    srd521.CircleFloorDeclaration `json:"floor"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusUnprocessableEntity, "invalid Circle floor ruling")
		return
	}
	f, err := service.RegisterCircleFloor(r.Context(), campaign, owner, req.Actor, req.Revision, req.Floor)
	if err != nil {
		h.writeRulingError(w, err, "character or circle floor unavailable")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusCreated, f)
}

// GetCircleAuthoring reads a signed campaign owner's current Circle survey view.
func (h *ActionHandlers) GetCircleAuthoring(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		CircleAuthoring(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*game.CircleAuthoringView, error)
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	actor, err := uuid.Parse(r.URL.Query().Get("actor_id"))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid Circle author")
		return
	}
	view, err := service.CircleAuthoring(r.Context(), campaign, owner, actor)
	if err != nil {
		h.writeRulingError(w, err, "character or circle floor unavailable")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, view)
}
