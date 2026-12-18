package handlers

import (
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"io"
	"net/http"
)

func (h *ActionHandlers) SetMisleadSpace(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		SetMisleadSpace(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.MisleadSpace) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var req struct {
		Actor  uuid.UUID           `json:"actor_id"`
		Ruling srd521.MisleadSpace `json:"ruling"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF || req.Actor == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid Mislead space ruling")
		return
	}
	if err := service.SetMisleadSpace(r.Context(), campaign, owner, req.Actor, req.Ruling); err != nil {
		h.writeRulingError(w, err, "character not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ActionHandlers) SetMisleadOperation(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		SetMisleadOperation(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, game.MisleadOperation) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var req struct {
		Actor  uuid.UUID             `json:"actor_id"`
		Ruling game.MisleadOperation `json:"ruling"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF || req.Actor == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid Mislead operation")
		return
	}
	if err := service.SetMisleadOperation(r.Context(), campaign, owner, req.Actor, req.Ruling); err != nil {
		h.writeRulingError(w, err, "character not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
