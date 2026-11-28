package llmaccess

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
)

// Fake keys and secrets only.
const (
	testKeyA = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="
	testKeyB = "ICEiIyQlJicoKSorLC0uLzAxMjM0NTY3ODk6Ozw9Pj8="
)

var allFlows = []llm.Flow{llm.FlowDefault, llm.FlowGMTurn, llm.FlowPostTurnState, llm.FlowChoiceFallback, llm.FlowSummary, llm.FlowWorldgen}

type countingProvider struct {
	name  string
	mu    sync.Mutex
	calls int
}

func (p *countingProvider) Complete(context.Context, []llm.Message, []llm.Tool) (*llm.Response, error) {
	p.mu.Lock()
	p.calls++
	p.mu.Unlock()
	return &llm.Response{Content: p.name}, nil
}

func (p *countingProvider) Stream(context.Context, []llm.Message, []llm.Tool) (<-chan llm.StreamChunk, error) {
	p.mu.Lock()
	p.calls++
	p.mu.Unlock()
	ch := make(chan llm.StreamChunk, 2)
	ch <- llm.StreamChunk{ContentDelta: p.name}
	ch <- llm.StreamChunk{Done: true}
	close(ch)
	return ch, nil
}

func (p *countingProvider) Calls() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

// fakeServer stands for the owner's roster: the subscription bridge, the
// server ChatGPT file and server API keys, with fallback. Lookups counts every
// time anyone asks it for a provider.
type fakeServer struct {
	mu       sync.Mutex
	lookups  int
	provider *countingProvider
	// skills are the libraries of the flows whose server provider has skills.
	skills map[llm.Flow]*llm.SkillLibrary
}

func (s *fakeServer) Provider(llm.Flow) llm.Provider {
	s.mu.Lock()
	s.lookups++
	s.mu.Unlock()
	if s.provider == nil {
		return nil
	}
	return s.provider
}

func (s *fakeServer) Skills(flow llm.Flow) *llm.SkillLibrary { return s.skills[flow] }

func (s *fakeServer) Lookups() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lookups
}

type builtProvider struct {
	provider, model string
	secret          []byte
}

type fixture struct {
	owner, other uuid.UUID
	server       *fakeServer
	db           *fakeDB
	store        *Store
	resolver     *Resolver
	mu           sync.Mutex
	built        []builtProvider
	user         *countingProvider
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	keys, err := NewKeyring(testKeyA, nil)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{owner: uuid.New(), other: uuid.New(), server: &fakeServer{provider: &countingProvider{name: "server"}}, db: newFakeDB(), user: &countingProvider{name: "user"}}
	f.store = NewStore(f.db, keys)
	f.resolver = NewResolver(NewOwners(f.owner), f.server, f.store, func(provider, model string, secret []byte) (llm.Provider, error) {
		f.mu.Lock()
		f.built = append(f.built, builtProvider{provider, model, append([]byte(nil), secret...)})
		f.mu.Unlock()
		return f.user, nil
	})
	return f
}

func (f *fixture) builds() []builtProvider {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]builtProvider(nil), f.built...)
}

func call(ctx context.Context, p llm.Provider) (string, error) {
	resp, err := p.Complete(ctx, []llm.Message{{Role: llm.RoleUser, Content: "hi"}}, nil)
	if err != nil {
		return "", err
	}
	return resp.Content, nil
}

func stream(ctx context.Context, p llm.Provider) (string, error) {
	ch, err := p.Stream(ctx, nil, nil)
	if err != nil {
		return "", err
	}
	var out string
	for chunk := range ch {
		out += chunk.ContentDelta
	}
	return out, nil
}

func TestOwnerUsesServerProvidersOnEveryFlow(t *testing.T) {
	f := newFixture(t)
	ctx := auth.WithUser(context.Background(), f.owner)
	for _, flow := range allFlows {
		if got, err := call(ctx, f.resolver.Provider(flow)); err != nil || got != "server" {
			t.Fatalf("%s: Complete = %q, %v; want server", flow, got, err)
		}
		if got, err := stream(ctx, f.resolver.Provider(flow)); err != nil || got != "server" {
			t.Fatalf("%s: Stream = %q, %v; want server", flow, got, err)
		}
	}
	if len(f.builds()) != 0 {
		t.Fatal("an owner call built a user provider")
	}
}

