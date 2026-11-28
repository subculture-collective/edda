//go:build integration

package server

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charmbracelet/log"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/bootstrap"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/llmaccess"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// Fake keys and secrets only.
const (
	accessKeyA = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="
	accessKeyB = "ICEiIyQlJicoKSorLC0uLzAxMjM0NTY3ODk6Ozw9Pj8="
	userAPIKey = "sk-ant-fake-integration-4242"
)

type recordingProvider struct {
	name  string
	mu    sync.Mutex
	calls int
}

func (p *recordingProvider) Complete(context.Context, []llm.Message, []llm.Tool) (*llm.Response, error) {
	p.mu.Lock()
	p.calls++
	p.mu.Unlock()
	return &llm.Response{Content: "What kind of world shall we build? (" + p.name + ")"}, nil
}

func (p *recordingProvider) Stream(ctx context.Context, m []llm.Message, tools []llm.Tool) (<-chan llm.StreamChunk, error) {
	resp, _ := p.Complete(ctx, m, tools)
	ch := make(chan llm.StreamChunk, 2)
	ch <- llm.StreamChunk{ContentDelta: resp.Content}
	ch <- llm.StreamChunk{Done: true}
	close(ch)
	return ch, nil
}

func (p *recordingProvider) Calls() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

type serverRoster struct{ p *recordingProvider }

func (s serverRoster) Provider(llm.Flow) llm.Provider    { return s.p }
func (s serverRoster) Skills(llm.Flow) *llm.SkillLibrary { return nil }

