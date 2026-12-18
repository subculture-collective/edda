package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

func (h *ActionHandlers) DeclareNutritionDay(w http.ResponseWriter, r *http.Request) {
	campaign, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	svc, ok := h.Engine.(interface {
		DeclareNutritionDay(context.Context, uuid.UUID, uuid.UUID, game.NutritionDeclaration) (*game.NutritionReceipt, error)
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Daily food rulings unavailable")
		return
	}
	var d game.NutritionDeclaration
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err != nil || dec.Decode(&d) != nil || dec.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusUnprocessableEntity, "Invalid daily food declaration")
		return
	}
	receipt, err := svc.DeclareNutritionDay(r.Context(), campaign, owner, d)
	if err != nil {
		h.writeRulingError(w, err, "Daily food ruling unavailable")
		return
	}
	writeJSON(w, http.StatusOK, receipt)
}
