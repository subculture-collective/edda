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

type beastSpeechEngine interface {
	PreviewBeastSpeech(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) ([]engine.BeastSpeechChoice, error)
	ConfirmBeastSpeech(context.Context, uuid.UUID, uuid.UUID, engine.BeastSpeechRequest) (engine.BeastSpeechReceipt, error)
	BeastSpeechResult(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) (*engine.BeastSpeechReceipt, error)
	SetBeastSpeechRuling(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, srd521.BeastSpeechRuling) error
}

func (h *ActionHandlers) BeastSpeech(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(beastSpeechEngine)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Beast communication is unavailable.")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	var response any
	var err error
	switch r.Method {
	case http.MethodGet:
		actor, parse := uuid.Parse(r.URL.Query().Get("actor_id"))
		if parse != nil || actor == uuid.Nil {
			writeError(w, http.StatusUnprocessableEntity, "Choose a character.")
			return
		}
		if raw := r.URL.Query().Get("action_id"); raw != "" {
			id, parse := uuid.Parse(raw)
			if parse != nil || id == uuid.Nil {
				writeError(w, http.StatusUnprocessableEntity, "Invalid action ID.")
				return
			}
			response, err = service.BeastSpeechResult(r.Context(), campaign, owner, actor, id)
		} else {
			response, err = service.PreviewBeastSpeech(r.Context(), campaign, owner, actor)
		}
	case http.MethodPost:
		var req engine.BeastSpeechRequest
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		d.DisallowUnknownFields()
		if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF {
			writeError(w, http.StatusUnprocessableEntity, "Invalid Beast communication request.")
			return
		}
		response, err = service.ConfirmBeastSpeech(r.Context(), campaign, owner, req)
	case http.MethodPut:
		var req struct {
			Actor  uuid.UUID                `json:"actor_id"`
			Target uuid.UUID                `json:"target_id"`
			Ruling srd521.BeastSpeechRuling `json:"ruling"`
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
		d.DisallowUnknownFields()
		if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF {
			writeError(w, http.StatusUnprocessableEntity, "Invalid Beast communication ruling.")
			return
		}
		err = service.SetBeastSpeechRuling(r.Context(), campaign, owner, req.Actor, req.Target, req.Ruling)
		if err == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	if err != nil {
		var refusal engine.RulingRefusal
		switch {
		case errors.Is(err, engine.ErrRulingNotFound):
			writeError(w, http.StatusNotFound, "Beast communication unavailable.")
		case errors.Is(err, engine.ErrActionRefresh), errors.Is(err, engine.ErrActionIDConflict), errors.Is(err, engine.ErrTurnInProgress), errors.Is(err, engine.ErrTurnRecoveryRequired):
			writeError(w, http.StatusConflict, "Beast communication changed or is unavailable.")
		case errors.As(err, &refusal):
			writeError(w, http.StatusUnprocessableEntity, refusal.Reason)
		default:
			writeError(w, http.StatusInternalServerError, "Beast communication unavailable.")
		}
		return
	}
	writeJSON(w, http.StatusOK, response)
}
