package handlers

import (
	"context"
	"net/http"
	"net/url"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"github.com/google/uuid"
)

type magicOfferReader interface {
	ReadMagicOffer(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, string, string) (*uuid.UUID, error)
}

// ReadMagicOffer handles GET /campaigns/{id}/economy/magic-item-offer.
func (h *ActionHandlers) ReadMagicOffer(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	campaign, err := campaignIDFromURL(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid campaign id")
		return
	}
	owner, ok := auth.UserFromContext(r.Context())
	if !ok || owner == uuid.Nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	actor, scene, direction, identity, ok := magicOfferSelection(w, r)
	if !ok {
		return
	}
	reader, ok := h.Engine.(magicOfferReader)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	id, err := reader.ReadMagicOffer(r.Context(), campaign, owner, actor, scene, direction, identity)
	if err != nil {
		h.writeRulingError(w, err, "offer selection not found")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Active  bool       `json:"active"`
		OfferID *uuid.UUID `json:"offer_id,omitempty"`
	}{Active: id != nil, OfferID: id})
}

func magicOfferSelection(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, string, string, bool) {
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(values) != 4 || len(values["actor_id"]) != 1 || len(values["location_id"]) != 1 ||
		len(values["direction"]) != 1 || len(values["identity"]) != 1 {
		writeError(w, http.StatusBadRequest, "choose one actor, location, direction and catalogue identity")
		return uuid.Nil, uuid.Nil, "", "", false
	}
	actor, actorErr := uuid.Parse(values.Get("actor_id"))
	scene, sceneErr := uuid.Parse(values.Get("location_id"))
	if actorErr != nil || sceneErr != nil || actor == uuid.Nil || scene == uuid.Nil {
		writeError(w, http.StatusBadRequest, "invalid actor or location id")
		return uuid.Nil, uuid.Nil, "", "", false
	}
	return actor, scene, values.Get("direction"), values.Get("identity"), true
}
