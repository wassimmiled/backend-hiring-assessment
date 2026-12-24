package postgres

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

//go:embed seed/seed.sql
var seedSQL string

// Migrate applies the schema migrations that have not been applied yet. Several instances can start at the same time: a session lock makes them take turns, and a migration that already ran is never replayed.
func (d *DAO) Migrate(ctx context.Context) error {
	migrations, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return fmt.Errorf("unable to read migrations: %w", err)
	}

	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return fmt.Errorf("unable to build migration locker: %w", err)
	}

	provider, err := goose.NewProvider(goose.DialectPostgres, d.db, migrations, goose.WithSessionLocker(locker))
	if err != nil {
		return fmt.Errorf("unable to build migration provider: %w", err)
	}

	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("unable to apply migrations: %w", err)
	}

	return nil
}

// Seed loads the sample ads when the table is empty. It is meant for local development and demos, never for production.
func (d *DAO) Seed(ctx context.Context) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("unable to begin seeding: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Serializes concurrent instances: the second one finds the table filled.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('ads:seed', 0))`); err != nil {
		return fmt.Errorf("unable to lock seeding: %w", err)
	}

	var count int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM ads`).Scan(&count); err != nil {
		return fmt.Errorf("unable to check existing ads: %w", err)
	}

	if count > 0 {
		return nil
	}

	if _, err := tx.ExecContext(ctx, seedSQL); err != nil {
		return fmt.Errorf("unable to load seed data: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("unable to commit seed data: %w", err)
	}

	return nil
}
