package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/llmaccess"
	"git.subcult.tv/subculture-collective/edda/internal/logging"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// rulingEngine declares server-owned facts for the campaign owner acting as
// game master. These routes are registered through CampaignRoutes.
type rulingEngine interface {
	RulingScene(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*game.RulingScene, error)
	DeclareDoor(context.Context, uuid.UUID, uuid.UUID, game.DoorDeclaration) (uuid.UUID, error)
	PublishBackground(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.AuthoredBackground) error
	SetAlignmentApproval(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, string, bool) error
	DeclareRoute(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, []byte) (*engine.RouteRuling, error)
	DeclareFall(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, game.DeclaredFall) (*game.DeclaredFall, error)
}

// DeclareRoute handles PUT /campaigns/{id}/locations/{lid}/routes/{to}: the
// body is the route fact object stored in location_connections.srd521_route.
func (h *ActionHandlers) DeclareRoute(w http.ResponseWriter, r *http.Request) {
	campaignID, user, rulings, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	fromID, errFrom := uuid.Parse(chi.URLParam(r, "lid"))
	toID, errTo := uuid.Parse(chi.URLParam(r, "to"))
	if errFrom != nil || errTo != nil {
		writeError(w, http.StatusBadRequest, "invalid location id")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid route facts")
		return
	}
	ruling, err := rulings.DeclareRoute(r.Context(), campaignID, user, fromID, toID, body)
	if err != nil {
		h.writeRulingError(w, err, "connection not found")
		return
	}
	writeJSON(w, http.StatusOK, ruling)
}

// DeclareFall handles POST /campaigns/{id}/character/fall: actor_id plus the
// declared fall facts. The server assigns the declaration's id.
func (h *ActionHandlers) DeclareFall(w http.ResponseWriter, r *http.Request) {
	campaignID, user, rulings, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	var request struct {
		ActorID uuid.UUID `json:"actor_id"`
		game.DeclaredFall
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err != nil || decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusUnprocessableEntity, "invalid fall declaration")
		return
	}
	if request.ActorID == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "actor_id is required")
		return
	}
	fall, err := rulings.DeclareFall(r.Context(), campaignID, user, request.ActorID, request.DeclaredFall)
	if err != nil {
		h.writeRulingError(w, err, "character not found")
		return
	}
	writeJSON(w, http.StatusOK, fall)
}

func (h *ActionHandlers) rulingRequest(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, rulingEngine, bool) {
	campaignID, err := campaignIDFromURL(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid campaign id")
		return uuid.Nil, uuid.Nil, nil, false
	}
	user, ok := auth.UserFromContext(r.Context())
	if !ok || user == uuid.Nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return uuid.Nil, uuid.Nil, nil, false
	}
	rulings, ok := h.Engine.(rulingEngine)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return uuid.Nil, uuid.Nil, nil, false
	}
	return campaignID, user, rulings, true
}

func (h *ActionHandlers) writeRulingError(w http.ResponseWriter, err error, missing string) {
	var refusal engine.RulingRefusal
	switch {
	case errors.Is(err, engine.ErrRulingNotFound):
		writeError(w, http.StatusNotFound, missing)
	case errors.As(err, &refusal) && refusal.Conflict:
		writeError(w, http.StatusConflict, refusal.Reason)
	case errors.As(err, &refusal):
		writeError(w, http.StatusUnprocessableEntity, refusal.Reason)
	case errors.Is(err, engine.ErrTurnInProgress), errors.Is(err, engine.ErrTurnRecoveryRequired):
		writeError(w, http.StatusConflict, err.Error())
	default:
		h.Logger.Error("GM ruling", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to record the ruling")
	}
}

// SetAlignmentApproval handles PUT /campaigns/{id}/character/alignment-approval.
func (h *ActionHandlers) SetAlignmentApproval(w http.ResponseWriter, r *http.Request) {
	campaign, user, rulings, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	var request struct {
		ActorID   uuid.UUID `json:"actor_id"`
		Alignment string    `json:"alignment"`
		Approved  *bool     `json:"approved"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF || request.ActorID == uuid.Nil || request.Approved == nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid alignment ruling")
		return
	}
	if err := rulings.SetAlignmentApproval(r.Context(), campaign, user, request.ActorID, request.Alignment, *request.Approved); err != nil {
		h.writeRulingError(w, err, "character not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// PublishBackground records one immutable GM publication. Its UUID makes
// delivery retries safe, and cannot address a printed background.
func (h *ActionHandlers) PublishBackground(w http.ResponseWriter, r *http.Request) {
	campaign, user, gm, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	var request struct {
		Version    uuid.UUID                 `json:"version_id"`
		Source     string                    `json:"source_version"`
		Definition srd521.AuthoredBackground `json:"definition"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF || request.Version == uuid.Nil || request.Source != "5.2.1" {
		writeError(w, http.StatusUnprocessableEntity, "invalid background publication")
		return
	}
	err := gm.PublishBackground(r.Context(), campaign, user, request.Version, request.Definition)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, engine.ErrActionIDConflict):
		writeError(w, http.StatusConflict, "background version already published")
	case errors.Is(err, srd521.ErrAuthoredBackground):
		writeError(w, http.StatusUnprocessableEntity, "invalid background publication")
	default:
		h.writeRulingError(w, err, "campaign not found")
	}
}

