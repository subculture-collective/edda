package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"github.com/google/uuid"
)

type druidicEngine interface {
	PreviewDruidic(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (engine.DruidicPreview, error)
	ConfirmDruidic(context.Context, uuid.UUID, uuid.UUID, engine.DruidicRequest) (engine.DruidicReceipt, error)
	DruidicResult(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) (*engine.DruidicReceipt, error)
}

func (h *ActionHandlers) Druidic(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(druidicEngine)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Druidic is unavailable")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	var response any
	var err error
	if r.Method == http.MethodGet {
		actor, parse := uuid.Parse(r.URL.Query().Get("actor_id"))
		if parse != nil || actor == uuid.Nil {
			writeError(w, http.StatusUnprocessableEntity, "Choose a character")
			return
		}
		if raw := r.URL.Query().Get("action_id"); raw != "" {
			action, parse := uuid.Parse(raw)
			if parse != nil || action == uuid.Nil {
				writeError(w, http.StatusUnprocessableEntity, "Invalid action ID")
				return
			}
			response, err = service.DruidicResult(r.Context(), campaign, owner, actor, action)
		} else {
			response, err = service.PreviewDruidic(r.Context(), campaign, owner, actor)
		}
	} else {
		var req engine.DruidicRequest
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		d.DisallowUnknownFields()
		if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF {
			writeError(w, http.StatusUnprocessableEntity, "Invalid Druidic request")
			return
		}
		response, err = service.ConfirmDruidic(r.Context(), campaign, owner, req)
	}
	if err != nil {
		var refusal engine.RulingRefusal
		switch {
		case errors.Is(err, engine.ErrRulingNotFound):
			writeError(w, http.StatusNotFound, "Druidic unavailable here")
		case errors.Is(err, engine.ErrActionIDConflict), errors.Is(err, engine.ErrActionRefresh), errors.Is(err, engine.ErrTurnInProgress), errors.Is(err, engine.ErrTurnRecoveryRequired):
			writeError(w, http.StatusConflict, "Druidic action changed or unavailable")
		case errors.As(err, &refusal):
			writeError(w, http.StatusUnprocessableEntity, "Invalid Druidic request")
		default:
			writeError(w, http.StatusInternalServerError, "Druidic action unavailable")
		}
		return
	}

	writeJSON(w, http.StatusOK, response)
}
