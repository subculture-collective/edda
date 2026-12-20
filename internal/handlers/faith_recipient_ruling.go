package handlers

import (
	"context"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

type faithRecipientEngine interface {
	ListFaithRecipientChoices(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*game.FaithRecipientScene, error)
	DeclareFaithRecipient(context.Context, uuid.UUID, uuid.UUID, game.FaithRecipientDeclaration) (uuid.UUID, error)
}

func (h *ActionHandlers) faithRecipientRequest(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, faithRecipientEngine, bool) {
	c, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, nil, false
	}
	g, ok := h.Engine.(faithRecipientEngine)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Shield of Faith recipient rulings unavailable")
	}
	w.Header().Set("Cache-Control", "no-store")
	return c, owner, g, ok
}

func (h *ActionHandlers) ListFaithRecipients(w http.ResponseWriter, r *http.Request) {
	c, owner, g, ok := h.faithRecipientRequest(w, r)
	if !ok {
		return
	}
	actor, err := uuid.Parse(r.URL.Query().Get("actor_id"))
	if err != nil || actor == uuid.Nil {
		writeError(w, http.StatusBadRequest, "invalid actor")
		return
	}
	scene, err := g.ListFaithRecipientChoices(r.Context(), c, owner, actor)
	if err != nil {
		h.writeRulingError(w, err, "recipient scene not found")
		return
	}
	writeJSON(w, http.StatusOK, scene)
}

func (h *ActionHandlers) DeclareFaithRecipient(w http.ResponseWriter, r *http.Request) {
	c, owner, g, ok := h.faithRecipientRequest(w, r)
	if !ok {
		return
	}
	var d game.FaithRecipientDeclaration
	if !decodeRuling(w, r, &d) {
		return
	}
	token, err := g.DeclareFaithRecipient(r.Context(), c, owner, d)
	if err != nil {
		h.writeRulingError(w, err, "recipient scene not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]uuid.UUID{"token": token})
}
