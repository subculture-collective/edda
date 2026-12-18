package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"io"
	"net/http"
)

func (h *ActionHandlers) DeclareTravelMount(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		DeclareTravelMount(context.Context, uuid.UUID, uuid.UUID, game.MountDeclaration) (*game.MountReceipt, error)
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Travel mount ruling unavailable")
		return
	}
	var d game.MountDeclaration
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err != nil || dec.Decode(&d) != nil || dec.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusUnprocessableEntity, "Invalid travel mount declaration")
		return
	}
	rule, err := service.DeclareTravelMount(r.Context(), campaign, owner, d)
	if err != nil {
		h.writeRulingError(w, err, "Travel mount ruling unavailable")
		return
	}
	writeJSON(w, http.StatusOK, rule)
}
