package llmaccess

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/logging"
)

// API serves /me/llm-provider: an account's own model provider.
type API struct {
	Resolver *Resolver
	Store    *Store
	Logger   *slog.Logger
}

// ProviderStatus is the GET and PUT response. It never contains a secret.
type ProviderStatus struct {
	// Owner accounts use the server's providers and cannot save their own.
	Owner bool `json:"owner"`
	// Ready is true when the account can make model calls now.
	Ready bool `json:"ready"`
	// CanSave is false when the server has no key to encrypt secrets with.
	CanSave   bool      `json:"can_save"`
	Providers []string  `json:"providers"`
	Saved     *Settings `json:"saved"`
}

// RequiredCode marks a response refused because the account has no provider.
const RequiredCode = "llm_provider_required"

// Routes registers the provider endpoints on an authenticated router.
func (a *API) Routes(r chi.Router) {
	r.Get("/me/llm-provider", a.get)
	r.Put("/me/llm-provider", a.put)
	r.Delete("/me/llm-provider", a.delete)
}

// RequireProvider refuses a request with 428 and a "connect a model
// provider" message when the account has no provider. It runs before handlers
// that need a model, so their usual errors are never shown for this case.
func (a *API) RequireProvider(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := a.Resolver.Available(r.Context()); err != nil {
			if errors.Is(err, llm.ErrProviderRequired) {
				WriteProviderRequired(w, err)
				return
			}
			a.logger().Error("check model provider", "error", logging.Redact(err.Error()))
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not check your model provider"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// WriteProviderRequired writes the 428 response for an account without a
// usable provider. err, which wraps llm.ErrProviderRequired, picks the message.
func WriteProviderRequired(w http.ResponseWriter, err error) {
	writeJSON(w, http.StatusPreconditionRequired, map[string]string{"error": llm.ProviderRequiredMessage(err), "code": RequiredCode})
}

func (a *API) logger() *slog.Logger {
	if a.Logger != nil {
		return a.Logger
	}
	return slog.Default()
}

func (a *API) status(r *http.Request) (ProviderStatus, error) {
	userID, ok := auth.UserFromContext(r.Context())
	if !ok {
		return ProviderStatus{}, errors.New("unauthenticated")
	}
	s := ProviderStatus{Owner: a.Resolver.IsOwner(r.Context()), CanSave: a.Store.CanStoreSecrets(), Providers: KeyProviders}
	if !s.Owner {
		saved, found, err := a.Store.Get(r.Context(), userID)
		if err != nil {
			return s, err
		}
		if found {
			s.Saved = &saved
		}
	}
	err := a.Resolver.Available(r.Context())
	if err != nil && !errors.Is(err, llm.ErrProviderRequired) {
		return s, err
	}
	s.Ready = err == nil
	return s, nil
}

func (a *API) get(w http.ResponseWriter, r *http.Request) {
	s, err := a.status(r)
	if err != nil {
		a.fail(w, "read model provider", err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

type saveRequest struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	APIKey   string `json:"api_key"`
}

var modelPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@-]{0,127}$`)

func (a *API) put(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if a.Resolver.IsOwner(r.Context()) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "owner accounts use the server's model providers"})
		return
	}
	if !a.Store.CanStoreSecrets() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "this server cannot store provider keys yet"})
		return
	}
	var req saveRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	req.Provider = strings.TrimSpace(req.Provider)
	req.Model = strings.TrimSpace(req.Model)
	req.APIKey = strings.TrimSpace(req.APIKey)
	if !slices.Contains(KeyProviders, req.Provider) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "provider must be one of " + strings.Join(KeyProviders, ", ")})
		return
	}
	if req.Model != "" && !modelPattern.MatchString(req.Model) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "model name is not valid"})
		return
	}
	if !validAPIKey(req.APIKey) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "api_key must be 8 to 1024 printable ASCII characters without spaces"})
		return
	}
	if req.Model == "" {
		req.Model = DefaultModels[req.Provider]
	}
	if _, err := a.Store.Save(r.Context(), userID, req.Provider, req.Model, []byte(req.APIKey), keyHint(req.APIKey)); err != nil {
		a.fail(w, "save model provider", err)
		return
	}
	a.get(w, r)
}

func (a *API) delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if _, err := a.Store.Delete(r.Context(), userID); err != nil {
		a.fail(w, "delete model provider", err)
		return
	}
	a.Resolver.forget(userID)
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) fail(w http.ResponseWriter, action string, err error) {
	a.logger().Error(action, "error", logging.Redact(err.Error()))
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not " + action})
}

func validAPIKey(key string) bool {
	if len(key) < 8 || len(key) > 1024 {
		return false
	}
	for _, r := range key {
		if r <= ' ' || r > '~' {
			return false
		}
	}
	return true
}

// keyHint keeps the last four characters of a long key, the only part of it
// any API returns.
func keyHint(key string) string {
	if len(key) < 12 {
		return ""
	}
	return key[len(key)-4:]
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
