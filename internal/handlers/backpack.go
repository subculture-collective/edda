package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"io"
	"net/http"
)

func (h *ActionHandlers) DeclareBackpackVolume(w http.ResponseWriter, r *http.Request) {
	campaign, user, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	owner, ok := h.Engine.(interface {
		DeclareBackpackVolume(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, int64) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Backpack rulings unavailable.")
		return
	}
	var b struct {
		ActorID uuid.UUID `json:"actor_id"`
		ItemID  uuid.UUID `json:"item_id"`
		Volume  int64     `json:"unit_volume_milli_cuft"`
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err != nil || d.Decode(&b) != nil || d.Decode(new(any)) != io.EOF || b.ActorID == uuid.Nil || b.ItemID == uuid.Nil || b.Volume <= 0 {
		writeError(w, http.StatusUnprocessableEntity, "Invalid measured occupied volume.")
		return
	}
	if err := owner.DeclareBackpackVolume(r.Context(), campaign, user, b.ActorID, b.ItemID, b.Volume); err != nil {
		h.writeRulingError(w, err, "character or item not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (h *CharacterHandlers) ReadBackpacks(w http.ResponseWriter, r *http.Request) {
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
	if h.Pool == nil {
		writeError(w, http.StatusServiceUnavailable, "Backpack unavailable")
		return
	}
	c, pc, err := game.ReadActionSnapshot(r.Context(), h.Pool, campaign, actor, user, false)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && (c.RulesVersion != "srd-5.2.1" || pc.UserID != user) {
		writeError(w, http.StatusNotFound, "character not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Backpack unavailable")
		return
	}
	state, err := game.ReadBackpackState(r.Context(), h.Pool, campaign, actor)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Backpack unavailable")
		return
	}
	writeJSON(w, http.StatusOK, state)
}
