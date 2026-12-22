package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// DeclareGeasViolation handles POST /campaigns/{id}/character/geas-violation:
// the campaign owner's account of one act against a live Geas of actor_id. It
// rolls nothing; the caster's follow-up resolves the damage.
func (h *ActionHandlers) DeclareGeasViolation(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		DeclareGeasViolation(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, engine.GeasViolationDeclaration) (*srd521.GeasViolation, error)
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var req struct {
		Actor uuid.UUID `json:"actor_id"`
		engine.GeasViolationDeclaration
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF || req.Actor == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid Geas declaration")
		return
	}
	violation, err := service.DeclareGeasViolation(r.Context(), campaign, owner, req.Actor, req.GeasViolationDeclaration)
	if err != nil {
		h.writeRulingError(w, err, "character not found")
		return
	}
	writeJSON(w, http.StatusOK, violation)
}
