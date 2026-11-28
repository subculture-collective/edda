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
// server has none, and the skills that provider has. *llm.Roster satisfies it.
type ServerProviders interface {
	Provider(flow llm.Flow) llm.Provider
	// Skills returns the skills of the flow's server provider, or nil.
	Skills(flow llm.Flow) *llm.SkillLibrary
}

// BuildFunc builds a provider from a user's saved provider and decrypted secret.
type BuildFunc func(provider, model string, secret []byte) (llm.Provider, error)

// Resolver picks the provider for each call from the user in its context.
type Resolver struct {
	owners Owners
	server ServerProviders
	store  *Store
	build  BuildFunc

	// userBudget, when above zero, replaces DefaultContextTokenBudgets.
	userBudget int

	mu    sync.Mutex
	cache map[uuid.UUID]*cachedProvider
}

type cachedProvider struct {
	version  string
	provider llm.Provider
	// skilled is provider with the skill tools, made on the first call of a
	// flow that has them. It keeps the account's skill exchanges between calls,
	// so it belongs to this account only. Guarded by Resolver.mu.
	skilled llm.Provider
}

const maxCachedProviders = 1024

// NewResolver returns a resolver. server serves owners only; store and build
// serve everyone else. A nil build uses BuildUserProvider.
func NewResolver(owners Owners, server ServerProviders, store *Store, build BuildFunc) *Resolver {
	if build == nil {
		build = BuildUserProvider
	}
	return &Resolver{owners: owners, server: server, store: store, build: build, cache: map[uuid.UUID]*cachedProvider{}}
}

// WithUserContextTokenBudget makes budget the context token budget for every
// request on a user's saved provider; zero or less keeps the per-provider
// defaults.
func (r *Resolver) WithUserContextTokenBudget(budget int) *Resolver {
	r.userBudget = budget
	return r
}

// ContextTokenBudget returns the context token budget for the context's
// request: zero for an owner or a request without a user, which keeps the
// server model's budget, and the saved provider's budget for anyone else, so
// another account never gets the server model's budget.
func (r *Resolver) ContextTokenBudget(ctx context.Context) int {
	userID, ok := auth.UserFromContext(ctx)
	if !ok || r.owners.Contains(userID) {
		return 0
	}
	if r.userBudget > 0 {
		return r.userBudget
	}
	if r.store == nil {
		return fallbackContextTokenBudget
	}
	saved, found, err := r.store.Get(ctx, userID)
	if err == nil && found && DefaultContextTokenBudgets[saved.Provider] > 0 {
		return DefaultContextTokenBudgets[saved.Provider]
	}
	return fallbackContextTokenBudget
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
// provider or an unreadable one fails closed. A user's own provider gets the
// same skills as the flow's server provider.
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
		return r.forFlow(cached, flow), nil
	}
	secret, err := r.store.open(rec)
	if err != nil {
		r.forget(userID)
		return nil, fmt.Errorf("%w (%v)", llm.ErrProviderKeyUnreadable, err)
	}
	p, err := r.build(rec.Provider, rec.Model, secret)
	if err != nil {
		return nil, err
	}
	cached = &cachedProvider{version: rec.version(), provider: p}
	r.mu.Lock()
	if len(r.cache) >= maxCachedProviders {
		clear(r.cache)
	}
	r.cache[userID] = cached
	r.mu.Unlock()
	return r.forFlow(cached, flow), nil
}

// forFlow returns the account's provider for flow: with the skill tools when
// the flow's server provider has them.
func (r *Resolver) forFlow(cached *cachedProvider, flow llm.Flow) llm.Provider {
	var lib *llm.SkillLibrary
	if r.server != nil {
		lib = r.server.Skills(flow)
	}
	if lib == nil {
		return cached.provider
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if cached.skilled == nil {
		cached.skilled = llm.NewSkillProvider(cached.provider, lib)
	}
	return cached.skilled
}

// Available returns nil when the context's user has a provider to use. For a
// saved provider it checks that the key still decrypts, so a key written
// under a secret key the server no longer holds reports
// llm.ErrProviderKeyUnreadable instead of "ready".
func (r *Resolver) Available(ctx context.Context) error {
	_, err := r.Resolve(ctx, llm.FlowDefault)
	return err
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

// DefaultContextTokenBudgets is the context token budget for requests on a
// user's saved provider, by provider. It is deliberately conservative: the
// user pays for every token, and the server model's budget may be far larger.
var DefaultContextTokenBudgets = map[string]int{
	ProviderClaude:     8000,
	ProviderOpenRouter: 8000,
	ProviderOpenAI:     8000,
}

// fallbackContextTokenBudget applies to a user's request whose provider has no
// entry in DefaultContextTokenBudgets or could not be read.
const fallbackContextTokenBudget = 8000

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
