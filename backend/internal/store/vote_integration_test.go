package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

const (
	voteMatchID       = "00000000-0000-0000-0000-000000000001"
	voterPlayerID     = "00000000-0000-0000-0000-000000000011"
	otherPlayerID     = "00000000-0000-0000-0000-000000000012"
	leaderPlayerID    = "00000000-0000-0000-0000-000000000013"
	voteRoundID       = "00000000-0000-0000-0000-000000000041"
	otherRoundID      = "00000000-0000-0000-0000-000000000042"
	ownSubmissionID   = "00000000-0000-0000-0000-000000000051"
	otherSubmissionID = "00000000-0000-0000-0000-000000000052"
	foreignSubmitID   = "00000000-0000-0000-0000-000000000053"
)

func TestAddVoteRejectsOwnSubmission(t *testing.T) {
	db := openStoreIntegrationDB(t, "self_vote_schema_test")
	seedVoteGame(t, db)

	if err := New(db).AddVote(context.Background(), voteRoundID, voterPlayerID, ownSubmissionID); err == nil {
		t.Fatal("AddVote accepted the voter's own submission")
	}
}

func TestAddVoteRejectsSubmissionFromAnotherRound(t *testing.T) {
	db := openStoreIntegrationDB(t, "cross_round_vote_schema_test")
	seedVoteGame(t, db)

	if err := New(db).AddVote(context.Background(), voteRoundID, voterPlayerID, foreignSubmitID); err == nil {
		t.Fatal("AddVote accepted a submission from another round")
	}
}

func TestAddVoteAcceptsAnotherPlayersSubmissionInRound(t *testing.T) {
	db := openStoreIntegrationDB(t, "valid_vote_schema_test")
	seedVoteGame(t, db)

	if err := New(db).AddVote(context.Background(), voteRoundID, voterPlayerID, otherSubmissionID); err != nil {
		t.Fatalf("AddVote rejected a valid submission: %v", err)
	}
}

func TestRoundResolutionRaceAllowsExactlyOneCommit(t *testing.T) {
	db := openStoreIntegrationDB(t, "round_resolution_race_test")
	seedVoteGame(t, db)
	s := New(db)

	type outcome struct {
		action string
		err    error
	}
	start := make(chan struct{})
	results := make(chan outcome, 2)
	go func() {
		<-start
		results <- outcome{action: "skip", err: s.CompleteRoundAsSkipped(context.Background(), voteMatchID, voteRoundID, leaderPlayerID)}
	}()
	go func() {
		<-start
		results <- outcome{action: "winner", err: s.CompleteRoundWithWinners(
			context.Background(), voteMatchID, voteRoundID, []string{otherPlayerID}, "leader_pick", map[string]any{"submission_ids": []string{otherSubmissionID}},
		)}
	}()
	close(start)

	first, second := <-results, <-results
	outcomes := map[string]error{first.action: first.err, second.action: second.err}
	winner := ""
	for action, err := range outcomes {
		if err == nil {
			if winner != "" {
				t.Fatalf("both round resolutions committed: %#v", outcomes)
			}
			winner = action
			continue
		}
		if !errors.Is(err, ErrRoundNotActive) {
			t.Fatalf("%s resolution error = %v, want ErrRoundNotActive for loser", action, err)
		}
	}
	if winner == "" {
		t.Fatalf("neither round resolution committed: %#v", outcomes)
	}

	var winnerCount, score, skippedEvents, winnerEvents int
	if err := db.QueryRow(`SELECT COUNT(*) FROM round_winners WHERE round_id = $1`, voteRoundID).Scan(&winnerCount); err != nil {
		t.Fatalf("count winners: %v", err)
	}
	if err := db.QueryRow(`SELECT score FROM players WHERE id = $1`, otherPlayerID).Scan(&score); err != nil {
		t.Fatalf("read winner score: %v", err)
	}
	if err := db.QueryRow(`
		SELECT
			COUNT(*) FILTER (WHERE event_type = 'round_skipped'),
			COUNT(*) FILTER (WHERE event_type = 'leader_pick')
		FROM game_events WHERE round_id = $1
	`, voteRoundID).Scan(&skippedEvents, &winnerEvents); err != nil {
		t.Fatalf("count resolution events: %v", err)
	}
	if winner == "skip" {
		if winnerCount != 0 || score != 0 || skippedEvents != 1 || winnerEvents != 0 {
			t.Fatalf("skip won but state is winners=%d score=%d skipped_events=%d winner_events=%d", winnerCount, score, skippedEvents, winnerEvents)
		}
	} else if winnerCount != 1 || score != 1 || skippedEvents != 0 || winnerEvents != 1 {
		t.Fatalf("winner pick won but state is winners=%d score=%d skipped_events=%d winner_events=%d", winnerCount, score, skippedEvents, winnerEvents)
	}
}

