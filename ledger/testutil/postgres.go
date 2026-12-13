package testutil

import (
	"crypto/rand"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ledger/internal/repository/pg"
	"ledger/internal/service"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

func NewService(t *testing.T, migrationDir string) service.Service {
	t.Helper()
	repo := pg.New(NewPostgres(t, migrationDir))
	return service.New(repo, repo, repo)
}

func NewPostgres(t *testing.T, migrationDir string) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	config, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid TEST_DATABASE_URL")
	}
	migrations, err := filepath.Glob(filepath.Join(migrationDir, "*.sql"))
	if err != nil || len(migrations) == 0 {
		t.Fatalf("no migrations found in %q: %v", migrationDir, err)
	}

	admin := stdlib.OpenDB(*config)
	t.Cleanup(func() { _ = admin.Close() })
	schema := "ledger_test_" + strings.ToLower(rand.Text())
	if _, err := admin.ExecContext(t.Context(), "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	})

	config.RuntimeParams["search_path"] = schema
	config.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	migrator := stdlib.OpenDB(*config)
	defer migrator.Close()
	for _, path := range migrations {
		migration, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		up, _, _ := strings.Cut(string(migration), "-- +goose Down")
		if _, err := migrator.ExecContext(t.Context(), up); err != nil {
			t.Fatalf("apply %s to test schema: %v", path, err)
		}
	}

	config.DefaultQueryExecMode = pgx.QueryExecModeCacheStatement
	pool := stdlib.OpenDB(*config)
	t.Cleanup(func() { _ = pool.Close() })
	return pool
}
