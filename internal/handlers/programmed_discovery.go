package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func (h *ActionHandlers) ProgrammedDiscoveryAudience(w http.ResponseWriter, r *http.Request) {
	c, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	e, ok := h.Engine.(interface {
		SetProgrammedDiscoveryAudience(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.ProgrammedAudience) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var req struct {
		Actor  uuid.UUID                 `json:"actor_id"`
		Ruling srd521.ProgrammedAudience `json:"ruling"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF || req.Actor == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid Programmed Illusion witness ruling")
		return
	}
	if err := e.SetProgrammedDiscoveryAudience(r.Context(), c, owner, req.Actor, req.Ruling); err != nil {
		h.writeRulingError(w, err, "Programmed Illusion unavailable")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
