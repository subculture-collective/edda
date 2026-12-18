package handlers

import (
	"context"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type hearingRulingEngine interface {
	DeclareHearingContact(context.Context, uuid.UUID, uuid.UUID, game.HearingDeclaration) (uuid.UUID, error)
	RevokeHearingContact(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) error
	HearingContacts(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) ([]game.HearingContact, error)
}

func (h *ActionHandlers) hearingRequest(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, hearingRulingEngine, bool) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, nil, false
	}
	g, ok := h.Engine.(hearingRulingEngine)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "hearing rulings unavailable")
	}
	return campaign, owner, g, ok
}
func (h *ActionHandlers) DeclareHearingContact(w http.ResponseWriter, r *http.Request) {
	campaign, owner, g, ok := h.hearingRequest(w, r)
	if !ok {
		return
	}
	var d game.HearingDeclaration
	if !decodeRuling(w, r, &d) {
		return
	}
	token, err := g.DeclareHearingContact(r.Context(), campaign, owner, d)
	if err != nil {
		h.writeRulingError(w, err, "contact not found")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]uuid.UUID{"token": token})
}
func (h *ActionHandlers) RevokeHearingContact(w http.ResponseWriter, r *http.Request) {
	campaign, owner, g, ok := h.hearingRequest(w, r)
	if !ok {
		return
	}
	token, err := uuid.Parse(chi.URLParam(r, "token"))
	listener, err2 := uuid.Parse(r.URL.Query().Get("listener_id"))
	if err != nil || err2 != nil || token == uuid.Nil || listener == uuid.Nil {
		writeError(w, http.StatusBadRequest, "invalid contact")
		return
	}
	if err := g.RevokeHearingContact(r.Context(), campaign, owner, listener, token); err != nil {
		h.writeRulingError(w, err, "contact not found")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}
func (h *ActionHandlers) HearingContacts(w http.ResponseWriter, r *http.Request) {
	campaign, owner, g, ok := h.hearingRequest(w, r)
	if !ok {
		return
	}
	listener, err := uuid.Parse(r.URL.Query().Get("listener_id"))
	if err != nil || listener == uuid.Nil {
		writeError(w, http.StatusBadRequest, "invalid listener")
		return
	}
	contacts, err := g.HearingContacts(r.Context(), campaign, owner, listener)
	if err != nil {
		h.writeRulingError(w, err, "contact not found")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, contacts)
}
