package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

type bodyAgeEngine interface {
	PreviewBodyAge(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (engine.BodyAgePreview, error)
	ConfirmBodyAge(context.Context, uuid.UUID, uuid.UUID, engine.BodyAgeRequest) (srd521.BodyAgeProjection, error)
}

func (h *ActionHandlers) BodyAge(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(bodyAgeEngine)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Archdruid body age is unavailable")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	var out any
	var err error
	if r.Method == http.MethodGet {
		actor, parse := uuid.Parse(r.URL.Query().Get("actor_id"))
		if parse != nil || actor == uuid.Nil {
			writeError(w, http.StatusUnprocessableEntity, "Choose a character")
			return
		}
		out, err = service.PreviewBodyAge(r.Context(), campaign, owner, actor)
	} else {
		var req engine.BodyAgeRequest
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		d.DisallowUnknownFields()
		if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF {
			writeError(w, http.StatusUnprocessableEntity, "Invalid Archdruid age request")
			return
		}
		out, err = service.ConfirmBodyAge(r.Context(), campaign, owner, req)
	}
	if err != nil {
		if errors.Is(err, engine.ErrActionRefresh) || errors.Is(err, engine.ErrActionIDConflict) {
			writeError(w, http.StatusConflict, "Archdruid age changed or unavailable")
			return
		}
		h.writeRulingError(w, err, "Archdruid body age unavailable")
		return
	}
	writeJSON(w, http.StatusOK, out)
}
