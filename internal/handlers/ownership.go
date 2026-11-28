package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
)

// requireOwnership protects every campaign HTTP route, including WebSocket
// upgrades, and applies each route's write rule.
func (h *CampaignHandlers) requireOwnership(routes *CampaignRoutes) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, ok := auth.UserFromContext(r.Context())
			if !ok {
				writeError(w, http.StatusUnauthorized, "authentication required")
				return
			}
			campaignID, err := campaignIDFromURL(r)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid campaign id")
				return
			}
			campaign, err := h.Queries.GetCampaignByID(r.Context(), db.ToPgUUID(campaignID))
			if errors.Is(err, pgx.ErrNoRows) || (err == nil && (!campaign.CreatedBy.Valid || db.FromPgUUID(campaign.CreatedBy) != userID)) {
				writeError(w, http.StatusNotFound, "campaign not found")
				return
			}
			if err != nil {
				h.Logger.Error("authorize campaign", "campaign_id", campaignID, "error", err)
				writeError(w, http.StatusInternalServerError, "failed to authorize campaign")
				return
			}
			// Every GET passes, including the WebSocket upgrade: the socket permits
			// typed confirmations, and free-form turns still enforce the legacy rule
			// guard inside the shared engine gather stage. HEAD passes unless it asks
			// to upgrade. Everything else needs its route's rule.
			read := r.Method == http.MethodGet ||
				(r.Method == http.MethodHead && !strings.EqualFold(r.Header.Get("Upgrade"), "websocket"))
			if !read && routes.requestRule(r) != AnyRulesWrite {
				if err := domain.RequireLegacyRules(domain.RulesVersion(campaign.RulesVersion)); err != nil {
					writeError(w, http.StatusConflict, err.Error())
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}
