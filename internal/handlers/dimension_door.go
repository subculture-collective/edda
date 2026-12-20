package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

type doorRulings interface {
	DeclareDimensionDoor(context.Context, uuid.UUID, uuid.UUID, srd521.DimensionDoorRuling) (uuid.UUID, error)
	ConsentDimensionDoor(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, bool) error
}

func readDoorRuling(w http.ResponseWriter, r *http.Request, d any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	return dec.Decode(d) == nil && dec.Decode(new(any)) == io.EOF
}

func (h *ActionHandlers) DeclareDimensionDoor(w http.ResponseWriter, r *http.Request) {
	c, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(doorRulings)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var input srd521.DimensionDoorRuling
	if !readDoorRuling(w, r, &input) || !input.Valid() {
		writeError(w, http.StatusUnprocessableEntity, "invalid mapped destination")
		return
	}
	if _, err := service.DeclareDimensionDoor(r.Context(), c, owner, input); err != nil {
		h.writeRulingError(w, err, "character not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ActionHandlers) ConsentDimensionDoor(w http.ResponseWriter, r *http.Request) {
	c, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(doorRulings)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var input struct {
		Actor   uuid.UUID `json:"actor_id"`
		Caster  uuid.UUID `json:"caster_id"`
		Offer   uuid.UUID `json:"offer_id"`
		Willing *bool     `json:"willing"`
	}
	if !readDoorRuling(w, r, &input) || input.Actor == uuid.Nil || input.Caster == uuid.Nil || input.Offer == uuid.Nil || input.Willing == nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid prospective companion decision")
		return
	}
	if err := service.ConsentDimensionDoor(r.Context(), c, owner, input.Actor, input.Caster, input.Offer, *input.Willing); err != nil {
		h.writeRulingError(w, err, "offer not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