// startAccessDB starts a migrated PostgreSQL container for one test.
func startAccessDB(t *testing.T, ctx context.Context) *pgxpool.Pool {
	t.Helper()
	container, err := tcpostgres.Run(ctx, "docker.io/pgvector/pgvector:pg16", tcpostgres.WithDatabase("access"), tcpostgres.WithUsername("edda"), tcpostgres.WithPassword("fixture-only"), tcpostgres.BasicWaitStrategies())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		_ = container.Terminate(cleanupCtx)
	})
	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	migrationDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer migrationDB.Close()
	migrations, err := goose.NewProvider(goose.DialectPostgres, migrationDB, os.DirFS("../../migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// The production router with JWT accounts and real PostgreSQL: the owner
// reaches the server providers, another account reaches only its own key.
func TestIntegrationProviderAccessIsolatesOwnerCredentials(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	pool := startAccessDB(t, ctx)
	q := statedb.New(pool)

	bootstrapUser, err := q.CreateUser(ctx, "Player")
	if err != nil {
		t.Fatal(err)
	}
	newAccount := func(email string) uuid.UUID {
		row, err := q.CreateUserWithAuth(ctx, statedb.CreateUserWithAuthParams{Name: email, Email: pgtype.Text{String: email, Valid: true}, PasswordHash: pgtype.Text{String: "unused", Valid: true}})
		if err != nil {
			t.Fatal(err)
		}
		return uuid.UUID(row.ID.Bytes)
	}
	ownerID := newAccount("owner@example.test")
	otherID := newAccount("player@example.test")

	cfg := config.Config{LLM: config.LLMConfig{Provider: config.ProviderNone}, Server: config.ServerConfig{
		JWTSecret: "fixture-jwt-secret", AllowRegistration: true, OwnerEmails: []string{" Owner@Example.test", "unregistered@example.test"}, SecretKey: accessKeyA,
	}}
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	owners, err := llmaccess.ResolveOwners(ctx, cfg.Server, uuid.UUID(bootstrapUser.ID.Bytes), func(ctx context.Context, email string) ([]uuid.UUID, error) {
		rows, err := q.ListUserIDsByEmailFold(ctx, email)
		ids := make([]uuid.UUID, len(rows))
		for i, row := range rows {
			ids[i] = uuid.UUID(row.Bytes)
		}
		return ids, err
	}, logger)
	if err != nil {
		t.Fatal(err)
	}
	if !owners.Contains(ownerID) || owners.Contains(otherID) || owners.Contains(uuid.UUID(bootstrapUser.ID.Bytes)) || owners.Len() != 1 {
		t.Fatalf("owners resolved wrongly: owner=%v other=%v len=%d", owners.Contains(ownerID), owners.Contains(otherID), owners.Len())
	}
	keys, err := llmaccess.NewKeyring(cfg.Server.SecretKey, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := &recordingProvider{name: "server"}
	user := &recordingProvider{name: "user"}
	var builtWith []string
	var buildMu sync.Mutex
	store := llmaccess.NewStore(pool, keys)
	resolver := llmaccess.NewResolver(owners, serverRoster{server}, store, func(provider, model string, secret []byte) (llm.Provider, error) {
		buildMu.Lock()
		builtWith = append(builtWith, provider+"/"+model+"/"+string(secret))
		buildMu.Unlock()
		return user, nil
	})
	access := &llmaccess.API{Resolver: resolver, Store: store, Logger: logger}
	router := NewRouterWithAccess(log.New(io.Discard), nil, q, access, pool, uuid.UUID(bootstrapUser.ID.Bytes), cfg, nil)

	request := func(userID uuid.UUID, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if userID != uuid.Nil {
			token, err := auth.GenerateToken(userID, cfg.Server.JWTSecret, time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
		}
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	interview := "/api/v1/campaigns/start/campaign-interview"

	if rec := request(ownerID, http.MethodPost, interview, `{}`); rec.Code != http.StatusOK || server.Calls() != 1 {
		t.Fatalf("owner interview = %d %s; server calls = %d", rec.Code, rec.Body, server.Calls())
	}

	rec := request(otherID, http.MethodPost, interview, `{}`)
	if rec.Code != http.StatusPreconditionRequired || !strings.Contains(rec.Body.String(), "connect a model provider") {
		t.Fatalf("interview without a provider = %d %s", rec.Code, rec.Body)
	}
	if server.Calls() != 1 {
		t.Fatal("an account without a provider reached the server provider")
	}

	if rec := request(otherID, http.MethodPut, "/api/v1/me/llm-provider", `{"provider":"claude","model":"claude-test","api_key":"`+userAPIKey+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("save provider = %d %s", rec.Code, rec.Body)
	}
	if rec := request(otherID, http.MethodPost, interview, `{}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "(user)") {
		t.Fatalf("interview with a saved provider = %d %s", rec.Code, rec.Body)
	}
	if server.Calls() != 1 || user.Calls() != 1 {
		t.Fatalf("calls: server %d, user %d", server.Calls(), user.Calls())
	}
	if len(builtWith) != 1 || builtWith[0] != "claude/claude-test/"+userAPIKey {
		t.Fatalf("user provider built with %q", builtWith)
	}

	rec = request(otherID, http.MethodGet, "/api/v1/me/llm-provider", "")
	var status llmaccess.ProviderStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil || status.Saved == nil || status.Saved.KeyHint != "4242" || !status.Ready {
		t.Fatalf("status = %s (%v)", rec.Body, err)
	}
	var rawSecret []byte
	if err := pool.QueryRow(ctx, `SELECT secret FROM user_llm_providers WHERE user_id = $1`, otherID).Scan(&rawSecret); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"response": rec.Body.String(), "logs": logs.String(), "database": string(rawSecret)} {
		if strings.Contains(text, userAPIKey) || strings.Contains(text, "integration-4242") {
			t.Fatalf("the API key appears in the %s", name)
		}
	}

	// The owner's settings endpoint reports the server providers and refuses a key.
	if rec := request(ownerID, http.MethodPut, "/api/v1/me/llm-provider", `{"provider":"claude","api_key":"sk-fake-owner-0000"}`); rec.Code != http.StatusConflict {
		t.Fatalf("owner save = %d", rec.Code)
	}
	if rec := request(uuid.Nil, http.MethodGet, "/api/v1/me/llm-provider", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d", rec.Code)
	}
	if rec := request(uuid.Nil, http.MethodPost, "/api/v1/auth/register", `{"name":"x","email":"Unregistered@example.test","password":"fixture password"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("registering a reserved owner email = %d", rec.Code)
	}

	// Key rotation: rewrite under B, then a server holding only B reads it.
	rotated, err := llmaccess.NewKeyring(accessKeyB, []string{accessKeyA})
	if err != nil {
		t.Fatal(err)
	}
	rewritten, failed, err := llmaccess.NewStore(pool, rotated).Reencrypt(ctx)
	if err != nil || rewritten != 1 || failed != 0 {
		t.Fatalf("Reencrypt = %d, %d, %v", rewritten, failed, err)
	}
	onlyB, _ := llmaccess.NewKeyring(accessKeyB, nil)
	var gotSecret string
	afterRotation := llmaccess.NewResolver(owners, serverRoster{server}, llmaccess.NewStore(pool, onlyB), func(_, _ string, secret []byte) (llm.Provider, error) {
		gotSecret = string(secret)
		return user, nil
	})
	if _, err := afterRotation.Provider(llm.FlowGMTurn).Complete(auth.WithUser(ctx, otherID), nil, nil); err != nil || gotSecret != userAPIKey {
		t.Fatalf("after rotation: %v, secret matched = %v", err, gotSecret == userAPIKey)
	}

	if rec := request(otherID, http.MethodDelete, "/api/v1/me/llm-provider", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d", rec.Code)
	}
	if rec := request(otherID, http.MethodPost, interview, `{}`); rec.Code != http.StatusPreconditionRequired {
		t.Fatalf("interview after delete = %d", rec.Code)
	}
	if server.Calls() != 1 {
		t.Fatal("a deleted provider fell back to the server provider")
	}

	// Deleting an account deletes its saved provider.
	if _, err := store.Save(ctx, otherID, "openai", "m", []byte("sk-fake-cascade"), ""); err != nil {
		t.Fatal(err)
	}
	if err := q.DeleteUser(ctx, pgtype.UUID{Bytes: otherID, Valid: true}); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM user_llm_providers`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("rows left after deleting the account: %d (%v)", left, err)
	}
}

// An account registered with the bootstrap user's name must never become the
// bootstrap user, and so an owner, after a restart that reorders the rows.
func TestIntegrationBootstrapOwnerCannotBeTakenOver(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	pool := startAccessDB(t, ctx)
	q := statedb.New(pool)

	first, err := bootstrap.Run(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	bootstrapID := uuid.UUID(first.User.ID.Bytes)
	attacker, err := q.CreateUserWithAuth(ctx, statedb.CreateUserWithAuthParams{Name: bootstrap.DefaultUserName, Email: pgtype.Text{String: "attacker@example.test", Valid: true}, PasswordHash: pgtype.Text{String: "unused", Valid: true}})
	if err != nil {
		t.Fatal(err)
	}
	attackerID := uuid.UUID(attacker.ID.Bytes)
	// Updating the bootstrap row moves it behind the attacker's in heap order,
	// so an unordered name lookup returns the attacker's row.
	if _, err := pool.Exec(ctx, `UPDATE users SET updated_at = now() WHERE id = $1`, bootstrapID); err != nil {
		t.Fatal(err)
	}

	again, err := bootstrap.Run(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	if got := uuid.UUID(again.User.ID.Bytes); got != bootstrapID {
		t.Fatalf("bootstrap user after restart = %s, want %s (attacker %s)", got, bootstrapID, attackerID)
	}
	lookup := func(context.Context, string) ([]uuid.UUID, error) { return nil, nil }
	for _, jwt := range []string{"", "fixture-jwt-secret"} {
		owners, err := llmaccess.ResolveOwners(ctx, config.ServerConfig{JWTSecret: jwt}, uuid.UUID(again.User.ID.Bytes), lookup, slog.New(slog.NewTextHandler(io.Discard, nil)))
		if err != nil {
			t.Fatal(err)
		}
		if owners.Contains(attackerID) {
			t.Fatalf("jwt=%q: the account named %q became an owner", jwt, bootstrap.DefaultUserName)
		}
		if jwt != "" && owners.Contains(bootstrapID) {
			t.Fatal("with JWT auth on, the bootstrap user (which cannot sign in) is an owner")
		}
		if jwt == "" && !owners.Contains(bootstrapID) {
			t.Fatal("with JWT auth off, the bootstrap user is not an owner")
		}
	}
}
