package migrate

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"regexp"
	"testing"
	"testing/fstest"

	"github.com/DATA-DOG/go-sqlmock"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// fakeFS returns an in-memory FS with two SQL files plus a non-migration
// file that the runner must ignore.
func fakeFS() fstest.MapFS {
	return fstest.MapFS{
		"001_init.sql": &fstest.MapFile{Data: []byte("CREATE TABLE foo (id int);")},
		"002_seed.sql": &fstest.MapFile{Data: []byte("INSERT INTO foo VALUES (1);")},
		"README.md":    &fstest.MapFile{Data: []byte("not a migration")},
	}
}

// recordingApplier captures the filenames it's asked to apply and lets the
// test inject failures. It stands in for the real (pgx-backed) applier so
// orchestration can be tested without a live database.
type recordingApplier struct {
	calls []string
	fail  map[string]error
}

func (r *recordingApplier) apply(_ context.Context, _ *sql.DB, name string, _ []byte) error {
	r.calls = append(r.calls, name)
	if err, ok := r.fail[name]; ok {
		return err
	}
	return nil
}

func TestApply_FreshDatabase_AppliesAll(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`CREATE TABLE IF NOT EXISTS schema_migrations`)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`SELECT filename FROM schema_migrations`).
		WillReturnRows(sqlmock.NewRows([]string{"filename"}))

	app := &recordingApplier{}
	var applied []string
	err = applyWith(context.Background(), db, fakeFS(), app.apply, func(f string) {
		applied = append(applied, f)
	})
	if err != nil {
		t.Fatalf("applyWith: %v", err)
	}
	want := []string{"001_init.sql", "002_seed.sql"}
	if !equalStrings(applied, want) {
		t.Errorf("applied callback list: got %v, want %v", applied, want)
	}
	if !equalStrings(app.calls, want) {
		t.Errorf("applier call list: got %v, want %v", app.calls, want)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestApply_SkipsAlreadyApplied(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`CREATE TABLE IF NOT EXISTS schema_migrations`)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`SELECT filename FROM schema_migrations`).
		WillReturnRows(sqlmock.NewRows([]string{"filename"}).AddRow("001_init.sql"))

	app := &recordingApplier{}
	err = applyWith(context.Background(), db, fakeFS(), app.apply, nil)
	if err != nil {
		t.Fatalf("applyWith: %v", err)
	}
	if !equalStrings(app.calls, []string{"002_seed.sql"}) {
		t.Errorf("applier calls: got %v, want [002_seed.sql]", app.calls)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestApply_NoMigrationsFound(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`CREATE TABLE IF NOT EXISTS schema_migrations`)).
		WillReturnResult(sqlmock.NewResult(0, 0))

	if err := Apply(context.Background(), db, fstest.MapFS{}, nil); err == nil {
		t.Fatal("Apply: want error on empty FS")
	}
}

func TestApply_FailureStopsAtFile(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(`CREATE TABLE IF NOT EXISTS schema_migrations`)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`SELECT filename FROM schema_migrations`).
		WillReturnRows(sqlmock.NewRows([]string{"filename"}))

	app := &recordingApplier{fail: map[string]error{"001_init.sql": errors.New("boom")}}
	err := applyWith(context.Background(), db, fakeFS(), app.apply, nil)
	if err == nil {
		t.Fatal("applyWith: want error when applier fails")
	}
	if !equalStrings(app.calls, []string{"001_init.sql"}) {
		t.Errorf("expected to stop after first failure, got calls %v", app.calls)
	}
}

// TestApply_AgainstRealPostgres exercises the simple-protocol path that
// production uses. Skipped unless TEST_DATABASE_URL points at a live
// Postgres — local runs against the docker-compose db, CI can plug its own.
//
// The test idempotency check matters: if the runner double-applied a CREATE
// TYPE on second pass we'd get a "type already exists" error.
func TestApply_AgainstRealPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run this integration test")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Fatalf("ping: %v", err)
	}

	// Each test run gets its own schema so we don't fight whatever else is
	// in the DB. Drop on entry/exit; CASCADE clears any tables we made.
	const schema = "migrate_test"
	if _, err := db.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`); err != nil {
		t.Fatalf("drop schema: %v", err)
	}
	if _, err := db.Exec(`CREATE SCHEMA ` + schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`)
	})
	if _, err := db.Exec(`SET search_path TO ` + schema); err != nil {
		t.Fatalf("set search_path: %v", err)
	}

	migs := fstest.MapFS{
		"001_init.sql": &fstest.MapFile{Data: []byte(`
			CREATE TYPE color AS ENUM ('red', 'green');
			CREATE TABLE widgets (id int PRIMARY KEY, c color);
			INSERT INTO widgets (id, c) VALUES (1, 'red');
		`)},
		"002_more.sql": &fstest.MapFile{Data: []byte(`
			INSERT INTO widgets (id, c) VALUES (2, 'green');
		`)},
	}

	if err := Apply(context.Background(), db, migs, nil); err != nil {
		t.Fatalf("first apply: %v", err)
	}
	// Second run must be a no-op — none of the CREATE TYPE / CREATE TABLE
	// statements should execute again.
	if err := Apply(context.Background(), db, migs, nil); err != nil {
		t.Fatalf("second apply (should be no-op): %v", err)
	}

	var n int
	if err := db.QueryRow(`SELECT count(*) FROM widgets`).Scan(&n); err != nil {
		t.Fatalf("count widgets: %v", err)
	}
	if n != 2 {
		t.Errorf("widgets count: got %d, want 2 (each migration ran exactly once)", n)
	}

	var migCount int
	if err := db.QueryRow(`SELECT count(*) FROM schema_migrations WHERE filename IN ('001_init.sql', '002_more.sql')`).Scan(&migCount); err != nil {
		t.Fatalf("count migrations: %v", err)
	}
	if migCount != 2 {
		t.Errorf("schema_migrations rows: got %d, want 2", migCount)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
