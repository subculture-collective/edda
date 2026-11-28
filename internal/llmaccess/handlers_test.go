package llmaccess

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
)

func newAPI(t *testing.T, f *fixture, logs *bytes.Buffer) http.Handler {
	t.Helper()
	api := &API{Resolver: f.resolver, Store: f.store, Logger: slog.New(slog.NewTextHandler(logs, nil))}
	r := chi.NewRouter()
	api.Routes(r)
	r.With(api.RequireProvider).Post("/needs-model", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	return r
}

func do(t *testing.T, h http.Handler, user uuid.UUID, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if user != uuid.Nil {
		req = req.WithContext(auth.WithUser(context.Background(), user))
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestProviderAPISavesMasksAndDeletes(t *testing.T) {
	f := newFixture(t)
	var logs bytes.Buffer
	h := newAPI(t, f, &logs)
	const key = "sk-ant-fake-secret-9876"

	rec := do(t, h, f.other, http.MethodPost, "/needs-model", "")
	if rec.Code != http.StatusPreconditionRequired || !strings.Contains(rec.Body.String(), RequiredCode) {
		t.Fatalf("model route without a provider = %d %s", rec.Code, rec.Body)
	}

	rec = do(t, h, f.other, http.MethodPut, "/me/llm-provider", `{"provider":"claude","api_key":"`+key+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
	}
	var status ProviderStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if !status.Ready || status.Owner || status.Saved == nil || status.Saved.Provider != "claude" || status.Saved.Model != DefaultModels["claude"] || status.Saved.KeyHint != "9876" {
		t.Fatalf("PUT status = %+v", status)
	}

	rec = do(t, h, f.other, http.MethodGet, "/me/llm-provider", "")
	for _, body := range []string{rec.Body.String(), logs.String()} {
		if strings.Contains(body, key) || strings.Contains(body, "secret-98") {
			t.Fatalf("the key leaked: %s", body)
		}
	}

	if rec := do(t, h, f.other, http.MethodPost, "/needs-model", ""); rec.Code != http.StatusTeapot {
		t.Fatalf("model route with a provider = %d", rec.Code)
	}

	if rec := do(t, h, f.other, http.MethodDelete, "/me/llm-provider", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE = %d", rec.Code)
	}
	rec = do(t, h, f.other, http.MethodGet, "/me/llm-provider", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil || status.Saved != nil || status.Ready {
		t.Fatalf("after DELETE: %+v %v", status, err)
	}
}

func TestProviderAPIRejectsInvalidInput(t *testing.T) {
	f := newFixture(t)
	h := newAPI(t, f, &bytes.Buffer{})
	for name, body := range map[string]string{
		"owner bridge":  `{"provider":"claudecode","api_key":"sk-fake-12345"}`,
		"server ollama": `{"provider":"ollama","api_key":"sk-fake-12345"}`,
		"short key":     `{"provider":"claude","api_key":"short"}`,
		"spaced key":    `{"provider":"claude","api_key":"sk fake 12345"}`,
		"bad model":     `{"provider":"claude","model":"a b","api_key":"sk-fake-12345"}`,
		"not json":      `{`,
	} {
		if rec := do(t, h, f.other, http.MethodPut, "/me/llm-provider", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
}

func TestOwnersCannotSaveAProvider(t *testing.T) {
	f := newFixture(t)
	h := newAPI(t, f, &bytes.Buffer{})
	if rec := do(t, h, f.owner, http.MethodPut, "/me/llm-provider", `{"provider":"claude","api_key":"sk-fake-12345"}`); rec.Code != http.StatusConflict {
		t.Fatalf("owner PUT = %d", rec.Code)
	}
	rec := do(t, h, f.owner, http.MethodGet, "/me/llm-provider", "")
	var status ProviderStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil || !status.Owner || !status.Ready {
		t.Fatalf("owner status = %+v %v", status, err)
	}
}

func TestSavingNeedsAServerKey(t *testing.T) {
	f := newFixture(t)
	f.store.keys = nil
	h := newAPI(t, f, &bytes.Buffer{})
	if rec := do(t, h, f.other, http.MethodPut, "/me/llm-provider", `{"provider":"claude","api_key":"sk-fake-12345"}`); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("PUT without a server key = %d", rec.Code)
	}
	rec := do(t, h, f.other, http.MethodGet, "/me/llm-provider", "")
	var status ProviderStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil || status.CanSave {
		t.Fatalf("status = %+v %v", status, err)
	}
}

func TestKeyHintOnlyForLongKeys(t *testing.T) {
	if keyHint("sk-12345678") != "" {
		t.Fatal("a short key got a hint")
	}
	if keyHint("sk-ant-0123456789") != "6789" {
		t.Fatal("hint is not the last four characters")
	}
}

// A saved key the server can no longer decrypt (secret key missing or rotated
// away) is not ready: model routes answer 428 with a "save it again" message.
func TestUndecryptableKeyAsksTheUserToSaveItAgain(t *testing.T) {
	for name, keys := range map[string]func() *Keyring{
		"rotated": func() *Keyring { k, _ := NewKeyring(testKeyB, nil); return k },
		"missing": func() *Keyring { return nil },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			var logs bytes.Buffer
			h := newAPI(t, f, &logs)
			if _, err := f.store.Save(context.Background(), f.other, ProviderClaude, "", []byte("sk-ant-fake-rotated-0001"), "0001"); err != nil {
				t.Fatal(err)
			}
			f.store.keys = keys()

			if err := f.resolver.Available(auth.WithUser(context.Background(), f.other)); !errors.Is(err, llm.ErrProviderKeyUnreadable) || !errors.Is(err, llm.ErrProviderRequired) {
				t.Fatalf("Available = %v", err)
			}
			rec := do(t, h, f.other, http.MethodGet, "/me/llm-provider", "")
			var status ProviderStatus
			if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil || status.Ready || status.Saved == nil {
				t.Fatalf("status = %d %s (%v)", rec.Code, rec.Body, err)
			}
			rec = do(t, h, f.other, http.MethodPost, "/needs-model", "")
			if rec.Code != http.StatusPreconditionRequired || !strings.Contains(rec.Body.String(), "save your provider key again") || !strings.Contains(rec.Body.String(), RequiredCode) {
				t.Fatalf("needs-model = %d %s", rec.Code, rec.Body)
			}
			if _, err := call(auth.WithUser(context.Background(), f.other), f.resolver.Provider(llm.FlowGMTurn)); !errors.Is(err, llm.ErrProviderKeyUnreadable) {
				t.Fatalf("call = %v", err)
			}
			if f.server.Lookups() != 0 || strings.Contains(logs.String(), "rotated-0001") {
				t.Fatal("fell back to the server or logged the key")
			}
		})
	}
}
