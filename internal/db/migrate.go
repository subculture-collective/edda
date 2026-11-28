package db

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"

	// Registers the "pgx" database/sql driver goose uses.
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

// Migrate applies every pending goose migration in migrations to the database
// at dsn and returns the versions it applied. A Postgres advisory lock keeps
// two starting servers from migrating at the same time; each migration runs in
// its own transaction, so a failure leaves earlier migrations applied and the
// failed one rolled back.
func Migrate(ctx context.Context, dsn string, migrations fs.FS) ([]int64, error) {
	conn, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database for migrations: %w", err)
	}
	defer conn.Close()

	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return nil, fmt.Errorf("create migration lock: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, migrations, goose.WithSessionLocker(locker))
	if err != nil {
		return nil, fmt.Errorf("load migrations: %w", err)
	}
	results, err := provider.Up(ctx)
	if err != nil {
		return nil, fmt.Errorf("apply migrations: %w", err)
	}
	applied := make([]int64, 0, len(results))
	for _, result := range results {
		applied = append(applied, result.Source.Version)
	}
	return applied, nil
}