func TestNonOwnerNeverReachesServerProviders(t *testing.T) {
	f := newFixture(t)
	other := auth.WithUser(context.Background(), f.other)
	// Background work keeps the request's values but not its cancellation.
	detached := context.WithoutCancel(other)

	for _, ctx := range []context.Context{other, detached} {
		for _, flow := range allFlows {
			if _, err := call(ctx, f.resolver.Provider(flow)); !errors.Is(err, llm.ErrProviderRequired) {
				t.Fatalf("%s without a saved provider: err = %v, want ErrProviderRequired", flow, err)
			}
			if _, err := stream(ctx, f.resolver.Provider(flow)); !errors.Is(err, llm.ErrProviderRequired) {
				t.Fatalf("%s stream without a saved provider: err = %v", flow, err)
			}
		}
	}
	if err := f.resolver.Available(other); !errors.Is(err, llm.ErrProviderRequired) {
		t.Fatalf("Available = %v, want ErrProviderRequired", err)
	}

	if _, err := f.store.Save(context.Background(), f.other, ProviderClaude, "claude-test", []byte("sk-ant-fake-0001"), "0001"); err != nil {
		t.Fatal(err)
	}
	for _, ctx := range []context.Context{other, detached} {
		for _, flow := range allFlows {
			if got, err := call(ctx, f.resolver.Provider(flow)); err != nil || got != "user" {
				t.Fatalf("%s with a saved provider: %q, %v; want user", flow, got, err)
			}
			if got, err := stream(ctx, f.resolver.Provider(flow)); err != nil || got != "user" {
				t.Fatalf("%s stream with a saved provider: %q, %v", flow, got, err)
			}
		}
	}
	if err := f.resolver.Available(other); err != nil {
		t.Fatalf("Available with a saved provider = %v", err)
	}
	if f.server.Lookups() != 0 || f.server.provider.Calls() != 0 {
		t.Fatalf("non-owner calls touched the server providers: %d lookups, %d calls", f.server.Lookups(), f.server.provider.Calls())
	}
	builds := f.builds()
	if len(builds) != 1 || builds[0].provider != ProviderClaude || builds[0].model != "claude-test" || string(builds[0].secret) != "sk-ant-fake-0001" {
		t.Fatalf("builds = %+v, want one cached build from the saved key", builds)
	}
}

func TestCallsWithoutASignedInUserFailClosed(t *testing.T) {
	f := newFixture(t)
	for _, flow := range allFlows {
		if _, err := call(context.Background(), f.resolver.Provider(flow)); !errors.Is(err, llm.ErrProviderRequired) {
			t.Fatalf("%s: err = %v", flow, err)
		}
	}
	if f.server.Lookups() != 0 {
		t.Fatal("a call without a user reached the server providers")
	}
	if f.resolver.RequireOwner(context.Background()) == nil {
		t.Fatal("RequireOwner admitted a context without a user")
	}
}

func TestRequireOwnerAdmitsOwnersOnly(t *testing.T) {
	f := newFixture(t)
	if err := f.resolver.RequireOwner(auth.WithUser(context.Background(), f.owner)); err != nil {
		t.Fatalf("owner: %v", err)
	}
	if err := f.resolver.RequireOwner(auth.WithUser(context.Background(), f.other)); !errors.Is(err, llm.ErrProviderRequired) {
		t.Fatalf("non-owner: %v", err)
	}
}

func TestOwnerWithoutServerProviderFailsClosed(t *testing.T) {
	f := newFixture(t)
	f.server.provider = nil
	if _, err := call(auth.WithUser(context.Background(), f.owner), f.resolver.Provider(llm.FlowGMTurn)); !errors.Is(err, llm.ErrProviderRequired) {
		t.Fatalf("err = %v, want ErrProviderRequired", err)
	}
}

