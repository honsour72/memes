package httpapi

import (
	"context"
	"database/sql"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"memes-backend/internal/store"
)

func TestBuildMatchStateHidesSubmissionAuthorsDuringDecision(t *testing.T) {
	state := buildMatchState(
		context.Background(),
		&store.Store{},
		&store.Match{ID: "match-1", Code: "ROOM", Status: "waiting_for_players", WinnerMode: "leader_only"},
		[]store.Player{
			{ID: "leader-1", DisplayName: "Leader", IsActive: true},
			{ID: "player-2", DisplayName: "Alice", IsActive: true},
			{ID: "player-3", DisplayName: "Bob", IsActive: true},
		},
		&store.Round{ID: "round-1", LeaderPlayerID: "leader-1", Status: "waiting_for_decision"},
		[]store.Submission{
			{ID: "submission-1", PlayerID: "player-2", PlayerName: "Alice", Meme: store.Meme{ID: "meme-1", Title: sql.NullString{String: "First", Valid: true}, ImageURL: "/first.jpg"}},
			{ID: "submission-2", PlayerID: "player-3", PlayerName: "Bob", Meme: store.Meme{ID: "meme-2", ImageURL: "/second.jpg"}},
		},
		"",
	)

	if state.CurrentRound == nil || len(state.CurrentRound.Submissions) != 2 {
		t.Fatalf("decision submissions: got %+v, want two meme choices", state.CurrentRound)
	}
	for _, submission := range state.CurrentRound.Submissions {
		if submission.PlayerID != "" || submission.PlayerName != "" {
			t.Fatalf("submission %s leaked author id=%q name=%q", submission.ID, submission.PlayerID, submission.PlayerName)
		}
		if submission.Meme.ID == "" || submission.Meme.ImageURL == "" {
			t.Fatalf("submission %s hid the meme together with its author", submission.ID)
		}
	}
}

func TestBuildMatchStateStopsOfferingVoteAfterPlayerVoted(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(`SELECT EXISTS.*FROM round_votes`).
		WithArgs("round-1", "player-2").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery(`SELECT DISTINCT rs.meme_id`).
		WithArgs("match-1").
		WillReturnRows(sqlmock.NewRows([]string{"meme_id"}))

	state := buildMatchState(
		context.Background(),
		store.New(db),
		&store.Match{ID: "match-1", Code: "ROOM", Status: "waiting_for_players", WinnerMode: "vote_only"},
		[]store.Player{
			{ID: "leader-1", DisplayName: "Leader", IsActive: true},
			{ID: "player-2", DisplayName: "Alice", IsActive: true},
		},
		&store.Round{ID: "round-1", LeaderPlayerID: "leader-1", Status: "waiting_for_decision"},
		[]store.Submission{
			{ID: "submission-1", PlayerID: "player-2", PlayerName: "Alice", Meme: store.Meme{ID: "meme-1", ImageURL: "/first.jpg"}},
		},
		"player-2",
	)

	if state.CurrentRound == nil {
		t.Fatal("current round is missing")
	}
	if state.CurrentRound.CanVote {
		t.Fatal("player who already voted can still vote")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("vote state was not loaded: %v", err)
	}
}
