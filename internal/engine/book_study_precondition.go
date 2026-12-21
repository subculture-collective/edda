package engine

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"time"

	"github.com/google/uuid"
)

// BookStudyPrecondition derives only a purpose-scoped opaque comparison tag.
// The caller must still use this review with DeclareReviewedBookCheck; the
// tag is not permission to write and never substitutes for its locked check.
func (r *BookStudyReview) BookStudyPrecondition(item uuid.UUID, key []byte) (tag string, choice int, replaces bool) {
	if r == nil || item == uuid.Nil || len(key) == 0 {
		return "", 0, false
	}
	for i, book := range r.books {
		if book.item != item {
			continue
		}
		mac := hmac.New(sha256.New, key)
		_, _ = io.WriteString(mac, "edda/book-study-review/v1\x00")
		for _, field := range []uuid.UUID{r.owner, r.campaign, r.actor, book.item, book.purchase, r.prior} {
			_, _ = mac.Write(field[:])
		}
		_, _ = io.WriteString(mac, r.updated.UTC().Format(time.RFC3339Nano))
		_, _ = io.WriteString(mac, "\x00"+book.name)
		return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), i + 1, r.prior != uuid.Nil
	}
	return "", 0, false
}
