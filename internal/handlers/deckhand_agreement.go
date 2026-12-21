package handlers

import (
	"context"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

func (h *ActionHandlers) OpenDeckhandAgreement(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		OpenDeckhandAgreement(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, game.DeckhandOffer) (uuid.UUID, error)
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var selection struct {
		Actor    uuid.UUID `json:"actor_id"`
		NPC      uuid.UUID `json:"npc_id"`
		Scene    uuid.UUID `json:"location_id"`
		Rate     int64     `json:"rate_cp"`
		Accepted bool      `json:"accepted_by_npc"`
		Skilled  bool      `json:"naval_skill_verified"`
	}
	if !decodeRuling(w, r, &selection) {
		return
	}
	id, err := service.OpenDeckhandAgreement(r.Context(), campaign, owner, selection.Actor, game.DeckhandOffer{
		NPC: selection.NPC, Scene: selection.Scene, RateCP: selection.Rate, Role: "deckhand",
		AcceptedByNPC: selection.Accepted, NavalSkillVerified: selection.Skilled,
	})
	if err != nil {
		h.writeRulingError(w, err, "work agreement unavailable")
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		ChargeID uuid.UUID `json:"charge_id"`
	}{id})
}
