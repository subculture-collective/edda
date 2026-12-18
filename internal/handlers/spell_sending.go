package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

type spellSendingEngine interface {
	BlockSending(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) error
	SetSendingContact(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, game.SendingContact) error
	SetSendingDraft(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, string) error
	GMSendingDelivery(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, *string) (*game.SendingReceipt, error)
}

func (h *ActionHandlers) SpellSending(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	en, ok := h.Engine.(spellSendingEngine)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Sending unavailable")
		return
	}
	var req struct {
		Actor     uuid.UUID            `json:"actor_id"`
		Mode      string               `json:"mode"`
		Contact   *game.SendingContact `json:"contact,omitempty"`
		Text      *string              `json:"text,omitempty"`
		Recipient uuid.UUID            `json:"recipient_id,omitempty"`
		Cast      uuid.UUID            `json:"cast_id,omitempty"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	invalid := func() { writeError(w, http.StatusUnprocessableEntity, "invalid Sending request") }
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF || req.Actor == uuid.Nil {
		invalid()
		return
	}
	var err error
	switch req.Mode {
	case "contact":
		if req.Contact == nil || req.Text != nil || req.Recipient != uuid.Nil || req.Cast != uuid.Nil {
			invalid()
			return
		}
		err = en.SetSendingContact(r.Context(), campaign, owner, req.Actor, *req.Contact)
	case "draft":
		if req.Text == nil || req.Contact != nil || req.Recipient != uuid.Nil || req.Cast != uuid.Nil {
			invalid()
			return
		}
		err = en.SetSendingDraft(r.Context(), campaign, owner, req.Actor, *req.Text)
	case "block":
		if req.Contact != nil || req.Text != nil || req.Recipient == uuid.Nil || req.Cast == uuid.Nil {
			invalid()
			return
		}
		err = en.BlockSending(r.Context(), campaign, owner, req.Actor, req.Recipient, req.Cast)
	case "received", "reply":
		if req.Contact != nil || req.Recipient == uuid.Nil || req.Cast == uuid.Nil || ((req.Mode == "reply") != (req.Text != nil)) {
			invalid()
			return
		}
		var d *game.SendingReceipt
		d, err = en.GMSendingDelivery(r.Context(), campaign, owner, req.Actor, req.Recipient, req.Cast, req.Text)
		if err == nil {
			writeJSON(w, http.StatusOK, d)
			return
		}
	default:
		invalid()
		return
	}
	if err != nil {
		h.writeRulingError(w, err, "Sending unavailable")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
