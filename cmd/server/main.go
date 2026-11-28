package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"git.subcult.tv/subculture-collective/edda/internal/bootstrap"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/llmaccess"
	"git.subcult.tv/subculture-collective/edda/internal/logging"
	"git.subcult.tv/subculture-collective/edda/internal/saves"
	serverroutes "git.subcult.tv/subculture-collective/edda/internal/server"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	configPath, err := parseConfigPath(args, os.Getenv("EDDA_CONFIG"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "parse flags: %v\n", err)
		return 2
	}

	logResult, err := logging.Setup(logging.DefaultFile, slog.LevelDebug)
	if err != nil {
		fmt.Fprintf(os.Stderr, "init logging: %v\n", err)
		return 1
	}
	defer logResult.Cleanup()

	charm := logging.NewCharmLogger(logResult.BridgeWriter)
	charm.SetDefault() // without a prefix: each package adds its own
	logger := charm.WithPrefix("server")

	cfg, err := config.Load(configPath)
	if err != nil {
		logger.Error("load config", "error", err)
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.DB.AutoMigrate {
		applied, err := db.Migrate(ctx, cfg.DB.URL, os.DirFS(cfg.DB.MigrationsDir))
		if err != nil {
			logger.Error("migrate database", "error", err)
			return 1
		}
		logger.Info("database migrations applied", "count", len(applied), "versions", applied)
	}

	pool, err := pgxpool.New(ctx, cfg.DB.URL)
	if err != nil {
		logger.Error("open database", "error", err)
		return 1
	}
	defer pool.Close()

	queries := statedb.New(pool)

	bootResult, err := bootstrap.Run(ctx, queries)
	if err != nil {
		logger.Error("bootstrap", "error", err)
		return 1
	}
	defaultUserID := bootResult.User.ID.Bytes

	roster, err := llm.NewRoster(cfg)
	if err != nil {
		logger.Error("create llm roster", "error", err)
		return 1
	}
	access, err := newProviderAccess(ctx, cfg, pool, queries, defaultUserID, roster)
	if err != nil {
		logger.Error("configure model provider access", "error", err)
		return 1
	}

	saveStore := saves.NewStore(pool)

	gameEngine, err := newAPIEngine(ctx, pool, cfg, roster, access.Resolver, saveStore)
	if err != nil {
		logger.Error("create engine", "error", err)
		return 1
	}
	router := serverroutes.NewRouterWithAccess(logger, gameEngine, queries, access, pool, defaultUserID, cfg, saveStore)

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	server := &http.Server{
		Addr:              addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- server.ListenAndServe()
	}()

	logStartup(logger, addr, cfg)

	select {
	case err := <-serverErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "error", err)
			return 1
		}
	case <-ctx.Done():
		logger.Info("shutdown signal received")

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful shutdown failed", "error", err)
			return 1
		}

		if err := <-serverErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed during shutdown", "error", err)
			return 1
		}
	}

	logger.Info("server shutdown complete")
	return 0
}

// newProviderAccess builds the per-account provider resolver: owners use
// roster, everyone else their own saved provider.
func newProviderAccess(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, queries *statedb.Queries, bootstrapUser uuid.UUID, roster *llm.Roster) (*llmaccess.API, error) {
	logger := slog.Default().WithGroup("llmaccess")
	owners, err := llmaccess.ResolveOwners(ctx, cfg.Server, bootstrapUser, ownerEmailLookup(queries), logger)
	if err != nil {
		return nil, fmt.Errorf("resolve owners: %w", err)
	}
	keys, err := llmaccess.NewKeyring(cfg.Server.SecretKey, cfg.Server.PreviousSecretKeys)
	if err != nil {
		return nil, err
	}
	store := llmaccess.NewStore(pool, keys)
	if keys == nil {
		logger.Warn("server.secretkey is not set: accounts other than the owners cannot save a model provider")
	} else if rewritten, failed, err := store.Reencrypt(ctx); err != nil {
		return nil, fmt.Errorf("re-encrypt saved provider keys: %w", err)
	} else if rewritten > 0 || failed > 0 {
		logger.Info("re-encrypted saved provider keys with the current server key", "rewritten", rewritten, "unreadable", failed)
	}
	logger.Info("model provider access configured", "owners", owners.Len(), "server_provider", cfg.LLM.Provider)
	return &llmaccess.API{Resolver: llmaccess.NewResolver(owners, roster, store, nil).WithUserContextTokenBudget(cfg.Server.UserContextTokenBudget), Store: store, Logger: logger}, nil
}

// ownerEmailLookup matches owner emails to accounts, ignoring letter case.
func ownerEmailLookup(queries *statedb.Queries) llmaccess.EmailLookup {
	return func(ctx context.Context, email string) ([]uuid.UUID, error) {
		rows, err := queries.ListUserIDsByEmailFold(ctx, email)
		ids := make([]uuid.UUID, len(rows))
		for i, row := range rows {
			ids[i] = uuid.UUID(row.Bytes)
		}
		return ids, err
	}
}

func logStartup(logger logging.Logger, addr string, cfg config.Config) {
	logger.Info("starting HTTP server", "addr", addr, "provider", cfg.LLM.Provider)
}

func parseConfigPath(args []string, defaultPath string) (string, error) {
	fs := flag.NewFlagSet("server", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	configPath := defaultPath
	fs.StringVar(&configPath, "config", configPath, "Path to config file")

	if err := fs.Parse(args); err != nil {
		return "", err
	}
	return configPath, nil
}
