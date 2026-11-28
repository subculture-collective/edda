package handlers

import (
	"context"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// craftRulingEngine records the GM's crafting rulings. Its write routes are
// registered through CampaignRoutes.
type craftRulingEngine interface {
	RecordCraftRuling(context.Context, uuid.UUID, uuid.UUID, engine.CraftRulingDeclaration) (*game.CraftRuling, error)
	DiscloseCraftRuling(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*game.CraftRuling, error)
	WithdrawCraftRuling(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error
	CraftRulings(context.Context, uuid.UUID, uuid.UUID) ([]game.CraftRuling, error)
}

func (h *ActionHandlers) craftRulingRequest(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, craftRulingEngine, bool) {
	campaignID, user, _, ok := h.rulingRequest(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, nil, false
	}
	rulings, ok := h.Engine.(craftRulingEngine)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return uuid.Nil, uuid.Nil, nil, false
	}
	return campaignID, user, rulings, true
}

// craftRulingID reads the {ruling} path parameter.
func craftRulingID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "ruling"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid ruling id")
	}
	return id, err == nil
}

// RecordCraftRuling handles POST /campaigns/{id}/crafting/rulings.
func (h *ActionHandlers) RecordCraftRuling(w http.ResponseWriter, r *http.Request) {
	campaignID, user, rulings, ok := h.craftRulingRequest(w, r)
	var request engine.CraftRulingDeclaration
	if !ok || !decodeRuling(w, r, &request) {
		return
	}
	if request.ActorID == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "actor_id is required")
		return
	}
	ruling, err := rulings.RecordCraftRuling(r.Context(), campaignID, user, request)
	if err != nil {
		h.writeRulingError(w, err, "character not found")
		return
	}
	writeJSON(w, http.StatusOK, ruling)
}

// DiscloseCraftRuling handles
// POST /campaigns/{id}/crafting/rulings/{ruling}/disclose with an empty object.
func (h *ActionHandlers) DiscloseCraftRuling(w http.ResponseWriter, r *http.Request) {
	campaignID, user, rulings, ok := h.craftRulingRequest(w, r)
	if !ok || !decodeRuling(w, r, &struct{}{}) {
		return
	}
	rulingID, ok := craftRulingID(w, r)
	if !ok {
		return
	}
	ruling, err := rulings.DiscloseCraftRuling(r.Context(), campaignID, user, rulingID)
	if err != nil {
		h.writeRulingError(w, err, "ruling not found")
		return
	}
	writeJSON(w, http.StatusOK, ruling)
}

// WithdrawCraftRuling handles DELETE /campaigns/{id}/crafting/rulings/{ruling}.
func (h *ActionHandlers) WithdrawCraftRuling(w http.ResponseWriter, r *http.Request) {
	campaignID, user, rulings, ok := h.craftRulingRequest(w, r)
	if !ok {
		return
	}
	rulingID, ok := craftRulingID(w, r)
	if !ok {
		return
	}
	if err := rulings.WithdrawCraftRuling(r.Context(), campaignID, user, rulingID); err != nil {
		h.writeRulingError(w, err, "ruling not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListCraftRulings handles GET /campaigns/{id}/crafting/rulings. The campaign
// owner is the GM, so it includes undisclosed rulings.
func (h *ActionHandlers) ListCraftRulings(w http.ResponseWriter, r *http.Request) {
	campaignID, user, rulings, ok := h.craftRulingRequest(w, r)
	if !ok {
		return
	}
	saved, err := rulings.CraftRulings(r.Context(), campaignID, user)
	if err != nil {
		h.writeRulingError(w, err, "campaign not found")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, saved)
}
