package store

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
)

func TestCreatePlayerConcurrentCapacity(t *testing.T) {
	db := openStoreIntegrationDB(t, "player_join_schema_test")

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
