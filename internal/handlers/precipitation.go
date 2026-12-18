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

func (h *ActionHandlers) DeclareWeather(w http.ResponseWriter, r *http.Request) {
	c, o, _, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	svc, ok := h.Engine.(interface {
		DeclareWeather(context.Context, uuid.UUID, uuid.UUID, game.WeatherDeclaration) (*engine.WeatherRulingReceipt, error)
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Weather ruling unavailable")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var d game.WeatherDeclaration
	if err != nil || dec.Decode(&d) != nil || dec.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusUnprocessableEntity, "Invalid weather ruling")
		return
	}
	receipt, err := svc.DeclareWeather(r.Context(), c, o, d)
	if err != nil {
		h.writeRulingError(w, err, "Weather ruling unavailable")
		return
	}
	writeJSON(w, http.StatusOK, receipt)
}
