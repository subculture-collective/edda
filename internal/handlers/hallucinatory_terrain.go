package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func (h *ActionHandlers) HallucinatoryTerrainRuling(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		SetHallucinatoryTerrain(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, *srd521.HallucinatoryPlacement, *srd521.TerrainWitness) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var req struct {
		Actor     uuid.UUID                      `json:"actor_id"`
		Placement *srd521.HallucinatoryPlacement `json:"placement,omitempty"`
		Witness   *srd521.TerrainWitness         `json:"witness,omitempty"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF || req.Actor == uuid.Nil || (req.Placement == nil) == (req.Witness == nil) {
		writeError(w, http.StatusUnprocessableEntity, "invalid Hallucinatory Terrain ruling")
		return
	}
	if err := service.SetHallucinatoryTerrain(r.Context(), campaign, owner, req.Actor, req.Placement, req.Witness); err != nil {
		h.writeRulingError(w, err, "Hallucinatory Terrain unavailable")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
