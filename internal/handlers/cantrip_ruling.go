package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

// SetCantripRuling records one owner declaration. No player action request
// accepts positions, object facts or skill and spell entitlements.
func (h *ActionHandlers) SetCantripRuling(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := h.Engine.(interface {
		DeclareMageHand(context.Context, uuid.UUID, uuid.UUID, game.MageHandRuling) error
		DeclareDancingLights(context.Context, uuid.UUID, uuid.UUID, game.DancingLightsRuling) error
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return
	}
	var req struct {
		Hand   *game.MageHandRuling      `json:"mage_hand"`
		Lights *game.DancingLightsRuling `json:"dancing_lights"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF || (req.Hand == nil) == (req.Lights == nil) {
		writeError(w, http.StatusUnprocessableEntity, "declare one Mage Hand or Dancing Lights placement")
		return
	}
	var err error
	if req.Hand != nil {
		err = service.DeclareMageHand(r.Context(), campaign, owner, *req.Hand)
	} else {
		err = service.DeclareDancingLights(r.Context(), campaign, owner, *req.Lights)
	}
	if err != nil {
		h.writeRulingError(w, err, "character not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
