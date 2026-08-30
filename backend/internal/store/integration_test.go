package store

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"memes-backend/internal/migrate"
	"memes-backend/migrations"
)

func TestAddSubmissionRollsBackSubmissionAndHandWhenEventFails(t *testing.T) {
	db := openStoreIntegrationDB(t, "submission_atomicity_test")
	ctx := context.Background()

	const (
		matchID     = "10000000-0000-0000-0000-000000000001"
		playerID    = "20000000-0000-0000-0000-000000000001"
		situationID = "30000000-0000-0000-0000-000000000001"
		memeID      = "40000000-0000-0000-0000-000000000001"
		roundID     = "50000000-0000-0000-0000-000000000001"
	)

	statements := []struct {
		query string
		args  []any
	}{
		{`INSERT INTO situations (id, text, is_active) VALUES ($1, 'Atomicity situation', TRUE)`, []any{situationID}},
		{`INSERT INTO memes (id, title, image_url, is_active) VALUES ($1, 'Atomicity meme', '/atomicity.png', TRUE)`, []any{memeID}},
		{`INSERT INTO matches (id, code, status, max_players, card_hand_size, winner_mode) VALUES ($1, 'ATOM0001', 'in_progress', 2, 1, 'leader_only')`, []any{matchID}},
		{`INSERT INTO players (id, match_id, display_name, session_token_hash, join_order, current_hand_meme_ids) VALUES ($1, $2, 'Alice', decode('01', 'hex'), 1, ARRAY[$3]::uuid[])`, []any{playerID, matchID, memeID}},
		{`UPDATE matches SET host_player_id = $1 WHERE id = $2`, []any{playerID, matchID}},
		{`INSERT INTO rounds (id, match_id, round_index, leader_player_id, situation_id, status) VALUES ($1, $2, 1, $3, $4, 'waiting_for_submissions')`, []any{roundID, matchID, playerID, situationID}},
	}
	for _, statement := range statements {
		if _, err := db.ExecContext(ctx, statement.query, statement.args...); err != nil {
			t.Fatalf("seed atomic submission test: %v", err)
		}
	}
	if _, err := db.ExecContext(ctx, `
		CREATE FUNCTION reject_meme_submitted_event() RETURNS trigger AS $$
		BEGIN
			IF NEW.event_type = 'meme_submitted' THEN
				RAISE EXCEPTION 'forced event failure';
			END IF;
			RETURN NEW;
		END;
		$$ LANGUAGE plpgsql;
		CREATE TRIGGER reject_meme_submitted_event
		BEFORE INSERT ON game_events
		FOR EACH ROW EXECUTE FUNCTION reject_meme_submitted_event();
	`); err != nil {
		t.Fatalf("install event failure trigger: %v", err)
	}

	err := New(db).AddSubmission(ctx, matchID, roundID, playerID, memeID)
	if err == nil || errors.Is(err, ErrAlreadySubmitted) {
		t.Fatalf("AddSubmission error = %v, want forced event failure", err)
	}

	var submissionCount, eventCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM round_submissions WHERE round_id = $1`, roundID).Scan(&submissionCount); err != nil {
		t.Fatalf("count submissions: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM game_events WHERE round_id = $1`, roundID).Scan(&eventCount); err != nil {
		t.Fatalf("count events: %v", err)
	}
	var handStillContainsMeme bool
	if err := db.QueryRowContext(ctx, `SELECT $1::uuid = ANY(current_hand_meme_ids) FROM players WHERE id = $2`, memeID, playerID).Scan(&handStillContainsMeme); err != nil {
		t.Fatalf("read player hand: %v", err)
	}
	if submissionCount != 0 || eventCount != 0 || !handStillContainsMeme {
		t.Fatalf("rollback state: submissions=%d events=%d hand_contains_meme=%t", submissionCount, eventCount, handStillContainsMeme)
	}
}

func TestCompleteRoundWithWinnersRollsBackStatusWinnerAndScoreWhenEventFails(t *testing.T) {
	db := openStoreIntegrationDB(t, "winner_atomicity_test")
	seedVoteGame(t, db)
	ctx := context.Background()

	if _, err := db.ExecContext(ctx, `
		CREATE FUNCTION reject_winner_event() RETURNS trigger AS $$
		BEGIN
			IF NEW.event_type = 'leader_pick' THEN
				RAISE EXCEPTION 'forced winner event failure';
			END IF;
			RETURN NEW;
		END;
		$$ LANGUAGE plpgsql;
		CREATE TRIGGER reject_winner_event
		BEFORE INSERT ON game_events
		FOR EACH ROW EXECUTE FUNCTION reject_winner_event();
	`); err != nil {
		t.Fatalf("install winner event failure trigger: %v", err)
	}

	err := New(db).CompleteRoundWithWinners(
		ctx,
		voteMatchID,
		voteRoundID,
		[]string{otherPlayerID},
		"leader_pick",
		map[string]any{"submission_ids": []string{otherSubmissionID}},
	)
	if err == nil || errors.Is(err, ErrRoundNotActive) {
		t.Fatalf("CompleteRoundWithWinners error = %v, want forced event failure", err)
	}

	var status string
	if err := db.QueryRowContext(ctx, `SELECT status FROM rounds WHERE id = $1`, voteRoundID).Scan(&status); err != nil {
		t.Fatalf("read round status: %v", err)
	}
	var winnerCount, score, eventCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM round_winners WHERE round_id = $1`, voteRoundID).Scan(&winnerCount); err != nil {
		t.Fatalf("count winners: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT score FROM players WHERE id = $1`, otherPlayerID).Scan(&score); err != nil {
		t.Fatalf("read score: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM game_events WHERE round_id = $1`, voteRoundID).Scan(&eventCount); err != nil {
		t.Fatalf("count events: %v", err)
	}
	if status != "waiting_for_decision" || winnerCount != 0 || score != 0 || eventCount != 0 {
		t.Fatalf("rollback state: status=%s winners=%d score=%d events=%d", status, winnerCount, score, eventCount)
	}
}

func openStoreIntegrationDB(t *testing.T, schema string) *sql.DB {
	t.Helper()
	baseDSN := os.Getenv("TEST_DATABASE_URL")
	if baseDSN == "" {
		t.Skip("set TEST_DATABASE_URL to run store integration tests")
	}

	adminDB, err := sql.Open("pgx", baseDSN)
	if err != nil {
		t.Fatalf("open admin database: %v", err)
	}
	if _, err := adminDB.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`); err != nil {
		_ = adminDB.Close()
		t.Fatalf("drop stale test schema: %v", err)
	}
	if _, err := adminDB.Exec(`CREATE SCHEMA ` + schema); err != nil {
		_ = adminDB.Close()
		t.Fatalf("create test schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = adminDB.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`)
		_ = adminDB.Close()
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
	return db
}
