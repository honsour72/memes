package store

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"memes-backend/internal/migrate"
	"memes-backend/migrations"
)

func openStoreIntegrationDB(t *testing.T, schema string) *sql.DB {
	t.Helper()
	baseDSN := os.Getenv("TEST_DATABASE_URL")
	if baseDSN == "" {
		t.Skip("set TEST_DATABASE_URL to run store integration tests")
	}

	adminDB, err := sql.Open("pgx", baseDSN)
	if err != nil {
		t.Fatalf("open admin database: %v", err)
	}
	if _, err := adminDB.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`); err != nil {
		_ = adminDB.Close()
		t.Fatalf("drop stale test schema: %v", err)
	}
	if _, err := adminDB.Exec(`CREATE SCHEMA ` + schema); err != nil {
		_ = adminDB.Close()
		t.Fatalf("create test schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = adminDB.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`)
		_ = adminDB.Close()
	})

	schemaDSN, err := url.Parse(baseDSN)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	query := schemaDSN.Query()
	query.Set("search_path", schema+",public")
	schemaDSN.RawQuery = query.Encode()

	db, err := sql.Open("pgx", schemaDSN.String())
	if err != nil {
		t.Fatalf("open schema database: %v", err)
	}
	db.SetMaxOpenConns(12)
	db.SetMaxIdleConns(12)
	t.Cleanup(func() { _ = db.Close() })

	if err := migrate.Apply(context.Background(), db, migrations.FS, nil); err != nil {
		t.Fatalf("apply baseline migration: %v", err)
	}
	return db
}
