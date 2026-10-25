package httpapi

import (
	"bytes"
	"database/sql"
	"database/sql/driver"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestHealth(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	mock.ExpectPing()
	app := NewAppWithGame(db)
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("GET /health: want 200, got %d", w.Code)
	}
	var m map[string]string
	if err := json.NewDecoder(w.Body).Decode(&m); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if m["status"] != "ok" {
		t.Errorf("status: want ok, got %q", m["status"])
	}
	if m["database"] != "ok" {
		t.Errorf("database: want ok, got %q", m["database"])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestHealth_DatabaseDown(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	mock.ExpectPing().WillReturnError(sql.ErrConnDone)

	app := NewAppWithGame(db)
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /health with broken db: want 503, got %d", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestPublicTagsEndpoint(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	rows := sqlmock.NewRows([]string{
		"id", "slug", "label", "applies_to", "is_filterable", "is_safe_default", "requires_explicit_selection", "is_active", "created_at",
	}).AddRow(
		"00000000-0000-0000-0000-000000000001",
		"tech",
		"Tech",
		"both",
		true,
		true,
		false,
		true,
		time.Now(),
	)
	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT id, slug, label, applies_to, is_filterable, is_safe_default, requires_explicit_selection, is_active, created_at FROM tags WHERE 1=1 AND is_active = TRUE AND is_filterable = TRUE ORDER BY label`,
	)).WillReturnRows(rows)

	app := NewAppWithGame(db)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/tags", nil)
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/tags: want 200, got %d, body %q", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("GET /api/v1/tags content-type: want JSON, got %q", ct)
	}
	var body struct {
		Tags []struct {
			Slug                      string `json:"slug"`
			RequiresExplicitSelection bool   `json:"requiresExplicitSelection"`
		} `json:"tags"`
	}
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Tags) != 1 || body.Tags[0].Slug != "tech" {
		t.Fatalf("tags: got %+v", body.Tags)
	}
	if body.Tags[0].RequiresExplicitSelection {
		t.Fatalf("tags: explicit flag should be false, got %+v", body.Tags[0])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestPublicTagsLegacyPathsAreNotRegistered(t *testing.T) {
	for _, path := range []string{"/tags", "/api/tags"} {
		t.Run(path, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("sqlmock: %v", err)
			}
			defer db.Close()

			app := NewAppWithGame(db)
			req := httptest.NewRequest(http.MethodGet, path, nil)
			w := httptest.NewRecorder()
			app.Handler().ServeHTTP(w, req)

			if w.Code != http.StatusNotFound {
				t.Fatalf("GET %s: want 404, got %d, body %q", path, w.Code, w.Body.String())
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("expectations: %v", err)
			}
		})
	}
}

func TestCreateMatch_InvalidJSON(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	app := NewAppWithGame(db)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/matches", bytes.NewBufferString("{"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("POST /api/v1/matches invalid JSON: want 400, got %d", w.Code)
	}
}

func TestCreateMatch_MaxPlayersTooLow(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	app := NewAppWithGame(db)
	body := `{"displayName":"Alice","maxPlayers":1,"cardHandSize":6,"limitType":"situations","situationLimit":15,"winnerMode":"leader_only"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/matches", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("POST /api/v1/matches maxPlayers=1: want 400, got %d", w.Code)
	}
}

func TestCreateMatch_MaxPlayersTooHigh(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	app := NewAppWithGame(db)
	body := `{"displayName":"Alice","maxPlayers":20,"cardHandSize":6,"limitType":"situations","situationLimit":15,"winnerMode":"leader_only"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/matches", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("POST /api/v1/matches maxPlayers=20: want 400, got %d", w.Code)
	}
}

func TestCreateMatch_InvalidWinnerMode(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	app := NewAppWithGame(db)
	body := `{"displayName":"Alice","maxPlayers":4,"cardHandSize":6,"limitType":"situations","situationLimit":15,"winnerMode":"leader_and_vote"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/matches", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("POST /api/v1/matches invalid winnerMode: want 400, got %d", w.Code)
	}
}

