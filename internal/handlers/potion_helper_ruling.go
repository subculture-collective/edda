package handlers

import (
	"context"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

type potionHelperEngine interface {
	ListPotionHelpers(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*game.PotionHelperScene, error)
	DeclarePotionHelper(context.Context, uuid.UUID, uuid.UUID, game.PotionHelperDeclaration) (uuid.UUID, error)
}

func (h *ActionHandlers) potionHelperRequest(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, potionHelperEngine, bool) {
	c, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, nil, false
	}
	p, ok := h.Engine.(potionHelperEngine)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Potion helper rulings unavailable")
	}
	w.Header().Set("Cache-Control", "no-store")
	return c, owner, p, ok
}
func (h *ActionHandlers) ListPotionHelpers(w http.ResponseWriter, r *http.Request) {
	c, owner, p, ok := h.potionHelperRequest(w, r)
	if !ok {
		return
	}
	actors := r.URL.Query()["actor_id"]
	if len(actors) != 1 {
		writeError(w, http.StatusBadRequest, "invalid actor")
		return
	}
	actor, err := uuid.Parse(actors[0])
	if err != nil || actor == uuid.Nil || actors[0] != actor.String() {
		writeError(w, http.StatusBadRequest, "invalid actor")
		return
	}
	scene, err := p.ListPotionHelpers(r.Context(), c, owner, actor)
	if err != nil {
		h.writeRulingError(w, err, "helper scene not found")
		return
	}
	writeJSON(w, http.StatusOK, scene)
}
func (h *ActionHandlers) DeclarePotionHelper(w http.ResponseWriter, r *http.Request) {
	c, owner, p, ok := h.potionHelperRequest(w, r)
	if !ok {
		return
	}
	var d game.PotionHelperDeclaration
	if !decodeRuling(w, r, &d) {
		return
	}
	token, err := p.DeclarePotionHelper(r.Context(), c, owner, d)
	if err != nil {
		h.writeRulingError(w, err, "helper scene not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]uuid.UUID{"token": token})
}
