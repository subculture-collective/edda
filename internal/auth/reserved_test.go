package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

type registerQuerier struct {
	AuthQuerier
	created []string
}

func (q *registerQuerier) CreateUserWithAuth(_ context.Context, arg CreateUserWithAuthParams) (UserWithAuth, error) {
	q.created = append(q.created, arg.Email)
	return UserWithAuth{ID: pgtype.UUID{Bytes: [16]byte{1}, Valid: true}, Name: arg.Name, Email: pgtype.Text{String: arg.Email, Valid: true}}, nil
}

func TestRegisterRefusesReservedOwnerEmails(t *testing.T) {
	q := &registerQuerier{}
	h := NewAuthHandlers(q, newMemRevocations(), "secret").WithReservedEmails([]string{"owner@example.test"})
	for _, email := range []string{"owner@example.test", "Owner@Example.TEST"} {
		rec := httptest.NewRecorder()
		h.Register(rec, httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(`{"name":"x","email":" `+email+`","password":"correct horse"}`)))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s: status = %d", email, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	h.Register(rec, httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(`{"name":"x","email":"player@example.test","password":"correct horse"}`)))
	if rec.Code >= 300 || len(q.created) != 1 {
		t.Fatalf("an unreserved email: status = %d, created = %q", rec.Code, q.created)
	}
}
