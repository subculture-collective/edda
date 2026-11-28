package llmaccess

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
)

// ServerProviders returns the server's provider for a flow, or nil when the
// server has none. *llm.Roster satisfies it.
type ServerProviders interface {
	Provider(flow llm.Flow) llm.Provider
}

// BuildFunc builds a provider from a user's saved provider and decrypted secret.
type BuildFunc func(provider, model string, secret []byte) (llm.Provider, error)

// Resolver picks the provider for each call from the user in its context.
type Resolver struct {
	owners Owners
	server ServerProviders
	store  *Store
	build  BuildFunc

	mu    sync.Mutex
	cache map[uuid.UUID]cachedProvider
}

type cachedProvider struct {
	version  string
	provider llm.Provider
}

const maxCachedProviders = 1024

// NewResolver returns a resolver. server serves owners only; store and build
// serve everyone else. A nil build uses BuildUserProvider.
func NewResolver(owners Owners, server ServerProviders, store *Store, build BuildFunc) *Resolver {
	if build == nil {
		build = BuildUserProvider
	}
	return &Resolver{owners: owners, server: server, store: store, build: build, cache: map[uuid.UUID]cachedProvider{}}
}

// Provider returns a provider for flow that resolves the account on every
// call. Code that holds it for the life of the process still reaches only the
// credentials of the user in each call's context.
func (r *Resolver) Provider(flow llm.Flow) llm.Provider {
	return &gate{resolver: r, flow: flow}
}

// IsOwner reports whether the context's user is an owner.
func (r *Resolver) IsOwner(ctx context.Context) bool {
	id, ok := auth.UserFromContext(ctx)
	return ok && r.owners.Contains(id)
}

// RequireOwner returns nil for an owner and llm.ErrProviderRequired for
// anyone else. It guards server-only services, such as embeddings, that have
// no per-user equivalent.
func (r *Resolver) RequireOwner(ctx context.Context) error {
	if r.IsOwner(ctx) {
		return nil
	}
	return fmt.Errorf("%w: this service runs only on the server owner's providers", llm.ErrProviderRequired)
}

// Resolve returns the provider the context's user may use for flow. It never
// returns a server provider for a non-owner: a missing user, a missing saved
// provider or an unreadable one fails closed.
func (r *Resolver) Resolve(ctx context.Context, flow llm.Flow) (llm.Provider, error) {
	userID, ok := auth.UserFromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("%w: no signed-in user for this model call", llm.ErrProviderRequired)
	}
	if r.owners.Contains(userID) {
		var p llm.Provider
		if r.server != nil {
			p = r.server.Provider(flow)
		}
		if p == nil {
			return nil, fmt.Errorf("%w: the server has no model provider configured", llm.ErrProviderRequired)
		}
		return p, nil
	}
	if r.store == nil {
		return nil, llm.ErrProviderRequired
	}
	rec, found, err := r.store.load(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !found {
		r.forget(userID)
		return nil, llm.ErrProviderRequired
	}
	r.mu.Lock()
	cached, hit := r.cache[userID]
	r.mu.Unlock()
	if hit && cached.version == rec.version() {
		return cached.provider, nil
	}
	secret, err := r.store.open(rec)
	if err != nil {
		return nil, fmt.Errorf("read your saved model provider: %w", err)
	}
	p, err := r.build(rec.Provider, rec.Model, secret)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	if len(r.cache) >= maxCachedProviders {
		clear(r.cache)
	}
	r.cache[userID] = cachedProvider{version: rec.version(), provider: p}
	r.mu.Unlock()
	return p, nil
}

// Available returns nil when the context's user has a provider to use.
func (r *Resolver) Available(ctx context.Context) error {
	userID, ok := auth.UserFromContext(ctx)
	if !ok {
		return llm.ErrProviderRequired
	}
	if r.owners.Contains(userID) {
		_, err := r.Resolve(ctx, llm.FlowDefault)
		return err
	}
	if r.store == nil {
		return llm.ErrProviderRequired
	}
	_, found, err := r.store.Get(ctx, userID)
	if err != nil {
		return err
	}
	if !found {
		return llm.ErrProviderRequired
	}
	return nil
}

func (r *Resolver) forget(userID uuid.UUID) {
	r.mu.Lock()
	delete(r.cache, userID)
	r.mu.Unlock()
}

type gate struct {
	resolver *Resolver
	flow     llm.Flow
}

func (g *gate) Complete(ctx context.Context, messages []llm.Message, tools []llm.Tool) (*llm.Response, error) {
	p, err := g.resolver.Resolve(ctx, g.flow)
	if err != nil {
		return nil, err
	}
	return p.Complete(ctx, messages, tools)
}

func (g *gate) Stream(ctx context.Context, messages []llm.Message, tools []llm.Tool) (<-chan llm.StreamChunk, error) {
	p, err := g.resolver.Resolve(ctx, g.flow)
	if err != nil {
		return nil, err
	}
	return p.Stream(ctx, messages, tools)
}

// User providers: the BYOK choices offered to accounts that are not owners.
const (
	ProviderClaude     = "claude"
	ProviderOpenRouter = "openrouter"
	ProviderOpenAI     = "openai"
)

// KeyProviders lists the providers a user can save with an API key, in the
// order a settings page shows them.
var KeyProviders = []string{ProviderClaude, ProviderOpenRouter, ProviderOpenAI}

// DefaultModels is the model used when a user saves a provider without one.
var DefaultModels = map[string]string{
	ProviderClaude:     "claude-sonnet-5-5",
	ProviderOpenRouter: "openai/gpt-4o-mini",
	ProviderOpenAI:     "gpt-4o-mini",
}

// BuildUserProvider builds a user's provider. It has no fallback provider: a
// failed call is never retried on anyone else's credentials.
func BuildUserProvider(provider, model string, secret []byte) (llm.Provider, error) {
	key := strings.TrimSpace(string(secret))
	if key == "" {
		return nil, errors.New("saved provider has an empty key; save it again")
	}
	if model == "" {
		model = DefaultModels[provider]
	}
	switch provider {
	case ProviderClaude:
		return llm.NewClaudeClient("", key, model), nil
	case ProviderOpenRouter:
		return llm.NewOpenRouterClient(key, model), nil
	case ProviderOpenAI:
		return llm.NewOpenAIClient(key, model), nil
	default:
		return nil, fmt.Errorf("saved provider %q is not supported; choose another in Settings", provider)
	}
}
