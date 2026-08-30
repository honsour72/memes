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
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	const schema = "player_auth_schema_test"
	t.Cleanup(func() {
		_, _ = db.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`)
		_ = db.Close()
	})
	if _, err := db.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`); err != nil {
		t.Fatalf("drop stale test schema: %v", err)
	}
	if _, err := db.Exec(`CREATE SCHEMA ` + schema); err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	if _, err := db.Exec(`SET search_path TO ` + schema + `, public`); err != nil {
		t.Fatalf("set search_path: %v", err)
	}

	if err := Apply(context.Background(), db, migrations.FS, nil); err != nil {
		t.Fatalf("apply baseline migration: %v", err)
	}
	type contentTag struct {
		slug                      string
		label                     string
		appliesTo                 string
		isFilterable              bool
		isSafeDefault             bool
		requiresExplicitSelection bool
		isActive                  bool
	}
	rows, err := db.Query(`
		SELECT slug, label, applies_to::text, is_filterable, is_safe_default,
		       requires_explicit_selection, is_active
		FROM tags
		WHERE slug IN ('cnb-tech', 'nsfw')
		ORDER BY slug
	`)
	if err != nil {
		t.Fatalf("load baseline content tags: %v", err)
	}
	var contentTags []contentTag
	for rows.Next() {
		var tag contentTag
		if err := rows.Scan(
			&tag.slug,
			&tag.label,
			&tag.appliesTo,
			&tag.isFilterable,
			&tag.isSafeDefault,
			&tag.requiresExplicitSelection,
			&tag.isActive,
		); err != nil {
			rows.Close()
			t.Fatalf("scan baseline content tag: %v", err)
		}
		contentTags = append(contentTags, tag)
	}
	if err := rows.Close(); err != nil {
		t.Fatalf("close baseline content tags: %v", err)
	}
	wantContentTags := []contentTag{
		{slug: "cnb-tech", label: "CNB Tech", appliesTo: "both", isFilterable: true, requiresExplicitSelection: true, isActive: true},
		{slug: "nsfw", label: "NSFW", appliesTo: "both", isFilterable: true, requiresExplicitSelection: true, isActive: true},
	}
	if len(contentTags) != len(wantContentTags) {
		t.Fatalf("baseline content tags: got %v, want %v", contentTags, wantContentTags)
	}
	for i := range wantContentTags {
		if contentTags[i] != wantContentTags[i] {
			t.Fatalf("baseline content tag %d: got %+v, want %+v", i, contentTags[i], wantContentTags[i])
		}
	}
	if _, err := db.Exec(`
		INSERT INTO tags (slug, label, is_filterable, requires_explicit_selection)
		VALUES ('hidden-explicit', 'Hidden explicit', FALSE, TRUE)
	`); err == nil {
		t.Fatal("baseline accepted an explicit-only tag hidden from match settings")
	}
	var memeActive, situationActive bool
	if err := db.QueryRow(`INSERT INTO memes (image_url) VALUES ('/draft.jpg') RETURNING is_active`).Scan(&memeActive); err != nil {
		t.Fatalf("insert draft meme: %v", err)
	}
	if err := db.QueryRow(`INSERT INTO situations (text) VALUES ('Draft situation') RETURNING is_active`).Scan(&situationActive); err != nil {
		t.Fatalf("insert draft situation: %v", err)
	}
	if memeActive || situationActive {
		t.Fatalf("baseline content defaults: meme=%t situation=%t, want both inactive", memeActive, situationActive)
	}

	checks := []struct {
		table      string
		column     string
		dataType   string
		isNullable string
	}{
		{table: "matches", column: "host_player_id", dataType: "uuid", isNullable: "YES"},
		{table: "players", column: "session_token_hash", dataType: "bytea", isNullable: "NO"},
		{table: "tags", column: "is_active", dataType: "boolean", isNullable: "NO"},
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

	rows, err = db.Query(`
		SELECT enumlabel
		FROM pg_enum
		JOIN pg_type ON pg_type.oid = pg_enum.enumtypid
		JOIN pg_namespace ON pg_namespace.oid = pg_type.typnamespace
		WHERE pg_namespace.nspname = $1 AND pg_type.typname = 'winner_selection_mode'
		ORDER BY enumsortorder
	`, schema)
	if err != nil {
		t.Fatalf("load winner modes: %v", err)
	}
	defer rows.Close()
	var winnerModes []string
	for rows.Next() {
		var mode string
		if err := rows.Scan(&mode); err != nil {
			t.Fatalf("scan winner mode: %v", err)
		}
		winnerModes = append(winnerModes, mode)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate winner modes: %v", err)
	}
	if len(winnerModes) != 2 || winnerModes[0] != "leader_only" || winnerModes[1] != "vote_only" {
		t.Fatalf("winner modes: got %v, want [leader_only vote_only]", winnerModes)
	}
}
