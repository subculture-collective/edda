package handlers

import (
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"io"
	"net/http"
)

func (h *ActionHandlers) SetScryingRuling(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		SetScryingRuling(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.ScryingRuling) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var req struct {
		Actor  uuid.UUID            `json:"actor_id"`
		Ruling srd521.ScryingRuling `json:"ruling"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF || req.Actor == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid Scrying ruling")
		return
	}
	if err := service.SetScryingRuling(r.Context(), campaign, owner, req.Actor, req.Ruling); err != nil {
		h.writeRulingError(w, err, "character not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ActionHandlers) SetScryingView(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		SetScryingView(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.ScryingViewRuling) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var req struct {
		Actor  uuid.UUID                `json:"actor_id"`
		Ruling srd521.ScryingViewRuling `json:"ruling"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF || req.Actor == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid Scrying view ruling")
		return
	}
	if err := service.SetScryingView(r.Context(), campaign, owner, req.Actor, req.Ruling); err != nil {
		h.writeRulingError(w, err, "character not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ActionHandlers) SetScryingOrb(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		SetScryingOrb(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.ClairvoyanceOrbRuling) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var req struct {
		Actor  uuid.UUID                    `json:"actor_id"`
		Ruling srd521.ClairvoyanceOrbRuling `json:"ruling"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF || req.Actor == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid Scrying orb ruling")
		return
	}
	if err := service.SetScryingOrb(r.Context(), campaign, owner, req.Actor, req.Ruling); err != nil {
		h.writeRulingError(w, err, "character not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ActionHandlers) SetScryingLocation(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		SetScryingLocation(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.ScryingLocationRuling) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var req struct {
		Actor  uuid.UUID                    `json:"actor_id"`
		Ruling srd521.ScryingLocationRuling `json:"ruling"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF || req.Actor == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid Scrying location ruling")
		return
	}
	if err := service.SetScryingLocation(r.Context(), campaign, owner, req.Actor, req.Ruling); err != nil {
		h.writeRulingError(w, err, "character not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