func TestCreateMatchRejectsInvalidRoundTimeLimit(t *testing.T) {
	for _, limit := range []int{-1, 1, 601} {
		t.Run(fmt.Sprint(limit), func(t *testing.T) {
			db, _, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			body := fmt.Sprintf(`{"displayName":"Alice","maxPlayers":4,"cardHandSize":6,"limitType":"situations","situationLimit":10,"situationTagMode":"any","roundTimeLimitSeconds":%d}`, limit)
			recorder := httptest.NewRecorder()
			NewAppWithGame(db).Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/matches", strings.NewReader(body)))
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("invalid round time limit %d: status %d, body %s", limit, recorder.Code, recorder.Body.String())
			}
		})
	}
}

func TestCreateMatch_WithSeparateTagModes(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Now()
	mock.ExpectQuery(`SELECT COUNT\(\*\)\s+FROM tags\s+WHERE id = ANY\(\$1::uuid\[\]\).*AND is_filterable = TRUE`).
		WithArgs(`{"tag-meme"}`, "meme").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery(`SELECT COUNT\(\*\)\s+FROM tags\s+WHERE id = ANY\(\$1::uuid\[\]\).*AND is_filterable = TRUE`).
		WithArgs(`{"tag-sit"}`, "situation").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO matches \(code, max_players, card_hand_size, situation_limit, time_limit_seconds, winner_mode, allowed_tag_ids, meme_tag_ids, situation_tag_ids, situation_tag_mode, round_time_limit_seconds\)`).
		WithArgs(sqlmock.AnyArg(), 4, 6, sqlmock.AnyArg(), sqlmock.AnyArg(), "leader_only", sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), "any", 60).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "code", "status", "game_started_at", "host_player_id", "max_players", "card_hand_size",
			"situation_limit", "time_limit_seconds", "winner_mode", "allowed_tag_ids",
			"meme_tag_ids", "situation_tag_ids", "situation_tag_mode", "created_at", "round_time_limit_seconds",
		}).AddRow("match-1", "ABC12345", "waiting_for_players", nil, nil, 4, 6, 10, nil, "leader_only", "{tag-old}", "{tag-meme}", "{tag-sit}", "any", now, 60))
	mock.ExpectQuery(`INSERT INTO players \(match_id, display_name, session_token_hash, join_order\)`).
		WithArgs("match-1", "Alice", byteSliceLength(32), 1).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "match_id", "display_name", "join_order", "score", "is_active", "current_hand_meme_ids", "created_at",
		}).AddRow("player-1", "match-1", "Alice", 1, 0, true, "{}", now))
	mock.ExpectExec(`UPDATE matches SET host_player_id = \$1 WHERE id = \$2`).
		WithArgs("player-1", "match-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	app := NewAppWithGame(db)
	body := `{"displayName":"Alice","maxPlayers":4,"cardHandSize":6,"limitType":"situations","situationLimit":10,"winnerMode":"leader_only","memeTagIds":["tag-meme"],"situationTagIds":["tag-sit"],"situationTagMode":"any"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/matches", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/matches: want 201, got %d body %q", w.Code, w.Body.String())
	}
	var resp struct {
		Match struct {
			MemeTagIDs       []string `json:"memeTagIds"`
			SituationTagMode string   `json:"situationTagMode"`
		} `json:"match"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.Match.MemeTagIDs) != 1 || resp.Match.MemeTagIDs[0] != "tag-meme" || resp.Match.SituationTagMode != "any" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestCreateMatchRejectsHiddenOrIncompatibleSelectedTag(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(`SELECT COUNT\(\*\)\s+FROM tags\s+WHERE id = ANY\(\$1::uuid\[\]\).*AND is_filterable = TRUE`).
		WithArgs(`{"hidden-tag"}`, "meme").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

	app := NewAppWithGame(db)
	body := `{"displayName":"Alice","maxPlayers":4,"cardHandSize":6,"limitType":"situations","situationLimit":10,"winnerMode":"leader_only","memeTagIds":["hidden-tag"],"situationTagMode":"any"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/matches", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("POST /api/v1/matches with hidden tag: want 400, got %d body %q", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestCreateMatch_WithHostSession(t *testing.T) {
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
		WithArgs("match-1", "Alice", byteSliceLength(32), 1).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "match_id", "display_name", "join_order", "score", "is_active", "current_hand_meme_ids", "created_at",
		}).AddRow("player-1", "match-1", "Alice", 1, 0, true, "{}", now))
	mock.ExpectExec(`UPDATE matches SET host_player_id = \$1 WHERE id = \$2`).
		WithArgs("player-1", "match-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	app := NewAppWithGame(db)
	body := `{"displayName":"Alice","maxPlayers":4,"cardHandSize":6,"limitType":"situations","situationLimit":10,"winnerMode":"leader_only","situationTagMode":"any"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/matches", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/matches: got %d body %q, want 201", w.Code, w.Body.String())
	}
	var resp struct {
		Match struct {
			Code string `json:"code"`
		} `json:"match"`
		Player struct {
			ID          string `json:"id"`
			DisplayName string `json:"displayName"`
		} `json:"player"`
		PlayerToken string `json:"playerToken"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	decodedToken, err := base64.RawURLEncoding.DecodeString(resp.PlayerToken)
	if err != nil || len(decodedToken) != 32 {
		t.Fatalf("playerToken is not a 32-byte base64url token: %q, %v", resp.PlayerToken, err)
	}
	if resp.Match.Code != "ABC12345" || resp.Player.ID != "player-1" || resp.Player.DisplayName != "Alice" {
		t.Fatalf("unexpected create response: %+v", resp)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestCreateMatch_EmptyDisplayName(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	app := NewAppWithGame(db)
	body := `{"displayName":"   ","maxPlayers":4,"cardHandSize":6,"limitType":"situations","situationLimit":10,"winnerMode":"leader_only","situationTagMode":"any"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/matches", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("empty displayName: got %d body %q, want 400", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("empty displayName touched database: %v", err)
	}
}

func TestJoinMatch_ReturnsPlayerSession(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Now()
	mock.ExpectQuery(`SELECT id, code, status, game_started_at, host_player_id.*FROM matches WHERE code = \$1`).
		WithArgs("ABC12345").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "code", "status", "game_started_at", "host_player_id", "max_players", "card_hand_size",
			"situation_limit", "time_limit_seconds", "winner_mode", "allowed_tag_ids", "meme_tag_ids",
			"situation_tag_ids", "situation_tag_mode", "created_at", "round_time_limit_seconds",
		}).AddRow("match-1", "ABC12345", "waiting_for_players", nil, "player-1", 4, 6, 10, nil, "leader_only", "{}", "{}", "{}", "any", now, 60))
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT status, max_players,.*FROM matches.*FOR UPDATE`).
		WithArgs("match-1").
		WillReturnRows(sqlmock.NewRows([]string{"status", "max_players", "active_players", "join_order"}).
			AddRow("waiting_for_players", 4, 1, 2))
	mock.ExpectQuery(`INSERT INTO players \(match_id, display_name, session_token_hash, join_order\)`).
		WithArgs("match-1", "Bob", byteSliceLength(32), 2).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "match_id", "display_name", "join_order", "score", "is_active", "current_hand_meme_ids", "created_at",
		}).AddRow("player-2", "match-1", "Bob", 2, 0, true, "{}", now))
	mock.ExpectCommit()

	app := NewAppWithGame(db)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/matches/ABC12345/join", bytes.NewBufferString(`{"displayName":"Bob"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.handleJoinMatch(w, req, "ABC12345")

	if w.Code != http.StatusCreated {
		t.Fatalf("join: got %d body %q, want 201", w.Code, w.Body.String())
	}
	var resp struct {
		Player struct {
			ID string `json:"id"`
		} `json:"player"`
		PlayerToken string `json:"playerToken"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode join response: %v", err)
	}
	decodedToken, err := base64.RawURLEncoding.DecodeString(resp.PlayerToken)
	if err != nil || len(decodedToken) != 32 {
		t.Fatalf("join playerToken is not a 32-byte base64url token: %q, %v", resp.PlayerToken, err)
	}
	if resp.Player.ID != "player-2" {
		t.Fatalf("join player: got %q, want player-2", resp.Player.ID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestJoinMatch_RejectsNewPlayerAfterStart(t *testing.T) {
	for _, status := range []string{"in_progress", "completed"} {
		t.Run(status, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("sqlmock: %v", err)
			}
			defer db.Close()

			now := time.Now()
			mock.ExpectQuery(`SELECT id, code, status, game_started_at, host_player_id.*FROM matches WHERE code = \$1`).
				WithArgs("ABC12345").
				WillReturnRows(sqlmock.NewRows([]string{
					"id", "code", "status", "game_started_at", "host_player_id", "max_players", "card_hand_size",
					"situation_limit", "time_limit_seconds", "winner_mode", "allowed_tag_ids", "meme_tag_ids",
					"situation_tag_ids", "situation_tag_mode", "created_at", "round_time_limit_seconds",
				}).AddRow("match-1", "ABC12345", status, now, "player-1", 4, 6, 10, nil, "leader_only", "{}", "{}", "{}", "any", now, 60))

			app := NewAppWithGame(db)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/matches/ABC12345/join", bytes.NewBufferString(`{"displayName":"Bob"}`))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			app.Handler().ServeHTTP(w, req)

			if w.Code != http.StatusConflict {
				t.Fatalf("join %s match: got %d body %q, want 409", status, w.Code, w.Body.String())
			}
			var resp errorResponse
			if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
				t.Fatalf("decode error response: %v", err)
			}
			if resp.Code != "match_already_started" {
				t.Fatalf("join %s match: error code %q, want match_already_started", status, resp.Code)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("join %s match touched capacity or players: %v", status, err)
			}
		})
	}
}

func TestJoinMatch_FailureDoesNotBroadcast(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(`SELECT id, code, status, game_started_at, host_player_id.*FROM matches WHERE code = \$1`).
		WithArgs("MISSING").
		WillReturnError(sql.ErrNoRows)

	app := NewAppWithGame(db)
	client := app.Hub.Subscribe("MISSING", "")
	defer client.Unsubscribe()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/matches/MISSING/join", bytes.NewBufferString(`{"displayName":"Bob"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("failed join: got %d body %q, want 404", w.Code, w.Body.String())
	}
	select {
	case payload := <-client.SendChan():
		t.Fatalf("failed join broadcast payload %q", payload)
	case <-time.After(100 * time.Millisecond):
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestCreateMatch_InvalidSituationTagMode(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	app := NewAppWithGame(db)
	body := `{"displayName":"Alice","maxPlayers":4,"cardHandSize":6,"limitType":"situations","situationLimit":10,"winnerMode":"leader_only","situationTagMode":"strict"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/matches", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("POST /api/v1/matches invalid situationTagMode: want 400, got %d", w.Code)
	}
}

func TestCreateMatch_OnlySelectedSituationTagsRequireSelection(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	app := NewAppWithGame(db)
	body := `{"displayName":"Alice","maxPlayers":4,"cardHandSize":6,"limitType":"situations","situationLimit":10,"winnerMode":"leader_only","situationTagMode":"only_selected","situationTagIds":[]}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/matches", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("POST /api/v1/matches without selected situation tags: want 400, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "situationTagIds required") {
		t.Fatalf("unexpected response body: %q", w.Body.String())
	}
}

func TestMetricsEndpoint(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	mock.ExpectQuery(`SELECT COUNT\(\*\)\s+FROM matches\s+WHERE status IN \('waiting_for_players', 'in_progress'\)`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))

	app := NewAppWithGame(db)
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("GET /metrics: want 200, got %d", w.Code)
	}
	out := w.Body.String()
	for _, want := range []string{
		"memes_http_requests_total",
		"memes_http_request_duration_seconds",
		"memes_websocket_clients",
		"memes_active_matches 2",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected metrics output to contain %q\n%s", want, out)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestSuggestSituation_CreatesPendingSuggestion(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Now()
	mock.ExpectQuery(`INSERT INTO suggestions \(kind, title, image_url, text, language, notes, tag_ids, submitter_ip_hash\)`).
		WithArgs("situation", nil, nil, "Когда тесты проходят с первого раза", "ru", nil, sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "kind", "title", "image_url", "text", "language", "notes", "tag_ids", "submitter_ip_hash",
			"status", "meme_id", "situation_id", "moderation_note", "created_at", "updated_at", "reviewed_at",
		}).AddRow("sug-1", "situation", nil, nil, "Когда тесты проходят с первого раза", "ru", nil, "{}", "hash", "pending", nil, nil, nil, now, now, nil))

	app := NewAppWithGame(db)
	body := `{"kind":"situation","text":"Когда тесты проходят с первого раза","language":"ru"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/suggestions", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/suggestions situation: want 201, got %d body %q", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestSuggestSituation_RequiresText(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	app := NewAppWithGame(db)
	body := `{"kind":"situation","text":"   "}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/suggestions", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("POST /api/v1/suggestions empty situation: want 400, got %d", w.Code)
	}
}

type byteSliceLength int

func (want byteSliceLength) Match(value driver.Value) bool {
	b, ok := value.([]byte)
	return ok && len(b) == int(want)
}
