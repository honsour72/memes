package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"memes-backend/internal/migrate"
	"memes-backend/migrations"
)

func TestCreatePlayerConcurrentCapacity(t *testing.T) {
	baseDSN := os.Getenv("TEST_DATABASE_URL")
	if baseDSN == "" {
		t.Skip("set TEST_DATABASE_URL to run the concurrent player join test")
	}

	adminDB, err := sql.Open("pgx", baseDSN)
	if err != nil {
		t.Fatalf("open admin database: %v", err)
	}
	defer adminDB.Close()

	const schema = "player_join_schema_test"
	if _, err := adminDB.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`); err != nil {
		t.Fatalf("drop stale test schema: %v", err)
	}
	if _, err := adminDB.Exec(`CREATE SCHEMA ` + schema); err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = adminDB.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`)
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

	hostHash := sha256.Sum256([]byte("host-token"))
	match, _, err := New(db).CreateMatchWithHost(context.Background(), CreateMatchParams{
		MaxPlayers:       2,
		CardHandSize:     6,
		WinnerMode:       "leader_only",
		SituationTagMode: "any",
	}, "Host", hostHash[:])
	if err != nil {
		t.Fatalf("create match with host: %v", err)
	}

	const contenders = 8
	start := make(chan struct{})
	joinErrors := make(chan error, contenders)
	var wg sync.WaitGroup
	var successes atomic.Int32
	for i := 0; i < contenders; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			<-start
			tokenHash := sha256.Sum256([]byte(fmt.Sprintf("player-token-%d", index)))
			if _, err := New(db).CreatePlayer(context.Background(), CreatePlayerParams{
				MatchID:          match.ID,
				DisplayName:      fmt.Sprintf("Player %d", index),
				SessionTokenHash: tokenHash[:],
			}); err == nil {
				successes.Add(1)
			} else {
				joinErrors <- err
			}
		}(i)
	}
	close(start)
	wg.Wait()
	close(joinErrors)

	if got := successes.Load(); got != 1 {
		t.Fatalf("successful joins: got %d, want exactly 1 remaining slot", got)
	}
	for err := range joinErrors {
		if !errors.Is(err, ErrMatchFull) {
			t.Fatalf("rejected concurrent join: got %v, want ErrMatchFull", err)
		}
	}
	count, err := New(db).CountPlayers(context.Background(), match.ID)
	if err != nil {
		t.Fatalf("count active players: %v", err)
	}
	if count != 2 {
		t.Fatalf("active players: got %d, want maxPlayers=2", count)
	}
}
