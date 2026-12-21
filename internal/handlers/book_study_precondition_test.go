package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestBookStudyPreconditionActivation(t *testing.T) {
	handler := &ActionHandlers{}
	tests := []struct {
		name string
		key  string
		want int
	}{
		{"empty", "", http.StatusServiceUnavailable},
		{"whitespace only", " \t\r\n\u00a0", http.StatusServiceUnavailable},
		{"nonblank", "test-only-key", http.StatusUnauthorized},
		{"nonblank with outer spaces", " test-only-key ", http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := chi.NewRouter()
			route := handler.BookStudyPrecondition(tt.key)
			router.Get("/campaigns/{id}/character/book-study-review", route)
			router.Post("/campaigns/{id}/character/book-study-review", route)
			path := "/campaigns/" + uuid.NewString() + "/character/book-study-review"
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
				if rec.Code != tt.want {
					t.Errorf("%s: got %d, want %d", method, rec.Code, tt.want)
				}
			}
		})
	}
}