func TestResavedOrDeletedProviderIsNotServedFromCache(t *testing.T) {
	f := newFixture(t)
	ctx := auth.WithUser(context.Background(), f.other)
	if _, err := f.store.Save(ctx, f.other, ProviderOpenAI, "m", []byte("sk-fake-first"), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := call(ctx, f.resolver.Provider(llm.FlowGMTurn)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.Save(ctx, f.other, ProviderOpenAI, "m", []byte("sk-fake-second"), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := call(ctx, f.resolver.Provider(llm.FlowGMTurn)); err != nil {
		t.Fatal(err)
	}
	if b := f.builds(); len(b) != 2 || string(b[1].secret) != "sk-fake-second" {
		t.Fatalf("builds = %+v, want a rebuild with the new key", b)
	}
	if _, err := f.store.Delete(ctx, f.other); err != nil {
		t.Fatal(err)
	}
	if _, err := call(ctx, f.resolver.Provider(llm.FlowGMTurn)); !errors.Is(err, llm.ErrProviderRequired) {
		t.Fatalf("after delete: err = %v", err)
	}
}

func TestUnreadableSecretFailsClosed(t *testing.T) {
	f := newFixture(t)
	ctx := auth.WithUser(context.Background(), f.other)
	if _, err := f.store.Save(ctx, f.other, ProviderClaude, "", []byte("sk-ant-fake"), ""); err != nil {
		t.Fatal(err)
	}
	// A row copied to another user does not decrypt: the ciphertext is bound
	// to its user.
	third := uuid.New()
	f.db.mu.Lock()
	moved := f.db.rows[f.other]
	moved.userID = third
	f.db.rows[third] = moved
	f.db.mu.Unlock()
	if _, err := call(auth.WithUser(context.Background(), third), f.resolver.Provider(llm.FlowGMTurn)); err == nil {
		t.Fatal("a secret moved to another user decrypted")
	}

	// A server without the key that wrote the row cannot read it.
	otherKeys, _ := NewKeyring(testKeyB, nil)
	f.store.keys = otherKeys
	if _, err := call(ctx, f.resolver.Provider(llm.FlowGMTurn)); err == nil {
		t.Fatal("a secret decrypted under the wrong key")
	}
	if f.server.Lookups() != 0 {
		t.Fatal("a failed user provider fell back to the server providers")
	}
}

func TestSecretsAreEncryptedAtRest(t *testing.T) {
	f := newFixture(t)
	secret := []byte("sk-or-fake-plaintext-key")
	if _, err := f.store.Save(context.Background(), f.other, ProviderOpenRouter, "", secret, "-key"); err != nil {
		t.Fatal(err)
	}
	stored := f.db.rows[f.other]
	if bytes.Contains(stored.secret, secret) || bytes.Contains(stored.secret, []byte("plaintext")) {
		t.Fatal("the stored secret contains the plaintext key")
	}
	if stored.keyID != f.store.keys.CurrentID() {
		t.Fatalf("key id = %q", stored.keyID)
	}
}

func TestKeyringRotation(t *testing.T) {
	oldKeys, err := NewKeyring(testKeyA, nil)
	if err != nil {
		t.Fatal(err)
	}
	aad := []byte("row")
	id, ciphertext, err := oldKeys.Seal([]byte("secret"), aad)
	if err != nil {
		t.Fatal(err)
	}
	rotated, err := NewKeyring(testKeyB, []string{testKeyA})
	if err != nil {
		t.Fatal(err)
	}
	if rotated.CurrentID() == id {
		t.Fatal("the new current key has the old key's id")
	}
	if got, err := rotated.Open(id, ciphertext, aad); err != nil || string(got) != "secret" {
		t.Fatalf("previous key did not decrypt: %q, %v", got, err)
	}
	if _, err := rotated.Open(id, ciphertext, []byte("other row")); err == nil {
		t.Fatal("ciphertext opened with the wrong associated data")
	}
	dropped, _ := NewKeyring(testKeyB, nil)
	if _, err := dropped.Open(id, ciphertext, aad); err == nil {
		t.Fatal("ciphertext opened after its key was removed")
	}
	if k, err := NewKeyring("", nil); k != nil || err != nil {
		t.Fatalf("empty key = %v, %v; want nil keyring", k, err)
	}
	if _, err := NewKeyring("c2hvcnQ=", nil); err == nil {
		t.Fatal("a short key was accepted")
	}
}

func TestBuildUserProviderHasNoServerFallback(t *testing.T) {
	for _, name := range KeyProviders {
		p, err := BuildUserProvider(name, "", []byte("sk-fake-key"))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, ok := p.(*llm.FallbackProvider); ok {
			t.Fatalf("%s: a user provider has a fallback", name)
		}
	}
	if _, err := BuildUserProvider("claudecode", "", []byte("token")); err == nil {
		t.Fatal("the owner's subscription bridge was offered as a user provider")
	}
	if _, err := BuildUserProvider(ProviderClaude, "", []byte("  ")); err == nil {
		t.Fatal("an empty key built a provider")
	}
}

func TestContextTokenBudgetFollowsTheResolvedProvider(t *testing.T) {
	f := newFixture(t)
	if got := f.resolver.ContextTokenBudget(auth.WithUser(context.Background(), f.owner)); got != 0 {
		t.Fatalf("owner budget = %d, want 0 (the server model's)", got)
	}
	if got := f.resolver.ContextTokenBudget(context.Background()); got != 0 {
		t.Fatalf("no-user budget = %d", got)
	}
	other := auth.WithUser(context.Background(), f.other)
	if _, err := f.store.Save(other, f.other, ProviderOpenAI, "", []byte("sk-fake-budget"), ""); err != nil {
		t.Fatal(err)
	}
	if got := f.resolver.ContextTokenBudget(other); got != DefaultContextTokenBudgets[ProviderOpenAI] {
		t.Fatalf("BYOK budget = %d", got)
	}
	if got := f.resolver.WithUserContextTokenBudget(3000).ContextTokenBudget(other); got != 3000 {
		t.Fatalf("configured BYOK budget = %d", got)
	}
}
