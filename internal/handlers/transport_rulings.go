package handlers

import (
	"context"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// transportRulingEngine records the GM facts about owned animals, drawn
// vehicles and vessels. These routes are registered through CampaignRoutes.
type transportRulingEngine interface {
	DeclareTransport(context.Context, uuid.UUID, uuid.UUID, string, engine.TransportDeclaration) (*game.Transport, error)
	WithdrawTransport(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error
	SetVesselBerth(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, game.VesselBerth) (*game.Transport, error)
	DamageVessel(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, engine.VesselDamageDeclaration) (*engine.VesselDamageReceipt, error)
	DeclareBarding(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, string) (*engine.DeclaredBarding, error)
}

func (h *ActionHandlers) transportRulingRequest(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, transportRulingEngine, bool) {
	campaignID, user, _, ok := h.rulingRequest(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, nil, false
	}
	rulings, ok := h.Engine.(transportRulingEngine)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "GM rulings unavailable")
		return uuid.Nil, uuid.Nil, nil, false
	}
	return campaignID, user, rulings, true
}

func urlID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid "+name+" id")
		return uuid.Nil, false
	}
	return id, true
}

// DeclareTransport handles POST /campaigns/{id}/transport/animals,
// drawn-vehicles and vessels.
func (h *ActionHandlers) DeclareTransport(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		campaignID, user, rulings, ok := h.transportRulingRequest(w, r)
		var request engine.TransportDeclaration
		if !ok || !decodeRuling(w, r, &request) {
			return
		}
		transport, err := rulings.DeclareTransport(r.Context(), campaignID, user, kind, request)
		if err != nil {
			h.writeRulingError(w, err, "character not found")
			return
		}
		writeJSON(w, http.StatusOK, transport)
	}
}

// DeclareBarding handles POST /campaigns/{id}/transport/barding.
func (h *ActionHandlers) DeclareBarding(w http.ResponseWriter, r *http.Request) {
	campaignID, user, rulings, ok := h.transportRulingRequest(w, r)
	var request struct {
		ActorID uuid.UUID `json:"actor_id"`
		Armor   string    `json:"armor"`
	}
	if !ok || !decodeRuling(w, r, &request) {
		return
	}
	if request.ActorID == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "actor_id is required")
		return
	}
	barding, err := rulings.DeclareBarding(r.Context(), campaignID, user, request.ActorID, request.Armor)
	if err != nil {
		h.writeRulingError(w, err, "character not found")
		return
	}
	writeJSON(w, http.StatusOK, barding)
}

// SetVesselBerth handles POST /campaigns/{id}/transport/vessels/{vessel}/berth.
func (h *ActionHandlers) SetVesselBerth(w http.ResponseWriter, r *http.Request) {
	campaignID, user, rulings, ok := h.transportRulingRequest(w, r)
	if !ok {
		return
	}
	vesselID, ok := urlID(w, r, "vessel")
	var request struct {
		Berthed  *bool `json:"berthed"`
		Abundant bool  `json:"abundant"`
	}
	if !ok || !decodeRuling(w, r, &request) {
		return
	}
	if request.Berthed == nil {
		writeError(w, http.StatusUnprocessableEntity, "berthed is required")
		return
	}
	transport, err := rulings.SetVesselBerth(r.Context(), campaignID, user, vesselID, game.VesselBerth{Berthed: *request.Berthed, Abundant: request.Abundant})
	if err != nil {
		h.writeRulingError(w, err, "vessel not found")
		return
	}
	writeJSON(w, http.StatusOK, transport)
}

// DamageVessel handles POST /campaigns/{id}/transport/vessels/{vessel}/damage.
func (h *ActionHandlers) DamageVessel(w http.ResponseWriter, r *http.Request) {
	campaignID, user, rulings, ok := h.transportRulingRequest(w, r)
	if !ok {
		return
	}
	vesselID, ok := urlID(w, r, "vessel")
	var request engine.VesselDamageDeclaration
	if !ok || !decodeRuling(w, r, &request) {
		return
	}
	receipt, err := rulings.DamageVessel(r.Context(), campaignID, user, vesselID, request)
	if err != nil {
		h.writeRulingError(w, err, "vessel not found")
		return
	}
	writeJSON(w, http.StatusOK, receipt)
}

// WithdrawTransport handles DELETE /campaigns/{id}/transport/records/{record}.
func (h *ActionHandlers) WithdrawTransport(w http.ResponseWriter, r *http.Request) {
	campaignID, user, rulings, ok := h.transportRulingRequest(w, r)
	if !ok {
		return
	}
	recordID, ok := urlID(w, r, "record")
	if !ok {
		return
	}
	if err := rulings.WithdrawTransport(r.Context(), campaignID, user, recordID); err != nil {
		h.writeRulingError(w, err, "record not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// MagicItemGuide handles GET /campaigns/{id}/economy/magic-item-guide: the
// rarity value of one magic item, for the GM who sets its price. It reads only
// the catalogue and writes nothing.
func (h *ActionHandlers) MagicItemGuide(w http.ResponseWriter, r *http.Request) {
	values := r.URL.Query()
	guide, err := srd521.MagicGuide(values.Get("identity"), values.Get("base"))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, guide)
}
