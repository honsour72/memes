package game

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"memes-backend/internal/metrics"
	"memes-backend/internal/store"
)

func TestNewEngine(t *testing.T) {
	e := NewEngine(nil, nil)
	if e == nil {
		t.Fatal("NewEngine: want non-nil")
	}
}

func TestNewEngine_WithStore(t *testing.T) {
	s := store.New(nil)
	reg := metrics.NewRegistry()
	e := NewEngine(s, reg)
	if e == nil || e.Store != s {
		t.Error("NewEngine: want store set")
	}
	if e.Metrics != reg {
		t.Error("NewEngine: want metrics set")
	}
}

func TestStartMatchNoSituationDoesNotMarkMatchInProgress(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	engine := NewEngine(store.New(db), nil)

	mock.ExpectQuery(`SELECT id, code, status, game_started_at, host_player_id, max_players, card_hand_size, situation_limit, time_limit_seconds, winner_mode, allowed_tag_ids, meme_tag_ids, situation_tag_ids, situation_tag_mode, created_at, round_time_limit_seconds\s+FROM matches WHERE id = \$1`).
		WithArgs("match-1").
		WillReturnRows(matchRows("match-1", "{}"))
	mock.ExpectQuery(`SELECT id, match_id, display_name, join_order, score, is_active, COALESCE\(current_hand_meme_ids, '\{\}'\), created_at\s+FROM players WHERE match_id = \$1 ORDER BY join_order`).
		WithArgs("match-1").
		WillReturnRows(playerRows("match-1"))
	mock.ExpectQuery(`SELECT situation_id FROM rounds WHERE match_id = \$1`).
		WithArgs("match-1").
		WillReturnRows(sqlmock.NewRows([]string{"situation_id"}))
	mock.ExpectQuery(`SELECT s.id, s.text FROM situations s\s+WHERE s.is_active = TRUE.*AND NOT EXISTS`).
		WithArgs("{}", "{}", "only_selected").
		WillReturnError(sql.ErrNoRows)

	err = engine.StartMatch(ctx, "match-1")
	if !errors.Is(err, ErrNoSituationAvailable) {
		t.Fatalf("StartMatch: want ErrNoSituationAvailable, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestStartMatchNotEnoughMemesDoesNotMarkMatchInProgress(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	engine := NewEngine(store.New(db), nil)

	mock.ExpectQuery(`SELECT id, code, status, game_started_at, host_player_id, max_players, card_hand_size, situation_limit, time_limit_seconds, winner_mode, allowed_tag_ids, meme_tag_ids, situation_tag_ids, situation_tag_mode, created_at, round_time_limit_seconds\s+FROM matches WHERE id = \$1`).
		WithArgs("match-1").
		WillReturnRows(matchRows("match-1", "{tag-1}"))
	mock.ExpectQuery(`SELECT id, match_id, display_name, join_order, score, is_active, COALESCE\(current_hand_meme_ids, '\{\}'\), created_at\s+FROM players WHERE match_id = \$1 ORDER BY join_order`).
		WithArgs("match-1").
		WillReturnRows(playerRows("match-1"))
	mock.ExpectQuery(`SELECT situation_id FROM rounds WHERE match_id = \$1`).
		WithArgs("match-1").
		WillReturnRows(sqlmock.NewRows([]string{"situation_id"}))
	mock.ExpectQuery(`SELECT s.id, s.text FROM situations s\s+WHERE s.is_active = TRUE.*OR EXISTS.*AND NOT EXISTS`).
		WithArgs("{}", `{"tag-1"}`, "only_selected").
		WillReturnRows(sqlmock.NewRows([]string{"id", "text"}).AddRow("situation-1", "A situation"))
	mock.ExpectQuery(`SELECT m.id, m.title, m.image_url FROM memes m\s+WHERE m.is_active = TRUE AND NOT \(m.id = ANY\(\$1::uuid\[\]\)\) AND EXISTS`).
		WithArgs("{}", `{"tag-1"}`, 18).
		WillReturnRows(sqlmock.NewRows([]string{"id", "title", "image_url"}).
			AddRow("meme-1", "One", "/one.png"))

	err = engine.StartMatch(ctx, "match-1")
	if !errors.Is(err, ErrNotEnoughMemes) {
		t.Fatalf("StartMatch: want ErrNotEnoughMemes, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestSubmitMemeCommitsSubmissionHandAndEventAtomically(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	engine := NewEngine(store.New(db), nil)

	mock.ExpectQuery(`SELECT r.id, r.match_id, r.round_index, r.leader_player_id, r.situation_id, r.status, r.started_at, r.ended_at, r.winner_mode_override, r.created_at, s.text\s+FROM rounds r JOIN situations s ON s.id = r.situation_id WHERE r.id = \$1`).
		WithArgs("round-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "match_id", "round_index", "leader_player_id", "situation_id", "status", "started_at", "ended_at", "winner_mode_override", "created_at", "text",
		}).AddRow("round-1", "match-1", 1, "leader-1", "situation-1", "waiting_for_submissions", time.Now(), nil, nil, time.Now(), "A situation"))
	mock.ExpectQuery(`SELECT id, match_id, display_name, join_order, score, is_active, COALESCE\(current_hand_meme_ids, '\{\}'\), created_at\s+FROM players WHERE id = \$1`).
		WithArgs("player-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "match_id", "display_name", "join_order", "score", "is_active", "current_hand_meme_ids", "created_at",
		}).AddRow("player-1", "match-1", "Alice", 1, 0, true, "{meme-1,meme-2,meme-3}", time.Now()))
	mock.ExpectQuery(`SELECT DISTINCT rs.meme_id\s+FROM round_submissions rs\s+JOIN rounds r ON r.id = rs.round_id\s+WHERE r.match_id = \$1`).
		WithArgs("match-1").
		WillReturnRows(sqlmock.NewRows([]string{"meme_id"}))
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT status FROM rounds WHERE id = \$1 AND match_id = \$2 FOR UPDATE`).
		WithArgs("round-1", "match-1").
		WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow("waiting_for_submissions"))
	mock.ExpectExec(`INSERT INTO round_submissions \(round_id, player_id, meme_id\) VALUES \(\$1, \$2, \$3\)`).
		WithArgs("round-1", "player-1", "meme-2").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`UPDATE players\s+SET current_hand_meme_ids = array_remove`).
		WithArgs("meme-2", "player-1", "match-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO game_events \(match_id, round_id, player_id, event_type, payload\)`).
		WithArgs("match-1", "round-1", "player-1", "meme_submitted", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	if err := engine.SubmitMeme(ctx, "round-1", "player-1", "meme-2"); err != nil {
		t.Fatalf("SubmitMeme: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestSubmitMemeRejectsNonSubmissionRound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	engine := NewEngine(store.New(db), nil)

	mock.ExpectQuery(`SELECT r.id, r.match_id, r.round_index, r.leader_player_id, r.situation_id, r.status, r.started_at, r.ended_at, r.winner_mode_override, r.created_at, s.text\s+FROM rounds r JOIN situations s ON s.id = r.situation_id WHERE r.id = \$1`).
		WithArgs("round-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "match_id", "round_index", "leader_player_id", "situation_id", "status", "started_at", "ended_at", "winner_mode_override", "created_at", "text",
		}).AddRow("round-1", "match-1", 1, "leader-1", "situation-1", "waiting_for_decision", time.Now(), nil, nil, time.Now(), "A situation"))

	if err := engine.SubmitMeme(ctx, "round-1", "player-1", "meme-2"); !errors.Is(err, store.ErrRoundNotActive) {
		t.Fatalf("SubmitMeme error = %v, want ErrRoundNotActive", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestLeaderPickRequiresSingleSubmission(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	err = NewEngine(store.New(db), nil).LeaderPick(context.Background(), "round-1", []string{"submission-1", "submission-2"})
	if !errors.Is(err, ErrSingleWinnerRequired) {
		t.Fatalf("LeaderPick error = %v, want ErrSingleWinnerRequired", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("multiple winner selection touched resolution state: %v", err)
	}
}

func TestLeaderPickRejectsSubmissionOutsideCurrentRound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	expectEngineRound(mock, "waiting_for_decision")
	mock.ExpectQuery(`FROM round_submissions rs`).
		WithArgs("round-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "round_id", "player_id", "meme_id", "submitted_at", "display_name", "title", "image_url",
		}).AddRow("submission-1", "round-1", "player-1", "meme-1", time.Now(), "Alice", "One", "/one.png"))

	err = NewEngine(store.New(db), nil).LeaderPick(context.Background(), "round-1", []string{"foreign-submission"})
	if !errors.Is(err, ErrInvalidWinner) {
		t.Fatalf("LeaderPick error = %v, want ErrInvalidWinner", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("invalid winner selection touched resolution state: %v", err)
	}
}

func TestSkipRoundCompletesAnyActiveRoundWithoutWinner(t *testing.T) {
	for _, status := range []string{"waiting_for_submissions", "waiting_for_decision"} {
		t.Run(status, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("sqlmock: %v", err)
			}
			defer db.Close()

			expectEngineRound(mock, status)
			mock.ExpectBegin()
			mock.ExpectExec(`UPDATE rounds\s+SET status = 'completed', ended_at = now\(\)`).
				WithArgs("round-1", "match-1").
				WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec(`INSERT INTO game_events`).
				WithArgs("match-1", "round-1", "host-1", "round_skipped", []byte(nil)).
				WillReturnResult(sqlmock.NewResult(1, 1))
			mock.ExpectCommit()
			mock.ExpectQuery(`FROM matches WHERE id = \$1`).
				WithArgs("match-1").
				WillReturnRows(sqlmock.NewRows([]string{
					"id", "code", "status", "game_started_at", "host_player_id", "max_players", "card_hand_size",
					"situation_limit", "time_limit_seconds", "winner_mode", "allowed_tag_ids", "meme_tag_ids",
					"situation_tag_ids", "situation_tag_mode", "created_at", "round_time_limit_seconds",
				}).AddRow("match-1", "ROOM", "in_progress", time.Now(), "host-1", 3, 6, 1, nil, "leader_only", "{}", "{}", "{}", "any", time.Now(), 60))
			mock.ExpectQuery(`SELECT situation_id FROM rounds WHERE match_id = \$1`).
				WithArgs("match-1").
				WillReturnRows(sqlmock.NewRows([]string{"situation_id"}).AddRow("situation-1"))
			mock.ExpectExec(`UPDATE matches SET status = \$1`).
				WithArgs("completed", "match-1").
				WillReturnResult(sqlmock.NewResult(0, 1))

			if err := NewEngine(store.New(db), nil).SkipRound(context.Background(), "round-1", "host-1"); err != nil {
				t.Fatalf("SkipRound: %v", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("skip unexpectedly read submissions, votes, or winners: %v", err)
			}
		})
	}
}

func expectEngineRound(mock sqlmock.Sqlmock, status string) {
	mock.ExpectQuery(`FROM rounds r JOIN situations s ON s.id = r.situation_id WHERE r.id = \$1`).
		WithArgs("round-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "match_id", "round_index", "leader_player_id", "situation_id", "status", "started_at", "ended_at", "winner_mode_override", "created_at", "text",
		}).AddRow("round-1", "match-1", 1, "leader-1", "situation-1", status, time.Now(), nil, nil, time.Now(), "A situation"))
}

func matchRows(matchID, tagIDs string) *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "code", "status", "game_started_at", "host_player_id", "max_players", "card_hand_size",
		"situation_limit", "time_limit_seconds", "winner_mode", "allowed_tag_ids", "meme_tag_ids", "situation_tag_ids", "situation_tag_mode", "created_at", "round_time_limit_seconds",
	}).AddRow(matchID, "ABC12345", "waiting_for_players", nil, "player-1", 3, 6, 15, nil, "leader_only", tagIDs, tagIDs, tagIDs, "only_selected", time.Now(), 60)
}

func playerRows(matchID string) *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "match_id", "display_name", "join_order", "score", "is_active", "current_hand_meme_ids", "created_at",
	}).
		AddRow("player-1", matchID, "Alice", 1, 0, true, "{}", time.Now()).
		AddRow("player-2", matchID, "Bob", 2, 0, true, "{}", time.Now()).
		AddRow("player-3", matchID, "Cara", 3, 0, true, "{}", time.Now())
}
