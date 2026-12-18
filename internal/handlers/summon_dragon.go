package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func (h *ActionHandlers) SummonDragonPlacement(w http.ResponseWriter, r *http.Request) {
	c, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		SetSummonDragonPlacement(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.DragonPlacement) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var req struct {
		Actor     uuid.UUID              `json:"actor_id"`
		Placement srd521.DragonPlacement `json:"placement"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF || req.Actor == uuid.Nil || !req.Placement.Valid() {
		writeError(w, http.StatusUnprocessableEntity, "invalid Dragon placement")
		return
	}
	if err := service.SetSummonDragonPlacement(r.Context(), c, owner, req.Actor, req.Placement); err != nil {
		h.writeRulingError(w, err, "Summon Dragon unavailable")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
