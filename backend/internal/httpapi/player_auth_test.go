package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"memes-backend/internal/playersession"
	"memes-backend/internal/store"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestBearerToken(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   string
		ok     bool
	}{
		{name: "valid", header: "Bearer valid-token", want: "valid-token", ok: true},
		{name: "lowercase scheme", header: "bearer lowercase", want: "lowercase", ok: true},
		{name: "absent", header: "", ok: false},
		{name: "wrong scheme", header: "Basic abc", ok: false},
		{name: "multiple values", header: "Bearer one two", ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			got, err := bearerToken(req)
			if (err == nil) != tt.ok {
				t.Fatalf("bearerToken(%q): token=%q err=%v, want ok=%v", tt.header, got, err, tt.ok)
			}
			if got != tt.want {
				t.Fatalf("bearerToken(%q): got %q, want %q", tt.header, got, tt.want)
			}
		})
	}
}

func TestPlayerImpersonation_PublicIDCannotAuthorizeMutation(t *testing.T) {
	tests := []struct {
		name string
		path string
		body string
	}{
		{name: "start", path: "/api/v1/matches/ROOM/start"},
		{name: "submit", path: "/api/v1/matches/ROOM/rounds/current/submit", body: `{"memeId":"meme-1"}`},
		{name: "vote", path: "/api/v1/matches/ROOM/rounds/current/vote", body: `{"submissionId":"submission-1"}`},
		{name: "leave", path: "/api/v1/matches/ROOM/leave"},
		{name: "kick", path: "/api/v1/matches/ROOM/players/victim-player/kick"},
		{name: "skip", path: "/api/v1/matches/ROOM/rounds/current/skip"},
		{name: "leader pick", path: "/api/v1/matches/ROOM/rounds/current/leader-pick", body: `{"submissionIds":["submission-1"]}`},
		{name: "rate", path: "/api/v1/matches/ROOM/rounds/ratings", body: `{"situationId":"situation-1","rating":5}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("sqlmock: %v", err)
			}
			defer db.Close()

			app := NewAppWithGame(db)
			req := httptest.NewRequest(http.MethodPost, tt.path, strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Player-ID", "victim-player")
			w := httptest.NewRecorder()
			app.Handler().ServeHTTP(w, req)

			if w.Code != http.StatusUnauthorized {
				t.Fatalf("spoofed X-Player-ID: got %d body %q, want 401", w.Code, w.Body.String())
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("unauthenticated request touched database: %v", err)
			}
		})
	}
}

func TestPlayerImpersonation_QueryPlayerIDDoesNotExposeHand(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	expectMatchByCode(mock, "ROOM", "match-1", "host-1", "in_progress")
	mock.ExpectQuery(`FROM players WHERE match_id = \$1 ORDER BY join_order`).
		WithArgs("match-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "match_id", "display_name", "join_order", "score", "is_active", "current_hand_meme_ids", "created_at",
		}).AddRow("victim-player", "match-1", "Victim", 1, 0, true, "{secret-meme}", time.Now()))
	expectCurrentRound(mock, "match-1", "leader-2", "waiting_for_submissions")
	mock.ExpectQuery(`FROM round_submissions rs`).
		WithArgs("round-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "round_id", "player_id", "meme_id", "submitted_at", "display_name", "title", "image_url",
		}))

	app := NewAppWithGame(db)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/matches/ROOM?playerId=victim-player", nil)
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("public state: got %d body %q, want 200", w.Code, w.Body.String())
	}
	var body map[string]json.RawMessage
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode state: %v", err)
	}
	if _, exposed := body["myHand"]; exposed {
		t.Fatalf("public query-string identity exposed myHand: %s", w.Body.String())
	}
	var match struct {
		HostPlayerID string `json:"hostPlayerId"`
	}
	if err := json.Unmarshal(body["match"], &match); err != nil {
		t.Fatalf("decode match state: %v", err)
	}
	if match.HostPlayerID != "host-1" {
		t.Fatalf("hostPlayerId: got %q, want host-1", match.HostPlayerID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestPlayerImpersonation_TokenIdentityWinsOverPublicID(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		body       string
		wantStatus int
		winnerMode string
		prepare    func(sqlmock.Sqlmock, string)
	}{
		{
			name:       "submit",
			path:       "/api/v1/matches/ROOM/rounds/current/submit",
			body:       `{"memeId":"meme-1"}`,
			wantStatus: http.StatusInternalServerError,
			prepare: func(mock sqlmock.Sqlmock, playerID string) {
				expectCurrentRound(mock, "match-1", "leader-2", "waiting_for_submissions")
				expectRoundByID(mock, "round-1", "match-1", "leader-2", "waiting_for_submissions")
				mock.ExpectQuery(`FROM players WHERE id = \$1`).WithArgs(playerID).WillReturnError(sql.ErrConnDone)
			},
		},
		{
			name:       "vote",
			path:       "/api/v1/matches/ROOM/rounds/current/vote",
			body:       `{"submissionId":"submission-1"}`,
			wantStatus: http.StatusInternalServerError,
			winnerMode: "vote_only",
			prepare: func(mock sqlmock.Sqlmock, playerID string) {
				expectCurrentRound(mock, "match-1", "leader-2", "waiting_for_decision")
				mock.ExpectBegin().WillReturnError(sql.ErrConnDone)
			},
		},
		{
			name:       "leave",
			path:       "/api/v1/matches/ROOM/leave",
			wantStatus: http.StatusInternalServerError,
			prepare: func(mock sqlmock.Sqlmock, playerID string) {
				mock.ExpectQuery(`FROM players WHERE id = \$1`).WithArgs(playerID).WillReturnError(sql.ErrConnDone)
			},
		},
		{
			name:       "rate",
			path:       "/api/v1/matches/ROOM/rounds/ratings",
			body:       `{"situationId":"situation-1","rating":5}`,
			wantStatus: http.StatusInternalServerError,
			prepare: func(mock sqlmock.Sqlmock, playerID string) {
				mock.ExpectExec(`INSERT INTO situation_ratings`).
					WithArgs("situation-1", "match-1", playerID, 5).
					WillReturnError(sql.ErrConnDone)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("sqlmock: %v", err)
			}
			defer db.Close()
			raw, hash := mustPlayerSession(t)
			const authenticatedPlayerID = "token-player"
			winnerMode := tt.winnerMode
			if winnerMode == "" {
				winnerMode = "leader_only"
			}
			expectMatchByCodeWithWinnerMode(mock, "ROOM", "match-1", "host-1", "in_progress", winnerMode)
			expectPlayerByToken(mock, hash, authenticatedPlayerID, "match-1", true)
			tt.prepare(mock, authenticatedPlayerID)

			app := NewAppWithGame(db)
			req := httptest.NewRequest(http.MethodPost, tt.path, strings.NewReader(tt.body))
			req.Header.Set("Authorization", "Bearer "+raw)
			req.Header.Set("X-Player-ID", "victim-player")
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			app.Handler().ServeHTTP(w, req)
			if w.Code != tt.wantStatus {
				t.Fatalf("got %d body %q, want %d", w.Code, w.Body.String(), tt.wantStatus)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("action did not use token identity: %v", err)
			}
		})
	}
}

func TestCrossMatchToken(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	raw, hash := mustPlayerSession(t)

	expectMatchByCode(mock, "ROOM-A", "match-a", "host-a", "waiting_for_players")
	expectPlayerByToken(mock, hash, "player-b", "match-b", true)
	app := NewAppWithGame(db)
	_, _, authErr := app.authenticateToken(context.Background(), "ROOM-A", raw, true)
	if authErr == nil || authErr.Status != http.StatusForbidden {
		t.Fatalf("cross-match token: got %+v, want 403", authErr)
	}
	if strings.Contains(authErr.Message, raw) {
		t.Fatalf("authentication error leaked raw token: %q", authErr.Message)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestPlayerAuthorization_UnknownAndInactiveTokens(t *testing.T) {
	t.Run("unknown", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
		defer db.Close()
		raw, hash := mustPlayerSession(t)
		expectMatchByCode(mock, "ROOM", "match-1", "host-1", "waiting_for_players")
		mock.ExpectQuery(`FROM players WHERE session_token_hash = \$1`).
			WithArgs(hash).
			WillReturnError(sql.ErrNoRows)

		app := NewAppWithGame(db)
		_, _, authErr := app.authenticateToken(context.Background(), "ROOM", raw, true)
		if authErr == nil || authErr.Status != http.StatusUnauthorized {
			t.Fatalf("unknown token: got %+v, want 401", authErr)
		}
		if strings.Contains(authErr.Message, raw) {
			t.Fatalf("authentication error leaked raw token: %q", authErr.Message)
		}
	})

	t.Run("inactive", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
		defer db.Close()
		raw, hash := mustPlayerSession(t)
		expectMatchByCode(mock, "ROOM", "match-1", "host-1", "waiting_for_players")
		expectPlayerByToken(mock, hash, "player-1", "match-1", false)

		app := NewAppWithGame(db)
		_, _, authErr := app.authenticateToken(context.Background(), "ROOM", raw, true)
		if authErr == nil || authErr.Status != http.StatusForbidden {
			t.Fatalf("inactive token: got %+v, want 403", authErr)
		}
		if strings.Contains(authErr.Message, raw) {
			t.Fatalf("authentication error leaked raw token: %q", authErr.Message)
		}
	})
}

func TestHostAuthorization(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		playerID   string
		hostID     string
		wantStatus int
		prepare    func(sqlmock.Sqlmock)
	}{
		{name: "non-host cannot start", path: "/api/v1/matches/ROOM/start", playerID: "guest-2", hostID: "host-1", wantStatus: http.StatusForbidden},
		{name: "host reaches start validation", path: "/api/v1/matches/ROOM/start", playerID: "host-1", hostID: "host-1", wantStatus: http.StatusBadRequest, prepare: func(mock sqlmock.Sqlmock) {
			mock.ExpectQuery(`SELECT COUNT\(\*\) FROM players WHERE match_id = \$1 AND is_active = TRUE`).WithArgs("match-1").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		}},
		{name: "non-host cannot kick", path: "/api/v1/matches/ROOM/players/target-3/kick", playerID: "guest-2", hostID: "host-1", wantStatus: http.StatusForbidden},
		{name: "host cannot use kick as leave", path: "/api/v1/matches/ROOM/players/host-1/kick", playerID: "host-1", hostID: "host-1", wantStatus: http.StatusBadRequest},
		{name: "non-host cannot skip", path: "/api/v1/matches/ROOM/rounds/current/skip", playerID: "guest-2", hostID: "host-1", wantStatus: http.StatusForbidden},
		{name: "host reaches skip validation", path: "/api/v1/matches/ROOM/rounds/current/skip", playerID: "host-1", hostID: "host-1", wantStatus: http.StatusBadRequest, prepare: func(mock sqlmock.Sqlmock) {
			mock.ExpectQuery(`FROM rounds r`).WithArgs("match-1").WillReturnError(sql.ErrNoRows)
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("sqlmock: %v", err)
			}
			defer db.Close()
			raw, hash := mustPlayerSession(t)
			expectMatchByCode(mock, "ROOM", "match-1", tt.hostID, "waiting_for_players")
			expectPlayerByToken(mock, hash, tt.playerID, "match-1", true)
			if tt.prepare != nil {
				tt.prepare(mock)
			}

			app := NewAppWithGame(db)
			req := httptest.NewRequest(http.MethodPost, tt.path, nil)
			req.Header.Set("Authorization", "Bearer "+raw)
			req.Header.Set("X-Player-ID", map[bool]string{true: "guest-2", false: "host-1"}[tt.playerID == tt.hostID])
			w := httptest.NewRecorder()
			app.Handler().ServeHTTP(w, req)
			if w.Code != tt.wantStatus {
				t.Fatalf("got %d body %q, want %d", w.Code, w.Body.String(), tt.wantStatus)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("expectations: %v", err)
			}
		})
	}
}

func TestLeaderAuthorization(t *testing.T) {
	tests := []struct {
		name       string
		playerID   string
		hostID     string
		leaderID   string
		wantStatus int
	}{
		{name: "round leader may pick", playerID: "leader-2", hostID: "host-1", leaderID: "leader-2", wantStatus: http.StatusBadRequest},
		{name: "host is not automatically round leader", playerID: "host-1", hostID: "host-1", leaderID: "leader-2", wantStatus: http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("sqlmock: %v", err)
			}
			defer db.Close()
			raw, hash := mustPlayerSession(t)
			expectMatchByCode(mock, "ROOM", "match-1", tt.hostID, "in_progress")
			expectPlayerByToken(mock, hash, tt.playerID, "match-1", true)
			expectCurrentRound(mock, "match-1", tt.leaderID, "waiting_for_decision")

			app := NewAppWithGame(db)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/matches/ROOM/rounds/current/leader-pick", bytes.NewBufferString(`{"submissionIds":[]}`))
			req.Header.Set("Authorization", "Bearer "+raw)
			req.Header.Set("X-Player-ID", map[bool]string{true: "host-1", false: "leader-2"}[tt.playerID == tt.leaderID])
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			app.Handler().ServeHTTP(w, req)
			if w.Code != tt.wantStatus {
				t.Fatalf("got %d body %q, want %d", w.Code, w.Body.String(), tt.wantStatus)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("expectations: %v", err)
			}
		})
	}
}

func TestHostAuthorization_LeaveWaitingLobbyTransfersHostWithoutCompletingMatch(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(`FROM players WHERE id = \$1`).
		WithArgs("host-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "match_id", "display_name", "join_order", "score", "is_active", "current_hand_meme_ids", "created_at",
		}).AddRow("host-1", "match-1", "Host", 1, 0, true, "{}", time.Now()))
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT host_player_id FROM matches WHERE id = \$1 FOR UPDATE`).
		WithArgs("match-1").
		WillReturnRows(sqlmock.NewRows([]string{"host_player_id"}).AddRow("host-1"))
	mock.ExpectExec(`UPDATE players SET is_active = FALSE WHERE id = \$1 AND match_id = \$2`).
		WithArgs("host-1", "match-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT id FROM players .*ORDER BY join_order LIMIT 1 FOR UPDATE`).
		WithArgs("match-1").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("guest-2"))
	mock.ExpectExec(`UPDATE matches SET host_player_id = \$1, updated_at = now\(\) WHERE id = \$2`).
		WithArgs("guest-2", "match-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectExec(`INSERT INTO game_events`).
		WithArgs("match-1", nil, "host-1", "player_left", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(`FROM players WHERE match_id = \$1 ORDER BY join_order`).
		WithArgs("match-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "match_id", "display_name", "join_order", "score", "is_active", "current_hand_meme_ids", "created_at",
		}).AddRow("guest-2", "match-1", "Guest", 2, 0, true, "{}", time.Now()))

	app := NewAppWithGame(db)
	m := &store.Match{ID: "match-1", Code: "ROOM", Status: "waiting_for_players"}
	if err := app.deactivatePlayer(context.Background(), m, "host-1", "host-1"); err != nil {
		t.Fatalf("host leave in waiting lobby: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("waiting lobby was completed or host transfer was incomplete: %v", err)
	}
}

func TestVoteReturnsInvalidTargetCodeForOwnSubmission(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	raw, hash := mustPlayerSession(t)
	expectMatchByCodeWithWinnerMode(mock, "ROOM", "match-1", "host-1", "in_progress", "vote_only")
	expectPlayerByToken(mock, hash, "player-1", "match-1", true)
	expectCurrentRound(mock, "match-1", "leader-2", "waiting_for_decision")
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT status FROM rounds WHERE id = \$1 FOR UPDATE`).
		WithArgs("round-1").
		WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow("waiting_for_decision"))
	mock.ExpectExec(`INSERT INTO round_votes`).
		WithArgs("round-1", "player-1", "submission-1").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectRollback()

	app := NewAppWithGame(db)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/matches/ROOM/rounds/current/vote", bytes.NewBufferString(`{"submissionId":"submission-1"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+raw)
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid vote target: got %d body %q, want 400", w.Code, w.Body.String())
	}
	var resp errorResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode invalid vote response: %v", err)
	}
	if resp.Code != "invalid_vote_target" {
		t.Fatalf("invalid vote target code: got %q, want invalid_vote_target", resp.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestSubmitReturnsAlreadySubmittedConflictCode(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	raw, hash := mustPlayerSession(t)
	expectMatchByCode(mock, "ROOM", "match-1", "host-1", "in_progress")
	expectPlayerByToken(mock, hash, "player-1", "match-1", true)
	expectCurrentRound(mock, "match-1", "leader-2", "waiting_for_submissions")
	expectRoundByID(mock, "round-1", "match-1", "leader-2", "waiting_for_submissions")
	mock.ExpectQuery(`FROM players WHERE id = \$1`).
		WithArgs("player-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "match_id", "display_name", "join_order", "score", "is_active", "current_hand_meme_ids", "created_at",
		}).AddRow("player-1", "match-1", "Alice", 2, 0, true, "{meme-1,meme-2}", time.Now()))
	mock.ExpectQuery(`SELECT DISTINCT rs.meme_id`).
		WithArgs("match-1").
		WillReturnRows(sqlmock.NewRows([]string{"meme_id"}))
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT status FROM rounds WHERE id = \$1 AND match_id = \$2 FOR UPDATE`).
		WithArgs("round-1", "match-1").
		WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow("waiting_for_submissions"))
	mock.ExpectExec(`INSERT INTO round_submissions`).
		WithArgs("round-1", "player-1", "meme-2").
		WillReturnError(&pgconn.PgError{
			Code:           "23505",
			ConstraintName: "round_submissions_round_id_player_id_key",
		})
	mock.ExpectRollback()

	app := NewAppWithGame(db)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/matches/ROOM/rounds/current/submit", bytes.NewBufferString(`{"memeId":"meme-2"}`))
	req.Header.Set("Authorization", "Bearer "+raw)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusConflict {
		t.Fatalf("submit conflict: got %d body %q, want 409", w.Code, w.Body.String())
	}
	var resp errorResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode submit conflict: %v", err)
	}
	if resp.Code != "already_submitted" {
		t.Fatalf("submit conflict code = %q, want already_submitted", resp.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestLeaderPickRejectsMultipleSubmissionIDs(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	raw, hash := mustPlayerSession(t)
	expectMatchByCode(mock, "ROOM", "match-1", "host-1", "in_progress")
	expectPlayerByToken(mock, hash, "leader-2", "match-1", true)
	expectCurrentRound(mock, "match-1", "leader-2", "waiting_for_decision")

	app := NewAppWithGame(db)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/matches/ROOM/rounds/current/leader-pick", bytes.NewBufferString(`{"submissionIds":["submission-1","submission-2"]}`))
	req.Header.Set("Authorization", "Bearer "+raw)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("multiple leader winners: got %d body %q, want 400", w.Code, w.Body.String())
	}
	var resp errorResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode multiple winner response: %v", err)
	}
	if resp.Code != "single_winner_required" {
		t.Fatalf("multiple winner code = %q, want single_winner_required", resp.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("multiple winner request touched resolution state: %v", err)
	}
}

func TestVoteReturnsAlreadyVotedConflictCode(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	raw, hash := mustPlayerSession(t)
	expectMatchByCodeWithWinnerMode(mock, "ROOM", "match-1", "host-1", "in_progress", "vote_only")
	expectPlayerByToken(mock, hash, "player-1", "match-1", true)
	expectCurrentRound(mock, "match-1", "leader-2", "waiting_for_decision")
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

	app := NewAppWithGame(db)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/matches/ROOM/rounds/current/vote", bytes.NewBufferString(`{"submissionId":"submission-2"}`))
	req.Header.Set("Authorization", "Bearer "+raw)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusConflict {
		t.Fatalf("repeat vote: got %d body %q, want 409", w.Code, w.Body.String())
	}
	var resp errorResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode repeat vote response: %v", err)
	}
	if resp.Code != "already_voted" {
		t.Fatalf("repeat vote code = %q, want already_voted", resp.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func mustPlayerSession(t *testing.T) (string, []byte) {
	t.Helper()
	raw, hash, err := playersession.New()
	if err != nil {
		t.Fatalf("playersession.New: %v", err)
	}
	return raw, hash
}

func expectMatchByCode(mock sqlmock.Sqlmock, code, matchID, hostID, status string) {
	expectMatchByCodeWithWinnerMode(mock, code, matchID, hostID, status, "leader_only")
}

func expectMatchByCodeWithWinnerMode(mock sqlmock.Sqlmock, code, matchID, hostID, status, winnerMode string) {
	mock.ExpectQuery(`SELECT id, code, status, game_started_at, host_player_id.*FROM matches WHERE code = \$1`).
		WithArgs(code).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "code", "status", "game_started_at", "host_player_id", "max_players", "card_hand_size",
			"situation_limit", "time_limit_seconds", "winner_mode", "allowed_tag_ids", "meme_tag_ids",
			"situation_tag_ids", "situation_tag_mode", "created_at", "round_time_limit_seconds",
		}).AddRow(matchID, code, status, nil, hostID, 4, 6, 10, nil, winnerMode, "{}", "{}", "{}", "any", time.Now(), 60))
}

func expectPlayerByToken(mock sqlmock.Sqlmock, hash []byte, playerID, matchID string, active bool) {
	mock.ExpectQuery(`FROM players WHERE session_token_hash = \$1`).
		WithArgs(hash).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "match_id", "display_name", "join_order", "score", "is_active", "current_hand_meme_ids", "created_at",
		}).AddRow(playerID, matchID, "Player", 1, 0, active, "{}", time.Now()))
}

func expectCurrentRound(mock sqlmock.Sqlmock, matchID, leaderID, status string) {
	mock.ExpectQuery(`FROM rounds r`).
		WithArgs(matchID).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "match_id", "round_index", "leader_player_id", "situation_id", "status", "started_at", "ended_at", "winner_mode_override", "created_at", "text",
		}).AddRow("round-1", matchID, 1, leaderID, "situation-1", status, time.Now(), nil, nil, time.Now(), "Situation"))
}

func expectRoundByID(mock sqlmock.Sqlmock, roundID, matchID, leaderID, status string) {
	mock.ExpectQuery(`FROM rounds r JOIN situations s ON s.id = r.situation_id WHERE r.id = \$1`).
		WithArgs(roundID).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "match_id", "round_index", "leader_player_id", "situation_id", "status", "started_at", "ended_at", "winner_mode_override", "created_at", "text",
		}).AddRow(roundID, matchID, 1, leaderID, "situation-1", status, time.Now(), nil, nil, time.Now(), "Situation"))
}
