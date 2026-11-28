package handlers

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
)

// RequireOwnership protects every campaign HTTP route, including WebSocket upgrades.
// Mount it after authentication on the campaign route group; engine calls from
// the local TUI do not pass through this HTTP authorization boundary.
func (h *CampaignHandlers) RequireOwnership(next http.Handler) http.Handler {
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
		// Chapter generation only reads committed player-visible history and writes
		// its own revisions. It is safe for either rules version. Other write
		// routes retain the legacy gameplay compatibility guard.
		chapterRequest := r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/journal/chapters")
		confirmationRequest := r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/action/confirm")
		// This exact endpoint only prepares the one documented sheet check. Its
		// handler has no execution path, so it remains available to SRD campaigns.
		textPreviewRequest := r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/character/action-preview")
		socketRequest := r.Method == http.MethodGet && strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
		// GM rulings write server-owned SRD facts; the engine refuses them for
		// legacy campaigns itself.
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		rulingRequest := (r.Method == http.MethodPut && len(parts) >= 4 && parts[len(parts)-4] == "locations" && parts[len(parts)-2] == "routes") ||
			(r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/character/fall")) ||
			(r.Method == http.MethodPost && len(parts) >= 4 && parts[len(parts)-4] == "campaigns" && parts[len(parts)-2] == "economy") ||
			(r.Method == http.MethodDelete && len(parts) >= 5 && parts[len(parts)-5] == "campaigns" && parts[len(parts)-3] == "economy" && parts[len(parts)-2] == "records") ||
			transportRuling(r.Method, parts)
		// The socket permits typed confirmations. Free-form turns still enforce
		// the legacy rule guard inside the shared engine gather stage.
		// A name has no rules effect, and either rules version may need one.
		renameRequest := r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/character/name")
		if !chapterRequest && !confirmationRequest && !textPreviewRequest && !renameRequest && !socketRequest && !rulingRequest && (r.Method != http.MethodGet && r.Method != http.MethodHead || strings.EqualFold(r.Header.Get("Upgrade"), "websocket")) {
			if err := domain.RequireLegacyRules(domain.RulesVersion(campaign.RulesVersion)); err != nil {
				writeError(w, http.StatusConflict, err.Error())
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// transportRuling matches the GM routes under /campaigns/{id}/transport/.
func transportRuling(method string, parts []string) bool {
	i := slices.Index(parts, "campaigns")
	if i < 0 || len(parts) < i+4 || parts[i+2] != "transport" {
		return false
	}
	rest := parts[i+3:]
	switch {
	case method == http.MethodPost && len(rest) == 1:
		return slices.Contains([]string{"animals", "drawn-vehicles", "vessels", "barding"}, rest[0])
	case method == http.MethodPost && len(rest) == 3:
		return rest[0] == "vessels" && (rest[2] == "berth" || rest[2] == "damage")
	}
	return method == http.MethodDelete && len(rest) == 2 && rest[0] == "records"
}
