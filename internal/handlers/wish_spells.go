package handlers

import (
	"errors"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// GetWishSpells lists the spells that the character's own Wish can duplicate, or the one
// of the item that item_id names. A character without that Wish gets none.
func (h *CharacterHandlers) GetWishSpells(w http.ResponseWriter, r *http.Request) {
	campaign, err := campaignIDFromURL(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid campaign ID")
		return
	}
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	actor, err := uuid.Parse(r.URL.Query().Get("actor_id"))
	if err != nil || actor == uuid.Nil {
		writeError(w, http.StatusBadRequest, "invalid actor ID")
		return
	}
	var item uuid.UUID
	if named := r.URL.Query().Get("item_id"); named != "" {
		if item, err = uuid.Parse(named); err != nil || item == uuid.Nil {
			writeError(w, http.StatusBadRequest, "invalid item ID")
			return
		}
	}
	if h.Pool == nil {
		writeError(w, http.StatusServiceUnavailable, "Wish unavailable")
		return
	}
	c, pc, err := game.ReadActionSnapshot(r.Context(), h.Pool, campaign, actor, user, false)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && c.RulesVersion != domain.RulesVersionSRD521 {
		writeError(w, http.StatusNotFound, "character not found")
		return
	}
	if err == nil {
		if item == uuid.Nil {
			item = game.OwnWish(pc)
		}
		response := api.WishSpellsResponse{ItemID: item.String()}
		if response.Spells, err = game.WishSpells(r.Context(), h.Pool, pc, item); err == nil {
			writeJSON(w, http.StatusOK, response)
			return
		}
	}
	h.Logger.Error("list the spells of a Wish", "campaign_id", campaign, "error", err)
	writeError(w, http.StatusInternalServerError, "Wish unavailable")
}