func TestVoteBlockedBehindSkipDoesNotCommit(t *testing.T) {
	db := openStoreIntegrationDB(t, "vote_skip_lock_race_test")
	seedVoteGame(t, db)
	ctx := context.Background()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin skip transaction: %v", err)
	}
	defer tx.Rollback()
	var status string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM rounds WHERE id = $1 FOR UPDATE`, voteRoundID).Scan(&status); err != nil {
		t.Fatalf("lock round for skip: %v", err)
	}

	voteResult := make(chan error, 1)
	go func() {
		voteResult <- New(db).AddVote(context.Background(), voteRoundID, voterPlayerID, otherSubmissionID)
	}()
	waitForBlockedRoundLock(t, db)

	if _, err := tx.ExecContext(ctx, `UPDATE rounds SET status = 'completed', ended_at = now() WHERE id = $1`, voteRoundID); err != nil {
		t.Fatalf("complete locked round: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit skipped round: %v", err)
	}
	if err := <-voteResult; !errors.Is(err, ErrRoundNotActive) {
		t.Fatalf("blocked vote error = %v, want ErrRoundNotActive", err)
	}
	var voteCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM round_votes WHERE round_id = $1`, voteRoundID).Scan(&voteCount); err != nil {
		t.Fatalf("count votes: %v", err)
	}
	if voteCount != 0 {
		t.Fatalf("vote committed after skip: count=%d", voteCount)
	}
}

func waitForBlockedRoundLock(t *testing.T, db *sql.DB) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		var blocked bool
		err := db.QueryRow(`
			SELECT EXISTS (
				SELECT 1
				FROM pg_stat_activity
				WHERE datname = current_database()
				  AND pid <> pg_backend_pid()
				  AND wait_event_type = 'Lock'
				  AND query LIKE '%SELECT status FROM rounds WHERE id%FOR UPDATE%'
			)
		`).Scan(&blocked)
		if err != nil {
			t.Fatalf("inspect blocked vote: %v", err)
		}
		if blocked {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("vote did not block on the round lock")
}

func TestListSubmissionsUsesStableAnonymousOrder(t *testing.T) {
	db := openStoreIntegrationDB(t, "anonymous_submission_order_schema_test")
	seedVoteGame(t, db)
	if _, err := db.Exec(`
		UPDATE round_submissions
		SET submitted_at = CASE id
			WHEN $1 THEN now()
			WHEN $2 THEN now() - interval '1 minute'
		END
		WHERE id IN ($1, $2)
	`, ownSubmissionID, otherSubmissionID); err != nil {
		t.Fatalf("set identifying submission times: %v", err)
	}

	submissions, err := New(db).ListSubmissionsForRound(context.Background(), voteRoundID)
	if err != nil {
		t.Fatalf("ListSubmissionsForRound: %v", err)
	}
	if len(submissions) != 2 {
		t.Fatalf("submissions: got %d, want 2", len(submissions))
	}
	if submissions[0].ID != ownSubmissionID || submissions[1].ID != otherSubmissionID {
		t.Fatalf("submission order follows timing: got [%s, %s], want stable UUID order", submissions[0].ID, submissions[1].ID)
	}
}

func seedVoteGame(t *testing.T, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO matches (id, code, status, max_players, card_hand_size, winner_mode, situation_tag_mode)
		VALUES ($1, 'VOTETEST', 'in_progress', 3, 6, 'vote_only', 'any')
	`, voteMatchID); err != nil {
		t.Fatalf("insert match: %v", err)
	}
	players := []struct {
		id        string
		name      string
		joinOrder int
		tokenByte byte
	}{
		{id: voterPlayerID, name: "Voter", joinOrder: 1, tokenByte: 1},
		{id: otherPlayerID, name: "Other", joinOrder: 2, tokenByte: 2},
		{id: leaderPlayerID, name: "Leader", joinOrder: 3, tokenByte: 3},
	}
	for _, player := range players {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO players (id, match_id, display_name, session_token_hash, join_order)
			VALUES ($1, $2, $3, $4, $5)
		`, player.id, voteMatchID, player.name, append(make([]byte, 31), player.tokenByte), player.joinOrder); err != nil {
			t.Fatalf("insert player %s: %v", player.name, err)
		}
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO situations (id, text, is_active) VALUES
		('00000000-0000-0000-0000-000000000021', 'First situation', TRUE),
		('00000000-0000-0000-0000-000000000022', 'Second situation', TRUE)
	`); err != nil {
		t.Fatalf("insert situations: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO memes (id, image_url, is_active) VALUES
		('00000000-0000-0000-0000-000000000031', '/one.jpg', TRUE),
		('00000000-0000-0000-0000-000000000032', '/two.jpg', TRUE),
		('00000000-0000-0000-0000-000000000033', '/three.jpg', TRUE)
	`); err != nil {
		t.Fatalf("insert memes: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO rounds (id, match_id, round_index, leader_player_id, situation_id, status) VALUES
		($1, $3, 1, $4, '00000000-0000-0000-0000-000000000021', 'waiting_for_decision'),
		($2, $3, 2, $4, '00000000-0000-0000-0000-000000000022', 'waiting_for_decision')
	`, voteRoundID, otherRoundID, voteMatchID, leaderPlayerID); err != nil {
		t.Fatalf("insert rounds: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO round_submissions (id, round_id, player_id, meme_id) VALUES
		($1, $4, $5, '00000000-0000-0000-0000-000000000031'),
		($2, $4, $6, '00000000-0000-0000-0000-000000000032'),
		($3, $7, $6, '00000000-0000-0000-0000-000000000033')
	`, ownSubmissionID, otherSubmissionID, foreignSubmitID, voteRoundID, voterPlayerID, otherPlayerID, otherRoundID); err != nil {
		t.Fatalf("insert submissions: %v", err)
	}
}
