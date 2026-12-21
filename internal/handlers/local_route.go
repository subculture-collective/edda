package handlers

import (
	"context"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"net/http"
)

type localRouteEngine interface {
	ReviewLocalRoute(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, string) (*game.LocalRouteReview, error)
	LocalRouteAvailability(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*game.LocalRouteAvailability, error)
	ConfirmLocalRoute(context.Context, uuid.UUID, uuid.UUID, game.LocalRouteIntent, bool) error
}

func (h *ActionHandlers) localRouteRequest(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, localRouteEngine, bool) {
	w.Header().Set("Cache-Control", "no-store")
	c, o, _, ok := h.rulingRequest(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, nil, false
	}
	e, ok := h.Engine.(localRouteEngine)
	if !ok {
		writeError(w, 503, "Local route unavailable")
	}
	return c, o, e, ok
}
func (h *ActionHandlers) ReviewLocalRoute(w http.ResponseWriter, r *http.Request) {
	c, o, e, ok := h.localRouteRequest(w, r)
	if !ok {
		return
	}
	actor, _ := uuid.Parse(r.URL.Query().Get("actor_id"))
	q, err := e.ReviewLocalRoute(r.Context(), c, o, actor, r.URL.Query().Get("name"))
	if err != nil {
		h.writeRulingError(w, err, "Named destination unavailable")
		return
	}
	writeJSON(w, 200, q)
}
func (h *ActionHandlers) LocalRouteAvailability(w http.ResponseWriter, r *http.Request) {
	c, o, e, ok := h.localRouteRequest(w, r)
	if !ok {
		return
	}
	actor, _ := uuid.Parse(r.URL.Query().Get("actor_id"))
	q, err := e.LocalRouteAvailability(r.Context(), c, o, actor)
	if err != nil {
		h.writeRulingError(w, err, "Local route unavailable")
		return
	}
	writeJSON(w, 200, q)
}
func (h *ActionHandlers) ConfirmLocalRoute(connect bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, o, e, ok := h.localRouteRequest(w, r)
		if !ok {
			return
		}
		var d game.LocalRouteIntent
		if !decodeRuling(w, r, &d) {
			return
		}
		if err := e.ConfirmLocalRoute(r.Context(), c, o, d, connect); err != nil {
			h.writeRulingError(w, err, "Named destination unavailable")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
