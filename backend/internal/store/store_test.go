package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestAddSubmissionMapsPlayerRoundUniqueViolation(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT status FROM rounds WHERE id = \$1 AND match_id = \$2 FOR UPDATE`).
		WithArgs("round-1", "match-1").
		WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow("waiting_for_submissions"))
	mock.ExpectExec(`INSERT INTO round_submissions \(round_id, player_id, meme_id\) VALUES \(\$1, \$2, \$3\)`).
		WithArgs("round-1", "player-1", "meme-1").
		WillReturnError(&pgconn.PgError{
			Code:           "23505",
			ConstraintName: "round_submissions_round_id_player_id_key",
		})
	mock.ExpectRollback()

	err = New(db).AddSubmission(context.Background(), "match-1", "round-1", "player-1", "meme-1")
	if !errors.Is(err, ErrAlreadySubmitted) {
		t.Fatalf("AddSubmission error = %v, want ErrAlreadySubmitted", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestAddSubmissionRollsBackWhenEventInsertFails(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT status FROM rounds WHERE id = \$1 AND match_id = \$2 FOR UPDATE`).
		WithArgs("round-1", "match-1").
		WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow("waiting_for_submissions"))
	mock.ExpectExec(`INSERT INTO round_submissions \(round_id, player_id, meme_id\) VALUES \(\$1, \$2, \$3\)`).
		WithArgs("round-1", "player-1", "meme-1").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`UPDATE players\s+SET current_hand_meme_ids = array_remove`).
		WithArgs("meme-1", "player-1", "match-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO game_events \(match_id, round_id, player_id, event_type, payload\)`).
		WithArgs("match-1", "round-1", "player-1", "meme_submitted", sqlmock.AnyArg()).
		WillReturnError(errors.New("event insert failed"))
	mock.ExpectRollback()

	err = New(db).AddSubmission(context.Background(), "match-1", "round-1", "player-1", "meme-1")
	if err == nil || err.Error() != "event insert failed" {
		t.Fatalf("AddSubmission error = %v, want event failure", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestCompleteRoundAsSkipped(t *testing.T) {
	t.Run("commits round and event together", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
		defer db.Close()

		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE rounds\s+SET status = 'completed', ended_at = now\(\)\s+WHERE id = \$1 AND match_id = \$2\s+AND status IN`).
			WithArgs("round-1", "match-1").
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`INSERT INTO game_events`).
			WithArgs("match-1", "round-1", "host-1", "round_skipped", []byte(nil)).
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()

		if err := New(db).CompleteRoundAsSkipped(context.Background(), "match-1", "round-1", "host-1"); err != nil {
			t.Fatalf("CompleteRoundAsSkipped: %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("expectations: %v", err)
		}
	})

	t.Run("rejects an already resolved round", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
		defer db.Close()

		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE rounds`).
			WithArgs("round-1", "match-1").
			WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectRollback()

		err = New(db).CompleteRoundAsSkipped(context.Background(), "match-1", "round-1", "host-1")
		if !errors.Is(err, ErrRoundNotActive) {
			t.Fatalf("CompleteRoundAsSkipped error = %v, want ErrRoundNotActive", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("expectations: %v", err)
		}
	})
}

func TestCompleteRoundWithWinnersRollsBackWhenEventFails(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE rounds\s+SET status = 'completed', ended_at = now\(\)\s+WHERE id = \$1 AND match_id = \$2\s+AND status = 'waiting_for_decision'`).
		WithArgs("round-1", "match-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO round_winners`).
		WithArgs("round-1", "winner-1").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`UPDATE players SET score = score \+ 1`).
		WithArgs("winner-1", "match-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO game_events`).
		WithArgs("match-1", "round-1", nil, "leader_pick", sqlmock.AnyArg()).
		WillReturnError(errors.New("event insert failed"))
	mock.ExpectRollback()

	err = New(db).CompleteRoundWithWinners(
		context.Background(),
		"match-1",
		"round-1",
		[]string{"winner-1"},
		"leader_pick",
		map[string]any{"submission_ids": []string{"submission-1"}},
	)
	if err == nil || err.Error() != "event insert failed" {
		t.Fatalf("CompleteRoundWithWinners error = %v, want event failure", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestAddVoteMapsVoterRoundUniqueViolation(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT status FROM rounds WHERE id = \$1 FOR UPDATE`).
		WithArgs("round-1").
		WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow("waiting_for_decision"))
	mock.ExpectExec(`INSERT INTO round_votes`).
		WithArgs("round-1", "player-1", "submission-2").
		WillReturnError(&pgconn.PgError{
			Code:           "23505",
			ConstraintName: "round_votes_round_id_voter_player_id_key",
		})
	mock.ExpectRollback()

	err = New(db).AddVote(context.Background(), "round-1", "player-1", "submission-2")
	if !errors.Is(err, ErrAlreadyVoted) {
		t.Fatalf("AddVote error = %v, want ErrAlreadyVoted", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestGetLastCompletedRoundResultIncludesSkippedFlag(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(`SELECT r.id, r.round_index, si.text,\s+EXISTS`).
		WithArgs("match-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "round_index", "text", "is_skipped"}).
			AddRow("round-1", 1, "Situation", true))
	mock.ExpectQuery(`SELECT p.display_name FROM round_winners`).
		WithArgs("round-1").
		WillReturnRows(sqlmock.NewRows([]string{"display_name"}))

	result, err := New(db).GetLastCompletedRoundResult(context.Background(), "match-1")
	if err != nil {
		t.Fatalf("GetLastCompletedRoundResult: %v", err)
	}
	if result == nil || !result.IsSkipped {
		t.Fatalf("last round = %#v, want skipped", result)
	}
	if result.WinnerNames == nil || len(result.WinnerNames) != 0 {
		t.Fatalf("skipped winner names = %#v, want empty slice", result.WinnerNames)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestListCompletedRoundResultsIncludesSkippedFlag(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(`SELECT\s+r.round_index,\s+r.situation_id,\s+si.text,\s+EXISTS`).
		WithArgs("match-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"round_index", "situation_id", "text", "is_skipped", "submission_id", "player_id", "display_name", "meme_id", "title", "image_url", "is_winner",
		}).AddRow(1, "situation-1", "Situation", true, nil, nil, nil, nil, nil, nil, false))

	results, err := New(db).ListCompletedRoundResults(context.Background(), "match-1")
	if err != nil {
		t.Fatalf("ListCompletedRoundResults: %v", err)
	}
	if len(results) != 1 || !results[0].IsSkipped {
		t.Fatalf("completed rounds = %#v, want one skipped round", results)
	}
	if results[0].Submissions == nil || len(results[0].Submissions) != 0 {
		t.Fatalf("skipped submissions = %#v, want empty slice", results[0].Submissions)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestCountPlayers(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	s := New(db)
	ctx := context.Background()

	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM players WHERE match_id`).
		WithArgs("match-123").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))

	count, err := s.CountPlayers(ctx, "match-123")
	if err != nil {
		t.Fatalf("CountPlayers: %v", err)
	}
	if count != 3 {
		t.Errorf("CountPlayers: want 3, got %d", count)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestDealHandsForMatchDealsUniqueMemesAcrossActivePlayers(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	s := New(db)
	ctx := context.Background()

	mock.ExpectQuery(`SELECT id, code, status, game_started_at, host_player_id, max_players, card_hand_size, situation_limit, time_limit_seconds, winner_mode, allowed_tag_ids, meme_tag_ids, situation_tag_ids, situation_tag_mode, created_at, round_time_limit_seconds\s+FROM matches WHERE id = \$1`).
		WithArgs("match-123").
		WillReturnRows(storeMatchRows("match-123"))
	mock.ExpectQuery(`SELECT id, match_id, display_name, join_order, score, is_active, COALESCE\(current_hand_meme_ids, '\{\}'\), created_at\s+FROM players WHERE match_id = \$1 ORDER BY join_order`).
		WithArgs("match-123").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "match_id", "display_name", "join_order", "score", "is_active", "current_hand_meme_ids", "created_at",
		}).
			AddRow("player-1", "match-123", "Alice", 1, 0, true, "{}", time.Now()).
			AddRow("player-2", "match-123", "Bob", 2, 0, true, "{}", time.Now()).
			AddRow("player-3", "match-123", "Cara", 3, 0, false, "{}", time.Now()))
	mock.ExpectQuery(`SELECT id, title, image_url FROM memes\s+WHERE is_active = TRUE AND NOT \(id = ANY\(\$1::uuid\[\]\)\) AND NOT EXISTS`).
		WithArgs("{}", 4).
		WillReturnRows(sqlmock.NewRows([]string{"id", "title", "image_url"}).
			AddRow("meme-1", "One", "/one.png").
			AddRow("meme-2", "Two", "/two.png").
			AddRow("meme-3", "Three", "/three.png").
			AddRow("meme-4", "Four", "/four.png"))
	mock.ExpectExec(`UPDATE players SET current_hand_meme_ids = \$1 WHERE id = \$2`).
		WithArgs(`{"meme-1","meme-2"}`, "player-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE players SET current_hand_meme_ids = \$1 WHERE id = \$2`).
		WithArgs(`{"meme-3","meme-4"}`, "player-2").
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := s.DealHandsForMatch(ctx, "match-123", 2); err != nil {
		t.Fatalf("DealHandsForMatch: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestAddRandomMemeToActivePlayerHandsTopsUpOnlyMissingCardsAndExcludesPlayedMemes(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	s := New(db)
	ctx := context.Background()

	mock.ExpectQuery(`SELECT id, code, status, game_started_at, host_player_id, max_players, card_hand_size, situation_limit, time_limit_seconds, winner_mode, allowed_tag_ids, meme_tag_ids, situation_tag_ids, situation_tag_mode, created_at, round_time_limit_seconds\s+FROM matches WHERE id = \$1`).
		WithArgs("match-123").
		WillReturnRows(storeMatchRows("match-123"))
	mock.ExpectQuery(`SELECT id, match_id, display_name, join_order, score, is_active, COALESCE\(current_hand_meme_ids, '\{\}'\), created_at\s+FROM players WHERE match_id = \$1 ORDER BY join_order`).
		WithArgs("match-123").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "match_id", "display_name", "join_order", "score", "is_active", "current_hand_meme_ids", "created_at",
		}).
			AddRow("player-1", "match-123", "Alice", 1, 0, true, "{meme-1,meme-2,meme-3,meme-4,meme-5,meme-6}", time.Now()).
			AddRow("player-2", "match-123", "Bob", 2, 0, true, "{meme-7,meme-8,meme-9,meme-10,meme-11}", time.Now()).
			AddRow("player-3", "match-123", "Cara", 3, 0, false, "{meme-12}", time.Now()))
	mock.ExpectQuery(`SELECT DISTINCT rs.meme_id\s+FROM round_submissions rs\s+JOIN rounds r ON r.id = rs.round_id\s+WHERE r.match_id = \$1`).
		WithArgs("match-123").
		WillReturnRows(sqlmock.NewRows([]string{"meme_id"}).AddRow("meme-played"))
	mock.ExpectQuery(`SELECT id, title, image_url FROM memes\s+WHERE is_active = TRUE AND NOT \(id = ANY\(\$1::uuid\[\]\)\) AND NOT EXISTS`).
		WithArgs(`{"meme-played","meme-1","meme-2","meme-3","meme-4","meme-5","meme-6","meme-7","meme-8","meme-9","meme-10","meme-11"}`, 1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "title", "image_url"}).
			AddRow("meme-13", "Thirteen", "/13.png"))
	mock.ExpectExec(`UPDATE players SET current_hand_meme_ids = \$1 WHERE id = \$2`).
		WithArgs(`{"meme-7","meme-8","meme-9","meme-10","meme-11","meme-13"}`, "player-2").
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := s.AddRandomMemeToActivePlayerHands(ctx, "match-123"); err != nil {
		t.Fatalf("AddRandomMemeToActivePlayerHands: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestGetRandomSituationForMatchExcludesUnselectedExplicitTags(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	s := New(db)
	ctx := context.Background()

	mock.ExpectQuery(`SELECT situation_id FROM rounds WHERE match_id = \$1`).
		WithArgs("match-1").
		WillReturnRows(sqlmock.NewRows([]string{"situation_id"}))
	mock.ExpectQuery(`SELECT s.id, s.text FROM situations s\s+WHERE s.is_active = TRUE\s+AND NOT \(s.id = ANY\(\$1::uuid\[\]\)\)\s+AND \(\s+\$3 <> 'only_selected'\s+OR EXISTS \(\s+SELECT 1 FROM situation_tags st\s+WHERE st.situation_id = s.id\s+AND st.tag_id = ANY\(\$2::uuid\[\]\)\s+\)\s+\)\s+AND NOT EXISTS \(\s+SELECT 1 FROM situation_tags st\s+JOIN tags t ON t.id = st.tag_id\s+WHERE st.situation_id = s.id\s+AND t.requires_explicit_selection = TRUE\s+AND NOT \(st.tag_id = ANY\(\$2::uuid\[\]\)\)\s+\)\s+ORDER BY random\(\) LIMIT 1`).
		WithArgs("{}", "{}", "any").
		WillReturnRows(sqlmock.NewRows([]string{"id", "text"}).
			AddRow("situation-1", "Public situation"))

	situation, err := s.GetRandomSituationForMatch(ctx, "match-1", nil, "any")
	if err != nil {
		t.Fatalf("GetRandomSituationForMatch: %v", err)
	}
	if situation == nil || situation.ID != "situation-1" {
		t.Fatalf("situation: got %+v", situation)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestGetRandomSituationForMatchUsesSelectedTagsToUnlockOnlyThoseExplicitTags(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	s := New(db)
	ctx := context.Background()

	mock.ExpectQuery(`SELECT situation_id FROM rounds WHERE match_id = \$1`).
		WithArgs("match-1").
		WillReturnRows(sqlmock.NewRows([]string{"situation_id"}))
	mock.ExpectQuery(`SELECT s.id, s.text FROM situations s\s+WHERE s.is_active = TRUE.*AND NOT EXISTS \(\s+SELECT 1 FROM situation_tags st\s+JOIN tags t ON t.id = st.tag_id\s+WHERE st.situation_id = s.id\s+AND t.requires_explicit_selection = TRUE\s+AND NOT \(st.tag_id = ANY\(\$2::uuid\[\]\)\)`).
		WithArgs("{}", `{"nsfw-tag"}`, "any").
		WillReturnRows(sqlmock.NewRows([]string{"id", "text"}).
			AddRow("situation-2", "Explicit situation"))

	situation, err := s.GetRandomSituationForMatch(ctx, "match-1", []string{"nsfw-tag"}, "any")
	if err != nil {
		t.Fatalf("GetRandomSituationForMatch: %v", err)
	}
	if situation == nil || situation.ID != "situation-2" {
		t.Fatalf("situation: got %+v", situation)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestGetRandomSituationForMatchOnlySelectedRequiresSelectedTag(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	s := New(db)
	ctx := context.Background()

	mock.ExpectQuery(`SELECT situation_id FROM rounds WHERE match_id = \$1`).
		WithArgs("match-1").
		WillReturnRows(sqlmock.NewRows([]string{"situation_id"}))
	mock.ExpectQuery(`SELECT s.id, s.text FROM situations s\s+WHERE s.is_active = TRUE.*\$3 <> 'only_selected'\s+OR EXISTS \(\s+SELECT 1 FROM situation_tags st\s+WHERE st.situation_id = s.id\s+AND st.tag_id = ANY\(\$2::uuid\[\]\)`).
		WithArgs("{}", `{"safe-tag"}`, "only_selected").
		WillReturnRows(sqlmock.NewRows([]string{"id", "text"}).
			AddRow("situation-1", "Safe situation"))

	situation, err := s.GetRandomSituationForMatch(ctx, "match-1", []string{"safe-tag"}, "only_selected")
	if err != nil {
		t.Fatalf("GetRandomSituationForMatch: %v", err)
	}
	if situation == nil || situation.ID != "situation-1" {
		t.Fatalf("situation: got %+v", situation)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestGetRandomMemesForHandExcludesExplicitTagsWhenNoTagsSelected(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	s := New(db)
	ctx := context.Background()

	mock.ExpectQuery(`SELECT id, title, image_url FROM memes\s+WHERE is_active = TRUE AND NOT \(id = ANY\(\$1::uuid\[\]\)\) AND NOT EXISTS \(\s+SELECT 1 FROM meme_tags mt\s+JOIN tags t ON t.id = mt.tag_id\s+WHERE mt.meme_id = memes.id AND t.requires_explicit_selection = TRUE\s+\)\s+ORDER BY random\(\) LIMIT \$2`).
		WithArgs("{}", 2).
		WillReturnRows(sqlmock.NewRows([]string{"id", "title", "image_url"}).
			AddRow("meme-1", "Public", "/public.png"))

	memes, err := s.GetRandomMemesForHand(ctx, 2, nil)
	if err != nil {
		t.Fatalf("GetRandomMemesForHand: %v", err)
	}
	if len(memes) != 1 || memes[0].ID != "meme-1" {
		t.Fatalf("memes: got %+v", memes)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestGetRandomMemesForHandSelectedTagStillExcludesUnselectedExplicitTags(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	s := New(db)
	ctx := context.Background()

	mock.ExpectQuery(`SELECT m.id, m.title, m.image_url FROM memes m\s+WHERE m.is_active = TRUE AND NOT \(m.id = ANY\(\$1::uuid\[\]\)\) AND EXISTS \(\s+SELECT 1 FROM meme_tags mt\s+WHERE mt.meme_id = m.id AND mt.tag_id = ANY\(\$2::uuid\[\]\)\s+\) AND NOT EXISTS \(\s+SELECT 1 FROM meme_tags mt\s+JOIN tags t ON t.id = mt.tag_id\s+WHERE mt.meme_id = m.id\s+AND t.requires_explicit_selection = TRUE\s+AND NOT \(mt.tag_id = ANY\(\$2::uuid\[\]\)\)\s+\)\s+ORDER BY random\(\) LIMIT \$3`).
		WithArgs("{}", `{"safe-tag"}`, 2).
		WillReturnRows(sqlmock.NewRows([]string{"id", "title", "image_url"}).
			AddRow("meme-1", "Safe", "/safe.png"))

	memes, err := s.GetRandomMemesForHand(ctx, 2, []string{"safe-tag"})
	if err != nil {
		t.Fatalf("GetRandomMemesForHand: %v", err)
	}
	if len(memes) != 1 || memes[0].ID != "meme-1" {
		t.Fatalf("memes: got %+v", memes)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestCreateTagRejectsConflictingDefaults(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	s := New(db)
	ctx := context.Background()

	_, err = s.CreateTag(ctx, CreateTagParams{
		Slug:                      "conflict",
		Label:                     "Conflict",
		AppliesTo:                 "both",
		IsSafeDefault:             true,
		RequiresExplicitSelection: true,
	})
	if err == nil {
		t.Fatal("CreateTag: want validation error, got nil")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestCreateTagRejectsExplicitTagHiddenFromPlayers(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	_, err = New(db).CreateTag(context.Background(), CreateTagParams{
		Slug:                      "cnb-tech",
		Label:                     "CnB Tech",
		AppliesTo:                 "both",
		IsFilterable:              false,
		RequiresExplicitSelection: true,
	})
	if err == nil {
		t.Fatal("CreateTag: want validation error for hidden explicit tag, got nil")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestSetMemeTagsRejectsInactiveUnknownOrWrongScopeTagsBeforeMutation(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(`SELECT COUNT\(\*\)\s+FROM tags\s+WHERE id = ANY\(\$1::uuid\[\]\)\s+AND is_active = TRUE\s+AND \(applies_to = \$2 OR applies_to = 'both'\)`).
		WithArgs(`{"tag-1","tag-2"}`, "meme").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	err = New(db).SetMemeTags(context.Background(), "meme-1", []string{"tag-1", "tag-2"})
	if !errors.Is(err, ErrInvalidTagAssignment) {
		t.Fatalf("SetMemeTags error = %v, want ErrInvalidTagAssignment", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestValidateSelectableTagIDsRejectsHiddenTag(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(`SELECT COUNT\(\*\)\s+FROM tags\s+WHERE id = ANY\(\$1::uuid\[\]\)\s+AND is_active = TRUE\s+AND \(applies_to = \$2 OR applies_to = 'both'\)\s+AND is_filterable = TRUE`).
		WithArgs(`{"tag-1"}`, "situation").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

	err = New(db).ValidateSelectableTagIDs(context.Background(), []string{"tag-1"}, "situation")
	if !errors.Is(err, ErrInvalidTagAssignment) {
		t.Fatalf("ValidateSelectableTagIDs error = %v, want ErrInvalidTagAssignment", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestCreateContentDefaultsToInactiveDrafts(t *testing.T) {
	t.Run("meme", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
		defer db.Close()

		mock.ExpectBegin()
		mock.ExpectQuery(`INSERT INTO memes \(title, image_url, image_sha256, language, is_active\)\s+VALUES \(\$1, \$2, \$3, \$4, \$5\)`).
			WithArgs("Draft", "/draft.jpg", nil, "ru", false).
			WillReturnRows(sqlmock.NewRows([]string{"id", "title", "image_url", "language", "is_active"}).
				AddRow("meme-1", "Draft", "/draft.jpg", "ru", false))
		mock.ExpectQuery(`SELECT t.id, t.slug FROM meme_tags mt\s+JOIN tags t ON t.id = mt.tag_id\s+WHERE mt.meme_id = \$1`).
			WithArgs("meme-1").
			WillReturnRows(sqlmock.NewRows([]string{"id", "slug"}))

		mock.ExpectCommit()
		meme, err := New(db).CreateMeme(context.Background(), CreateMemeParams{
			Title: "Draft", ImageURL: "/draft.jpg", Language: "ru",
		})
		if err != nil {
			t.Fatalf("CreateMeme: %v", err)
		}
		if meme.IsActive {
			t.Fatal("CreateMeme: new content must be inactive")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("expectations: %v", err)
		}
	})

	t.Run("situation", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
		defer db.Close()

		mock.ExpectBegin()
		mock.ExpectQuery(`INSERT INTO situations \(text, language, is_active\)\s+VALUES \(\$1, \$2, \$3\)`).
			WithArgs("Draft situation", "ru", false).
			WillReturnRows(sqlmock.NewRows([]string{"id", "text", "language", "is_active"}).
				AddRow("situation-1", "Draft situation", "ru", false))
		mock.ExpectQuery(`SELECT t.id, t.slug FROM situation_tags st\s+JOIN tags t ON t.id = st.tag_id\s+WHERE st.situation_id = \$1`).
			WithArgs("situation-1").
			WillReturnRows(sqlmock.NewRows([]string{"id", "slug"}))

		mock.ExpectCommit()
		situation, err := New(db).CreateSituation(context.Background(), CreateSituationParams{
			Text: "Draft situation", Language: "ru",
		})
		if err != nil {
			t.Fatalf("CreateSituation: %v", err)
		}
		if situation.IsActive {
			t.Fatal("CreateSituation: new content must be inactive")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("expectations: %v", err)
		}
	})
}

func TestUpdateTagRejectsConflictingDefaults(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	s := New(db)
	ctx := context.Background()

	now := time.Now()
	mock.ExpectQuery(`SELECT id, slug, label, applies_to, is_filterable, is_safe_default, requires_explicit_selection, is_active, created_at\s+FROM tags WHERE id = \$1`).
		WithArgs("tag-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "slug", "label", "applies_to", "is_filterable", "is_safe_default", "requires_explicit_selection", "is_active", "created_at",
		}).AddRow("tag-1", "safe", "Safe", "both", true, true, false, true, now))

	explicit := true
	_, err = s.UpdateTag(ctx, "tag-1", UpdateTagParams{RequiresExplicitSelection: &explicit})
	if err == nil {
		t.Fatal("UpdateTag: want validation error, got nil")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestUpdateTagRejectsHidingExplicitTag(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Now()
	mock.ExpectQuery(`SELECT id, slug, label, applies_to, is_filterable, is_safe_default, requires_explicit_selection, is_active, created_at\s+FROM tags WHERE id = \$1`).
		WithArgs("tag-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "slug", "label", "applies_to", "is_filterable", "is_safe_default", "requires_explicit_selection", "is_active", "created_at",
		}).AddRow("tag-1", "cnb-tech", "CnB Tech", "both", true, false, true, true, now))

	hidden := false
	_, err = New(db).UpdateTag(context.Background(), "tag-1", UpdateTagParams{IsFilterable: &hidden})
	if err == nil {
		t.Fatal("UpdateTag: want validation error for hidden explicit tag, got nil")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestDealHandsForMatchReturnsStoreErrorBeforeDealing(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	s := New(db)
	ctx := context.Background()

	mock.ExpectQuery(`SELECT id, code, status, game_started_at, host_player_id, max_players, card_hand_size, situation_limit, time_limit_seconds, winner_mode, allowed_tag_ids, meme_tag_ids, situation_tag_ids, situation_tag_mode, created_at, round_time_limit_seconds\s+FROM matches WHERE id = \$1`).
		WithArgs("match-123").
		WillReturnError(sql.ErrConnDone)

	if err := s.DealHandsForMatch(ctx, "match-123", 2); err == nil {
		t.Fatal("DealHandsForMatch: want store error, got nil")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestGetMatchByCode_NotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	s := New(db)
	ctx := context.Background()

	mock.ExpectQuery(`SELECT .* FROM matches WHERE code`).
		WithArgs("NOTFOUND").
		WillReturnError(sql.ErrNoRows)

	m, err := s.GetMatchByCode(ctx, "NOTFOUND")
	if err != nil {
		t.Fatalf("GetMatchByCode: %v", err)
	}
	if m != nil {
		t.Errorf("GetMatchByCode: want nil, got %+v", m)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestCreateMatchWithHostCommitsMatchPlayerAndHostTogether(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Now()
	tokenHash := []byte("01234567890123456789012345678901")
	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO matches .*RETURNING id, code, status, game_started_at, host_player_id`).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "code", "status", "game_started_at", "host_player_id", "max_players", "card_hand_size",
			"situation_limit", "time_limit_seconds", "winner_mode", "allowed_tag_ids", "meme_tag_ids",
			"situation_tag_ids", "situation_tag_mode", "created_at", "round_time_limit_seconds",
		}).AddRow("match-1", "ABC12345", "waiting_for_players", nil, nil, 4, 6, 10, nil, "leader_only", "{}", "{}", "{}", "any", now, 60))
	mock.ExpectQuery(`INSERT INTO players \(match_id, display_name, session_token_hash, join_order\)`).
		WithArgs("match-1", "Alice", tokenHash, 1).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "match_id", "display_name", "join_order", "score", "is_active", "current_hand_meme_ids", "created_at",
		}).AddRow("player-1", "match-1", "Alice", 1, 0, true, "{}", now))
	mock.ExpectExec(`UPDATE matches SET host_player_id = \$1 WHERE id = \$2`).
		WithArgs("player-1", "match-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	s := New(db)
	limit := 10
	match, host, err := s.CreateMatchWithHost(context.Background(), CreateMatchParams{
		MaxPlayers:       4,
		CardHandSize:     6,
		SituationLimit:   &limit,
		WinnerMode:       "leader_only",
		SituationTagMode: "any",
	}, "Alice", tokenHash)
	if err != nil {
		t.Fatalf("CreateMatchWithHost: %v", err)
	}
	if !match.HostPlayerID.Valid || match.HostPlayerID.String != host.ID {
		t.Fatalf("host mismatch: match=%+v player=%+v", match.HostPlayerID, host)
	}
	if host.JoinOrder != 1 {
		t.Fatalf("host join order: got %d, want 1", host.JoinOrder)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestCreateMatchWithHostRollsBackWhenPlayerInsertFails(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Now()
	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO matches .*RETURNING id, code, status, game_started_at, host_player_id`).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "code", "status", "game_started_at", "host_player_id", "max_players", "card_hand_size",
			"situation_limit", "time_limit_seconds", "winner_mode", "allowed_tag_ids", "meme_tag_ids",
			"situation_tag_ids", "situation_tag_mode", "created_at", "round_time_limit_seconds",
		}).AddRow("match-1", "ABC12345", "waiting_for_players", nil, nil, 4, 6, 10, nil, "leader_only", "{}", "{}", "{}", "any", now, 60))
	mock.ExpectQuery(`INSERT INTO players \(match_id, display_name, session_token_hash, join_order\)`).
		WillReturnError(errors.New("player insert failed"))
	mock.ExpectRollback()

	s := New(db)
	limit := 10
	_, _, err = s.CreateMatchWithHost(context.Background(), CreateMatchParams{
		MaxPlayers:       4,
		CardHandSize:     6,
		SituationLimit:   &limit,
		WinnerMode:       "leader_only",
		SituationTagMode: "any",
	}, "Alice", []byte("01234567890123456789012345678901"))
	if err == nil {
		t.Fatal("CreateMatchWithHost: want player insert error")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestGetPlayerBySessionTokenHashFindsOwner(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Now()
	tokenHash := []byte("01234567890123456789012345678901")
	mock.ExpectQuery(`FROM players WHERE session_token_hash = \$1`).
		WithArgs(tokenHash).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "match_id", "display_name", "join_order", "score", "is_active", "current_hand_meme_ids", "created_at",
		}).AddRow("player-2", "match-1", "Bob", 2, 0, true, "{}", now))

	player, err := New(db).GetPlayerBySessionTokenHash(context.Background(), tokenHash)
	if err != nil {
		t.Fatalf("GetPlayerBySessionTokenHash: %v", err)
	}
	if player == nil || player.ID != "player-2" {
		t.Fatalf("GetPlayerBySessionTokenHash: got %+v, want player-2", player)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestDeactivatePlayerAndTransferHostSelectsEarliestActivePlayer(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT host_player_id FROM matches WHERE id = \$1 FOR UPDATE`).
		WithArgs("match-1").
		WillReturnRows(sqlmock.NewRows([]string{"host_player_id"}).AddRow("player-1"))
	mock.ExpectExec(`UPDATE players SET is_active = FALSE WHERE id = \$1 AND match_id = \$2`).
		WithArgs("player-1", "match-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT id FROM players .*ORDER BY join_order LIMIT 1 FOR UPDATE`).
		WithArgs("match-1").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("player-2"))
	mock.ExpectExec(`UPDATE matches SET host_player_id = \$1, updated_at = now\(\) WHERE id = \$2`).
		WithArgs("player-2", "match-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	newHostID, err := New(db).DeactivatePlayerAndTransferHost(context.Background(), "match-1", "player-1")
	if err != nil {
		t.Fatalf("DeactivatePlayerAndTransferHost: %v", err)
	}
	if newHostID != "player-2" {
		t.Fatalf("new host: got %q, want player-2", newHostID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func storeMatchRows(matchID string) *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "code", "status", "game_started_at", "host_player_id", "max_players", "card_hand_size",
		"situation_limit", "time_limit_seconds", "winner_mode", "allowed_tag_ids", "meme_tag_ids", "situation_tag_ids", "situation_tag_mode", "created_at", "round_time_limit_seconds",
	}).AddRow(matchID, "ABC12345", "waiting_for_players", nil, nil, 3, 6, 15, nil, "leader_only", "{}", "{}", "{}", "only_selected", time.Now(), 60)
}
