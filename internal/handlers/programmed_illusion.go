package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func (h *ActionHandlers) ProgrammedIllusionRuling(w http.ResponseWriter, r *http.Request) {
	c, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	e, ok := h.Engine.(interface {
		SetProgrammedIllusionDeclaration(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.ProgrammedDeclaration) error
		SetProgrammedIllusionObservation(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.ProgrammedObservation) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var req struct {
		Actor       uuid.UUID                     `json:"actor_id"`
		Declaration *srd521.ProgrammedDeclaration `json:"declaration,omitempty"`
		Observation *srd521.ProgrammedObservation `json:"observation,omitempty"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF || req.Actor == uuid.Nil || (req.Declaration == nil) == (req.Observation == nil) {
		writeError(w, http.StatusUnprocessableEntity, "invalid Programmed Illusion ruling")
		return
	}
	var err error
	if req.Declaration != nil {
		err = e.SetProgrammedIllusionDeclaration(r.Context(), c, owner, req.Actor, *req.Declaration)
	} else {
		err = e.SetProgrammedIllusionObservation(r.Context(), c, owner, req.Actor, *req.Observation)
	}
	if err != nil {
		h.writeRulingError(w, err, "Programmed Illusion unavailable")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
