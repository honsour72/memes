// Package migrate applies SQL migrations from an embedded filesystem to a
// Postgres database, tracking applied filenames in `schema_migrations` so
// each one runs exactly once.
//
// The runner is intentionally minimal — it doesn't support down-migrations,
// checksum verification, or out-of-order detection. The party-game schema
// changes infrequently enough that those features would only add ceremony.
package migrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	pgxstdlib "github.com/jackc/pgx/v5/stdlib"
)

// Apply runs every *.sql file in `migs` (sorted alphabetically) that hasn't
// been recorded in `schema_migrations`. Each migration runs in its own
// transaction via the simple protocol; a failure aborts that file and
// surfaces the error without touching subsequent ones.
//
// `applied` is invoked once per migration that was actually executed (i.e.
// not skipped because it was already in the table). Pass nil to ignore.
func Apply(ctx context.Context, db *sql.DB, migs fs.FS, applied func(filename string)) error {
	return applyWith(ctx, db, migs, applyOne, applied)
}

// applyFn is the single-migration executor seam used by tests. The default
// production implementation is applyOne, which drops down to the raw pgx
// connection so multi-statement migration bodies work.
type applyFn func(ctx context.Context, db *sql.DB, name string, body []byte) error

func applyWith(ctx context.Context, db *sql.DB, migs fs.FS, apply applyFn, onApplied func(string)) error {
	if err := ensureSchemaMigrationsTable(ctx, db); err != nil {
		return fmt.Errorf("ensure schema_migrations: %w", err)
	}

	files, err := listSQLFiles(migs)
	if err != nil {
		return fmt.Errorf("list migrations: %w", err)
	}
	if len(files) == 0 {
		return errors.New("no *.sql migrations found in embedded filesystem")
	}

	done, err := loadAppliedSet(ctx, db)
	if err != nil {
		return fmt.Errorf("read applied set: %w", err)
	}

	for _, name := range files {
		if done[name] {
			continue
		}
		body, err := fs.ReadFile(migs, name)
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}
		if err := apply(ctx, db, name, body); err != nil {
			return fmt.Errorf("apply %s: %w", name, err)
		}
		if onApplied != nil {
			onApplied(name)
		}
	}
	return nil
}

func ensureSchemaMigrationsTable(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			filename    TEXT PRIMARY KEY,
			applied_at  TIMESTAMPTZ NOT NULL DEFAULT now()
		)
	`)
	return err
}

func listSQLFiles(migs fs.FS) ([]string, error) {
	entries, err := fs.ReadDir(migs, ".")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out, nil
}

func loadAppliedSet(ctx context.Context, db *sql.DB) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, `SELECT filename FROM schema_migrations`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	set := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		set[name] = true
	}
	return set, rows.Err()
}

func applyOne(ctx context.Context, db *sql.DB, name string, body []byte) error {
	// Migrations contain multiple statements per file (CREATE TABLE; CREATE
	// TYPE; INSERT; …). pgx's default extended/cached protocol on the
	// database/sql driver doesn't accept multi-statement strings — only the
	// first statement runs and the rest get reported as duplicates on
	// re-parse. Drop down to the raw pgx connection and use the simple
	// protocol for migration bodies, which Postgres treats as a multi-
	// statement script.
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	return conn.Raw(func(driverConn any) error {
		stdConn, ok := driverConn.(*pgxstdlib.Conn)
		if !ok {
			return fmt.Errorf("expected *pgx/stdlib.Conn, got %T", driverConn)
		}
		pgxConn := stdConn.Conn()
		return execMigrationOnPGX(ctx, pgxConn, name, body)
	})
}

func execMigrationOnPGX(ctx context.Context, conn *pgx.Conn, name string, body []byte) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, string(body), pgx.QueryExecModeSimpleProtocol); err != nil {
		return err
	}
	// Tracking row uses a parameter; simple protocol still substitutes
	// parameters into the SQL text, so it works the same.
	if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (filename) VALUES ($1)`, name); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
