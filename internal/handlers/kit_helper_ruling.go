package handlers

import (
	"context"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

type kitHelperEngine interface {
	ListKitHelpers(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*game.KitHelperScene, error)
	DeclareKitHelper(context.Context, uuid.UUID, uuid.UUID, game.KitHelperDeclaration) (uuid.UUID, error)
}

func (h *ActionHandlers) kitHelperRequest(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, kitHelperEngine, bool) {
	c, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, nil, false
	}
	p, ok := h.Engine.(kitHelperEngine)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Healer’s Kit helper rulings unavailable")
	}
	w.Header().Set("Cache-Control", "no-store")
	return c, owner, p, ok
}
func (h *ActionHandlers) ListKitHelpers(w http.ResponseWriter, r *http.Request) {
	c, owner, p, ok := h.kitHelperRequest(w, r)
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
	scene, err := p.ListKitHelpers(r.Context(), c, owner, actor)
	if err != nil {
		h.writeRulingError(w, err, "helper scene not found")
		return
	}
	writeJSON(w, http.StatusOK, scene)
}
func (h *ActionHandlers) DeclareKitHelper(w http.ResponseWriter, r *http.Request) {
	c, owner, p, ok := h.kitHelperRequest(w, r)
	if !ok {
		return
	}
	var d game.KitHelperDeclaration
	if !decodeRuling(w, r, &d) {
		return
	}
	token, err := p.DeclareKitHelper(r.Context(), c, owner, d)
	if err != nil {
		h.writeRulingError(w, err, "helper scene not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]uuid.UUID{"token": token})
}
