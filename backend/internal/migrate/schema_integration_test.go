package migrate

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"memes-backend/migrations"
)

func TestBaselinePlayerSessionSchema(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run the baseline schema test")
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	const schema = "player_auth_schema_test"
	if _, err := db.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`); err != nil {
		t.Fatalf("drop stale test schema: %v", err)
	}
	if _, err := db.Exec(`CREATE SCHEMA ` + schema); err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`)
	})
	if _, err := db.Exec(`SET search_path TO ` + schema + `, public`); err != nil {
		t.Fatalf("set search_path: %v", err)
	}

	if err := Apply(context.Background(), db, migrations.FS, nil); err != nil {
		t.Fatalf("apply baseline migration: %v", err)
	}

	checks := []struct {
		table      string
		column     string
		dataType   string
		isNullable string
	}{
		{table: "matches", column: "host_player_id", dataType: "uuid", isNullable: "YES"},
		{table: "players", column: "session_token_hash", dataType: "bytea", isNullable: "NO"},
	}
	for _, check := range checks {
		var dataType, isNullable string
		err := db.QueryRow(`
			SELECT data_type, is_nullable
			FROM information_schema.columns
			WHERE table_schema = $1 AND table_name = $2 AND column_name = $3
		`, schema, check.table, check.column).Scan(&dataType, &isNullable)
		if err != nil {
			t.Fatalf("load %s.%s: %v", check.table, check.column, err)
		}
		if dataType != check.dataType || isNullable != check.isNullable {
			t.Fatalf(
				"%s.%s: got type=%s nullable=%s, want type=%s nullable=%s",
				check.table,
				check.column,
				dataType,
				isNullable,
				check.dataType,
				check.isNullable,
			)
		}
	}

	var hostConstraintExists bool
	if err := db.QueryRow(`
		SELECT EXISTS (
			SELECT 1
			FROM information_schema.table_constraints
			WHERE constraint_schema = $1
			  AND table_name = 'matches'
			  AND constraint_name = 'fk_matches_host_player'
			  AND constraint_type = 'FOREIGN KEY'
		)
	`, schema).Scan(&hostConstraintExists); err != nil {
		t.Fatalf("load host foreign key: %v", err)
	}
	if !hostConstraintExists {
		t.Fatal("matches.host_player_id foreign key is missing")
	}
}
