package store

import (
	"context"
	"database/sql"
	"testing"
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
		INSERT INTO situations (id, text) VALUES
		('00000000-0000-0000-0000-000000000021', 'First situation'),
		('00000000-0000-0000-0000-000000000022', 'Second situation')
	`); err != nil {
		t.Fatalf("insert situations: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO memes (id, image_url) VALUES
		('00000000-0000-0000-0000-000000000031', '/one.jpg'),
		('00000000-0000-0000-0000-000000000032', '/two.jpg'),
		('00000000-0000-0000-0000-000000000033', '/three.jpg')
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
