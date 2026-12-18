package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

type spellMessageEngine interface {
	SetMessagePath(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, game.MessagePathInput) error
	SetMessageDraft(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, string) error
	GMMessageDelivery(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, *string) (*game.MessageDelivery, error)
}

func (h *ActionHandlers) SpellMessage(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	en, ok := h.Engine.(spellMessageEngine)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Message unavailable")
		return
	}
	var req struct {
		Actor     uuid.UUID              `json:"actor_id"`
		Mode      string                 `json:"mode"`
		Path      *game.MessagePathInput `json:"path,omitempty"`
		Text      *string                `json:"text,omitempty"`
		Recipient uuid.UUID              `json:"recipient_id,omitempty"`
		Cast      uuid.UUID              `json:"cast_id,omitempty"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	invalid := func() { writeError(w, http.StatusUnprocessableEntity, "invalid Message request") }
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF || req.Actor == uuid.Nil {
		invalid()
		return
	}
	var err error
	switch req.Mode {
	case "path":
		if req.Path == nil || req.Text != nil || req.Recipient != uuid.Nil || req.Cast != uuid.Nil {
			invalid()
			return
		}
		err = en.SetMessagePath(r.Context(), campaign, owner, req.Actor, *req.Path)
	case "draft":
		if req.Text == nil || req.Path != nil || req.Recipient != uuid.Nil || req.Cast != uuid.Nil {
			invalid()
			return
		}
		err = en.SetMessageDraft(r.Context(), campaign, owner, req.Actor, *req.Text)
	case "received", "reply":
		if req.Path != nil || req.Recipient == uuid.Nil || req.Cast == uuid.Nil || ((req.Mode == "reply") != (req.Text != nil)) {
			invalid()
			return
		}
		var d *game.MessageDelivery
		d, err = en.GMMessageDelivery(r.Context(), campaign, owner, req.Actor, req.Recipient, req.Cast, req.Text)
		if err == nil {
			writeJSON(w, http.StatusOK, d)
			return
		}
	default:
		invalid()
		return
	}
	if err != nil {
		h.writeRulingError(w, err, "Message unavailable")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
