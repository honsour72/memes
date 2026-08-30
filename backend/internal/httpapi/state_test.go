package httpapi

import (
	"context"
	"database/sql"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"memes-backend/internal/store"
)

func TestBuildMatchStateShowsNamedSubmissionsWhileCollecting(t *testing.T) {
	state := buildMatchState(
		context.Background(),
		&store.Store{},
		&store.Match{ID: "match-1", Code: "ROOM", Status: "waiting_for_players", WinnerMode: "leader_only"},
		[]store.Player{
			{ID: "leader-1", DisplayName: "Leader", IsActive: true},
			{ID: "player-2", DisplayName: "Alice", IsActive: true},
		},
		&store.Round{ID: "round-1", RoundIndex: 1, LeaderPlayerID: "leader-1", Status: "waiting_for_submissions"},
		[]store.Submission{{
			ID: "submission-1", PlayerID: "player-2", PlayerName: "Alice",
			Meme: store.Meme{ID: "meme-1", Title: sql.NullString{String: "First", Valid: true}, ImageURL: "/first.jpg"},
		}},
		"",
	)

	if state.CurrentRound == nil || len(state.CurrentRound.Submissions) != 1 {
		t.Fatalf("public submissions = %#v, want one", state.CurrentRound)
	}
	got := state.CurrentRound.Submissions[0]
	if got.PlayerID != "player-2" || got.PlayerName != "Alice" || got.Meme.ID != "meme-1" {
		t.Fatalf("named submission = %#v", got)
	}
	if state.MyHand != nil {
		t.Fatalf("public state exposed hand: %#v", state.MyHand)
	}
}

func TestBuildMatchStateKeepsOtherPlayersHandsPrivate(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(`SELECT DISTINCT rs.meme_id`).
		WithArgs("match-1").
		WillReturnRows(sqlmock.NewRows([]string{"meme_id"}))
	mock.ExpectQuery(`SELECT id, title, image_url FROM memes WHERE id = \$1`).
		WithArgs("meme-own").
		WillReturnRows(sqlmock.NewRows([]string{"id", "title", "image_url"}).
			AddRow("meme-own", "Own", "/own.jpg"))

	state := buildMatchState(
		context.Background(),
		store.New(db),
		&store.Match{ID: "match-1", Code: "ROOM", Status: "waiting_for_players", WinnerMode: "leader_only"},
		[]store.Player{
			{ID: "leader-1", DisplayName: "Leader", IsActive: true},
			{ID: "player-2", DisplayName: "Alice", IsActive: true, CurrentHandMemeIDs: []string{"meme-own"}},
			{ID: "player-3", DisplayName: "Bob", IsActive: true, CurrentHandMemeIDs: []string{"meme-private"}},
		},
		&store.Round{ID: "round-1", RoundIndex: 1, LeaderPlayerID: "leader-1", Status: "waiting_for_submissions"},
		nil,
		"player-2",
	)

	if len(state.MyHand) != 1 || state.MyHand[0].ID != "meme-own" {
		t.Fatalf("myHand = %#v, want only authenticated player's meme", state.MyHand)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unexpected private-hand lookup: %v", err)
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
