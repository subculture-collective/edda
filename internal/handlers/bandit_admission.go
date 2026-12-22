package handlers

import (
	"context"
	"net/http"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

type banditAdmissionEngine interface {
	ListBanditAdmissions(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, string) (*game.BanditAdmissionScene, error)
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
		writeError(w, http.StatusServiceUnavailable, "Foe initiative rulings unavailable")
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
	statBlock := r.URL.Query().Get("stat_block")
	if statBlock != "" && !slices.Contains(game.RuledFoeSlugs(), statBlock) {
		writeError(w, http.StatusBadRequest, "invalid stat block")
		return
	}
	scene, err := e.ListBanditAdmissions(r.Context(), c, owner, actor, statBlock)
	if err != nil {
		h.writeRulingError(w, err, "Foe initiative scene not found")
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
		h.writeRulingError(w, err, "Foe initiative scene not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
