package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

func (h *ActionHandlers) DeclareTravelParty(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		DeclareTravelParty(context.Context, uuid.UUID, uuid.UUID, engine.TravelPartyDeclaration) (*game.TravelParty, error)
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Party rulings unavailable")
		return
	}
	var d engine.TravelPartyDeclaration
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err != nil || dec.Decode(&d) != nil || dec.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusUnprocessableEntity, "Invalid party declaration")
		return
	}
	party, err := service.DeclareTravelParty(r.Context(), campaign, owner, d)
	if err != nil {
		h.writeRulingError(w, err, "Travel party unavailable")
		return
	}
	writeJSON(w, http.StatusOK, party)
}
