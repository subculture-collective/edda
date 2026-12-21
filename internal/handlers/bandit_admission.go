package handlers

import (
	"context"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

type banditAdmissionEngine interface {
	ListBanditAdmissions(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*game.BanditAdmissionScene, error)
	SetBanditAdmission(context.Context, uuid.UUID, uuid.UUID, game.BanditAdmissionDeclaration) error
}

func (h *ActionHandlers) banditAdmissionRequest(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, banditAdmissionEngine, bool) {
	w.Header().Set("Cache-Control", "no-store")
	c, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, nil, false
	}
	e, ok := h.Engine.(banditAdmissionEngine)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Bandit initiative rulings unavailable")
	}
	return c, owner, e, ok
}

func (h *ActionHandlers) ListBanditAdmissions(w http.ResponseWriter, r *http.Request) {
	c, owner, e, ok := h.banditAdmissionRequest(w, r)
	if !ok {
		return
	}
	actor, err := uuid.Parse(r.URL.Query().Get("actor_id"))
	if err != nil || actor == uuid.Nil {
		writeError(w, http.StatusBadRequest, "invalid actor")
		return
	}
	scene, err := e.ListBanditAdmissions(r.Context(), c, owner, actor)
	if err != nil {
		h.writeRulingError(w, err, "Bandit initiative scene not found")
		return
	}
	writeJSON(w, http.StatusOK, scene)
}

func (h *ActionHandlers) SetBanditAdmission(w http.ResponseWriter, r *http.Request) {
	c, owner, e, ok := h.banditAdmissionRequest(w, r)
	if !ok {
		return
	}
	var d game.BanditAdmissionDeclaration
	if !decodeRuling(w, r, &d) {
		return
	}
	if err := e.SetBanditAdmission(r.Context(), c, owner, d); err != nil {
		h.writeRulingError(w, err, "Bandit initiative scene not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
