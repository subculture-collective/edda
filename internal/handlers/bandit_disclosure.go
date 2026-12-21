package handlers

import (
	"context"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

type banditDisclosureEngine interface {
	PreviewBanditDisclosure(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, string) (*game.BanditDisclosureChoice, error)
	ConfirmBanditDisclosure(context.Context, uuid.UUID, uuid.UUID, game.BanditDisclosureDeclaration) error
}

func (h *ActionHandlers) banditDisclosureRequest(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, banditDisclosureEngine, bool) {
	w.Header().Set("Cache-Control", "no-store")
	c, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, nil, false
	}
	e, ok := h.Engine.(banditDisclosureEngine)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Named introduction unavailable")
	}
	return c, owner, e, ok
}

func (h *ActionHandlers) PreviewBanditDisclosure(w http.ResponseWriter, r *http.Request) {
	c, owner, e, ok := h.banditDisclosureRequest(w, r)
	if !ok {
		return
	}
	actor, _ := uuid.Parse(r.URL.Query().Get("actor_id"))
	name := r.URL.Query().Get("name")
	choice, err := e.PreviewBanditDisclosure(r.Context(), c, owner, actor, name)
	if err != nil {
		h.writeRulingError(w, err, "Named creature not found in this scene")
		return
	}
	writeJSON(w, http.StatusOK, choice)
}

func (h *ActionHandlers) ConfirmBanditDisclosure(w http.ResponseWriter, r *http.Request) {
	c, owner, e, ok := h.banditDisclosureRequest(w, r)
	if !ok {
		return
	}
	var d game.BanditDisclosureDeclaration
	if !decodeRuling(w, r, &d) {
		return
	}
	if err := e.ConfirmBanditDisclosure(r.Context(), c, owner, d); err != nil {
		h.writeRulingError(w, err, "Named creature not found in this scene")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
