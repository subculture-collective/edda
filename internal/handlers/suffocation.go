package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"io"
	"net/http"
)

func (h *ActionHandlers) DeclareAir(w http.ResponseWriter, r *http.Request) {
	c, o, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	svc, ok := h.Engine.(interface {
		DeclareAir(context.Context, uuid.UUID, uuid.UUID, game.AirDeclaration) (*srd521.SuffocationReceipt, error)
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Breathing ruling unavailable")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var d game.AirDeclaration
	if err != nil || dec.Decode(&d) != nil || dec.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusUnprocessableEntity, "Invalid breathing ruling")
		return
	}
	receipt, err := svc.DeclareAir(r.Context(), c, o, d)
	if err != nil {
		h.writeRulingError(w, err, "Breathing ruling unavailable")
		return
	}
	writeJSON(w, http.StatusOK, receipt)
}
