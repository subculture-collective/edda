package handlers

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"io"
	"net/http"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

type reviewedBookEngine interface {
	ReadBookStudyReview(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*engine.BookStudyReview, error)
	DeclareReviewedBookCheck(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, *engine.BookStudyReview, int, srd521.BookStudy) error
}

// BookStudyPrecondition is mounted behind authenticated campaign ownership.
// A blank signing key means the server is not in signed-auth mode and this
// feature fails closed rather than accepting the default development user.
func (h *ActionHandlers) BookStudyPrecondition(jwtKey string) http.HandlerFunc {
	var key []byte
	if strings.TrimSpace(jwtKey) != "" {
		// Keep only a dedicated in-process subkey in the handler closure.
		mac := hmac.New(sha256.New, []byte(jwtKey))
		_, _ = io.WriteString(mac, "edda/server/book-study-review-key/v1")
		key = mac.Sum(nil)
	}
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if len(key) == 0 {
			writeError(w, http.StatusServiceUnavailable, "Book Study review unavailable")
			return
		}
		campaign, user, _, ok := h.rulingRequest(w, r)
		if !ok {
			return
		}
		native, ok := h.Engine.(reviewedBookEngine)
		if !ok {
			writeError(w, http.StatusServiceUnavailable, "Book Study review unavailable")
			return
		}

		var body struct {
			game.BookRuling
			Precondition string `json:"precondition"`
		}
		switch r.Method {
		case http.MethodGet:
			body.Actor, _ = uuid.Parse(r.URL.Query().Get("actor_id"))
			body.Item, _ = uuid.Parse(r.URL.Query().Get("item_id"))
		case http.MethodPost:
			if !decodeRuling(w, r, &body) {
				return
			}
			if len(body.Precondition) != 43 {
				writeError(w, http.StatusUnprocessableEntity, "An exact Book Study review is required")
				return
			}
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if body.Actor == uuid.Nil || body.Item == uuid.Nil {
			writeError(w, http.StatusUnprocessableEntity, "actor_id and item_id are required")
			return
		}

		review, err := native.ReadBookStudyReview(r.Context(), campaign, user, body.Actor)
		if err != nil {
			h.writeRulingError(w, err, "Book not found")
			return
		}
		tag, choice, replaces := review.BookStudyPrecondition(body.Item, key)
		if r.Method == http.MethodGet {
			if choice == 0 {
				writeError(w, http.StatusNotFound, "Book not found")
				return
			}
			writeJSON(w, http.StatusOK, struct {
				Precondition string `json:"precondition"`
				Replaces     bool   `json:"replaces"`
			}{Precondition: tag, Replaces: replaces})
			return
		}

		// Always use the matching native snapshot for the locked write.
		if choice == 0 || !hmac.Equal([]byte(tag), []byte(body.Precondition)) {
			writeError(w, http.StatusConflict, "The Book Study review changed. Review it again.")
			return
		}
		if err := native.DeclareReviewedBookCheck(r.Context(), campaign, user, body.Actor, review, choice, body.BookStudy); err != nil {
			h.writeRulingError(w, err, "Book not found")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
