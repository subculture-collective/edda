package handlers

import (
	"context"
	"net/http"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

type medicineHelperEngine interface {
	ListMedicineHelpers(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*game.MedicineHelperScene, error)
	DeclareMedicineHelper(context.Context, uuid.UUID, uuid.UUID, game.MedicineHelperDeclaration) (uuid.UUID, error)
}

func (h *ActionHandlers) medicineHelperRequest(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, medicineHelperEngine, bool) {
	c, owner, _, ok := h.rulingRequest(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, nil, false
	}
	g, ok := h.Engine.(medicineHelperEngine)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Medicine helper rulings unavailable")
	}
	w.Header().Set("Cache-Control", "no-store")
	return c, owner, g, ok
}

func (h *ActionHandlers) ListMedicineHelpers(w http.ResponseWriter, r *http.Request) {
	c, owner, g, ok := h.medicineHelperRequest(w, r)
	if !ok {
		return
	}
	actor, err := uuid.Parse(r.URL.Query().Get("actor_id"))
	if err != nil || actor == uuid.Nil {
		writeError(w, http.StatusBadRequest, "invalid actor")
		return
	}
	scene, err := g.ListMedicineHelpers(r.Context(), c, owner, actor)
	if err != nil {
		h.writeRulingError(w, err, "helper scene not found")
		return
	}
	writeJSON(w, http.StatusOK, scene)
}

func (h *ActionHandlers) DeclareMedicineHelper(w http.ResponseWriter, r *http.Request) {
	c, owner, g, ok := h.medicineHelperRequest(w, r)
	if !ok {
		return
	}
	var d game.MedicineHelperDeclaration
	if !decodeRuling(w, r, &d) {
		return
	}
	token, err := g.DeclareMedicineHelper(r.Context(), c, owner, d)
	if err != nil {
		h.writeRulingError(w, err, "helper scene not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]uuid.UUID{"token": token})
}