// SetMissileDawn records the GM's plane ruling without changing time or
// activating an item. The engine checks the authenticated campaign owner.
func (h *ActionHandlers) SetMissileDawn(w http.ResponseWriter, r *http.Request) {
	campaign, user, gm, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := gm.(interface {
		SetMissileDawn(context.Context, uuid.UUID, uuid.UUID, game.MissileDawn) error
	})
	if !ok {
		writeError(w, 503, "GM rulings unavailable")
		return
	}
	var req struct {
		ID           uuid.UUID `json:"id"`
		PlaneHasDawn *bool     `json:"plane_has_dawn"`
		At           int       `json:"at"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF || req.PlaneHasDawn == nil {
		writeError(w, 422, "invalid dawn ruling")
		return
	}
	if err := service.SetMissileDawn(r.Context(), campaign, user, game.MissileDawn{ID: req.ID, PlaneHasDawn: *req.PlaneHasDawn, At: req.At}); err != nil {
		h.writeRulingError(w, err, "campaign not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ActionHandlers) RulingScene(w http.ResponseWriter, r *http.Request) {
	campaign, user, gm, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	actor, err := uuid.Parse(r.URL.Query().Get("actor_id"))
	if err != nil || actor == uuid.Nil {
		writeError(w, 400, "invalid actor")
		return
	}
	scene, err := gm.RulingScene(r.Context(), campaign, user, actor)
	if err != nil {
		h.writeRulingError(w, err, "scene not found")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, scene)
}

func (h *ActionHandlers) DeclareDoor(w http.ResponseWriter, r *http.Request) {
	campaign, user, gm, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	var d game.DoorDeclaration
	if !decodeRuling(w, r, &d) {
		return
	}
	id, err := gm.DeclareDoor(r.Context(), campaign, user, d)
	if err != nil {
		h.writeRulingError(w, err, "scene not found")
		return
	}
	writeJSON(w, 201, map[string]uuid.UUID{"id": id})
}

// DeclareMovementStep records owner-authorized surface and check facts.
func (h *ActionHandlers) DeclareMovementStep(w http.ResponseWriter, r *http.Request) {
	campaign, user, gm, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := gm.(interface {
		DeclareMovementStep(context.Context, uuid.UUID, uuid.UUID, game.MovementRuling) error
	})
	if !ok {
		writeError(w, 503, "GM rulings unavailable")
		return
	}
	var d game.MovementRuling
	if !decodeRuling(w, r, &d) {
		return
	}
	if err := service.DeclareMovementStep(r.Context(), campaign, user, d); err != nil {
		h.writeRulingError(w, err, "movement scene not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ActionHandlers) DeclareOilSquare(w http.ResponseWriter, r *http.Request) {
	campaign, user, gm, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := gm.(interface {
		DeclareOilSquare(context.Context, uuid.UUID, uuid.UUID, game.OilSquareRuling) error
	})
	if !ok {
		writeError(w, 503, "GM rulings unavailable")
		return
	}
	var d game.OilSquareRuling
	if !decodeRuling(w, r, &d) {
		return
	}
	if err := service.DeclareOilSquare(r.Context(), campaign, user, d); err != nil {
		h.writeRulingError(w, err, "Oil square scene not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DeclareCreatureBetween records which creature stands between a Halfling and
// some foes.
func (h *ActionHandlers) DeclareCreatureBetween(w http.ResponseWriter, r *http.Request) {
	campaign, user, gm, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := gm.(interface {
		DeclareCreatureBetween(context.Context, uuid.UUID, uuid.UUID, game.CreatureBetween) error
	})
	if !ok {
		writeError(w, 503, "GM rulings unavailable")
		return
	}
	var d game.CreatureBetween
	if !decodeRuling(w, r, &d) {
		return
	}
	if err := service.DeclareCreatureBetween(r.Context(), campaign, user, d); err != nil {
		h.writeRulingError(w, err, "scene not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DeclareScene records the owner's answers about the scene of one spell.
func (h *ActionHandlers) DeclareScene(w http.ResponseWriter, r *http.Request) {
	campaign, user, gm, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := gm.(interface {
		DeclareScene(context.Context, uuid.UUID, uuid.UUID, game.SceneRulingRequest) error
	})
	if !ok {
		writeError(w, 503, "GM rulings unavailable")
		return
	}
	var d game.SceneRulingRequest
	if !decodeRuling(w, r, &d) {
		return
	}
	if err := service.DeclareScene(r.Context(), campaign, user, d); err != nil {
		h.writeRulingError(w, err, "scene not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// AskScene has the storyteller answer what one spell asks about the scene. The
// answers are saved and not returned: an omen shows when the spell is cast.
func (h *ActionHandlers) AskScene(w http.ResponseWriter, r *http.Request) {
	campaign, user, gm, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := gm.(interface {
		AskScene(context.Context, uuid.UUID, uuid.UUID, game.SceneAskRequest) error
	})
	if !ok {
		writeError(w, 503, "GM rulings unavailable")
		return
	}
	var d game.SceneAskRequest
	if !decodeRuling(w, r, &d) {
		return
	}
	// The answers are kept when the client stops waiting for the model.
	ctx, cancel := h.turnContext(r.Context())
	defer cancel()
	err := service.AskScene(ctx, campaign, user, d)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, llm.ErrProviderRequired):
		llmaccess.WriteProviderRequired(w, err)
	case errors.Is(err, engine.ErrSceneUnanswered):
		// The wrapped detail can quote a provider error.
		h.Logger.Error("ask the storyteller about a scene", "campaign_id", campaign, "error", logging.Redact(err.Error()))
		writeError(w, http.StatusBadGateway, engine.ErrSceneUnanswered.Error())
	default:
		h.writeRulingError(w, err, "scene not found")
	}
}

func (h *ActionHandlers) DeclareSunburstOverlap(w http.ResponseWriter, r *http.Request) {
	campaign, user, gm, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := gm.(interface {
		DeclareSunburstOverlap(context.Context, uuid.UUID, uuid.UUID, game.SunburstOverlapDeclaration) error
	})
	if !ok {
		writeError(w, 503, "GM rulings unavailable")
		return
	}
	var d game.SunburstOverlapDeclaration
	if !decodeRuling(w, r, &d) {
		return
	}
	if err := service.DeclareSunburstOverlap(r.Context(), campaign, user, d); err != nil {
		h.writeRulingError(w, err, "Sunburst scene not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ActionHandlers) DeclareFlamingSphere(w http.ResponseWriter, r *http.Request) {
	campaign, user, gm, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := gm.(interface {
		DeclareFlamingSphere(context.Context, uuid.UUID, uuid.UUID, game.FlamingSphereRuling) error
	})
	if !ok {
		writeError(w, 503, "GM rulings unavailable")
		return
	}
	var d game.FlamingSphereRuling
	if !decodeRuling(w, r, &d) {
		return
	}
	if err := service.DeclareFlamingSphere(r.Context(), campaign, user, d); err != nil {
		h.writeRulingError(w, err, "Flaming Sphere scene not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ActionHandlers) DeclareTinderboxFire(w http.ResponseWriter, r *http.Request) {
	campaign, user, gm, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := gm.(interface {
		DeclareTinderboxFire(context.Context, uuid.UUID, uuid.UUID, game.TinderboxFireRuling) error
	})
	if !ok {
		writeError(w, 503, "GM rulings unavailable")
		return
	}
	var d game.TinderboxFireRuling
	if !decodeRuling(w, r, &d) {
		return
	}
	if err := service.DeclareTinderboxFire(r.Context(), campaign, user, d); err != nil {
		h.writeRulingError(w, err, "Known fire scene not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ActionHandlers) DeclareBullseye(w http.ResponseWriter, r *http.Request) {
	campaign, user, gm, ok := h.rulingRequest(w, r)
	if !ok {
		return
	}
	service, ok := gm.(interface {
		DeclareBullseye(context.Context, uuid.UUID, uuid.UUID, game.BullseyeRuling) error
	})
	if !ok {
		writeError(w, 503, "GM rulings unavailable")
		return
	}
	var d game.BullseyeRuling
	if !decodeRuling(w, r, &d) {
		return
	}
	if err := service.DeclareBullseye(r.Context(), campaign, user, d); err != nil {
		h.writeRulingError(w, err, "Bullseye scene not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
