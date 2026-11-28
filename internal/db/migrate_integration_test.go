//go:build integration

package db

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

func TestIntegrationMigrateAppliesPendingThenNothing(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	container, err := tcpostgres.Run(ctx, "docker.io/pgvector/pgvector:pg16",
		tcpostgres.WithDatabase("migrate"), tcpostgres.WithUsername("edda"), tcpostgres.WithPassword("edda"),
		tcpostgres.BasicWaitStrategies())
	if err != nil {
		t.Fatalf("start postgres: %v", err)
	}
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })
	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}

	migrations := os.DirFS(filepath.Join("..", "..", "migrations"))
	files, err := filepath.Glob(filepath.Join("..", "..", "migrations", "*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no migration files: %v", err)
	}

	applied, err := Migrate(ctx, dsn, migrations)
	if err != nil {
		t.Fatalf("first migrate: %v", err)
	}
	if len(applied) != len(files) {
		t.Fatalf("first migrate applied %d, want %d", len(applied), len(files))
	}

	again, err := Migrate(ctx, dsn, migrations)
	if err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	if len(again) != 0 {
		t.Fatalf("second migrate applied %v, want none", again)
	}
}
