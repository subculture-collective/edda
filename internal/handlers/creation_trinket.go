package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math/rand/v2"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/world"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
)

type trinketDice struct{}

func (trinketDice) Intn(n int) int { return rand.IntN(n) }

// PreviewCreationTrinket shows whether the signed-in user can roll the optional
// creation trinket, or the roll already saved. It rolls and writes nothing.
func (h *StartupHandlers) PreviewCreationTrinket(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	userID, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	if h.Pool == nil {
		writeError(w, http.StatusServiceUnavailable, "creation trinkets unavailable")
		return
	}
	offer, err := world.ReadTrinketOffer(r.Context(), h.Pool, userID)
	if err != nil {
		h.Logger.Error("preview creation trinket", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to read the creation trinket")
		return
	}
	writeJSON(w, http.StatusOK, offer)
}

// RollCreationTrinket confirms the one d100 roll and saves it for creation.
// The server rolls; the client names no die or row.
func (h *StartupHandlers) RollCreationTrinket(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	userID, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	var request api.CreationTrinketRollRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil || decoder.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	requestID, err := uuid.Parse(request.RequestID)
	if err != nil || requestID == uuid.Nil || request.ExpectedRevision == "" {
		writeError(w, http.StatusBadRequest, "request_id and expected_revision are required")
		return
	}
	pool, ok := h.Pool.(interface {
		Begin(context.Context) (pgx.Tx, error)
	})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "creation trinkets unavailable")
		return
	}
	dice := h.TrinketDice
	if dice == nil {
		dice = trinketDice{}
	}
	roll, err := world.ConfirmTrinketRoll(r.Context(), pool, userID, requestID, request.ExpectedRevision, dice)
	if status, message, ok := trinketError(err); ok {
		writeError(w, status, message)
		return
	}
	if err != nil {
		h.Logger.Error("roll creation trinket", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to roll the creation trinket")
		return
	}
	writeJSON(w, http.StatusOK, roll)
}

// trinketSelection reads the roll a creation takes, if any.
func trinketSelection(selection *api.CreationTrinketSelection) (*world.TrinketSelection, error) {
	if selection == nil {
		return nil, nil
	}
	rollID, err := uuid.Parse(selection.RollID)
	if err != nil || rollID == uuid.Nil || selection.ExpectedRevision == "" {
		return nil, world.ErrTrinketMissing
	}
	return &world.TrinketSelection{RollID: rollID, ExpectedRevision: selection.ExpectedRevision, Choice: selection.Choice}, nil
}

// trinketError maps a refused trinket to its response. Its messages name only
// the signed-in user's own roll.
func trinketError(err error) (int, string, bool) {
	for _, known := range []struct {
		err    error
		status int
	}{
		{world.ErrTrinketRules, http.StatusBadRequest},
		{world.ErrTrinketChoice, http.StatusBadRequest},
		{world.ErrTrinketMissing, http.StatusConflict},
		{world.ErrTrinketRefresh, http.StatusConflict},
		{world.ErrTrinketRolled, http.StatusConflict},
		{world.ErrTrinketGranted, http.StatusConflict},
		{world.ErrTrinketRequestConflict, http.StatusConflict},
	} {
		if !errors.Is(err, known.err) {
			continue
		}
		message := known.err.Error()
		if known.err == world.ErrTrinketChoice {
			message = "choose what the can sounds like it holds (liquid, sand, spiders or broken glass), and name no choice for any other row"
		}
		return known.status, message, true
	}
	return 0, "", false
}
