package httpapi

import (
	"bytes"
	"database/sql"
	"encoding/json"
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
		"id", "slug", "label", "applies_to", "is_filterable", "is_safe_default", "requires_explicit_selection", "created_at",
	}).AddRow(
		"00000000-0000-0000-0000-000000000001",
		"tech",
		"Tech",
		"both",
		true,
		true,
		false,
		time.Now(),
	)
	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT id, slug, label, applies_to, is_filterable, is_safe_default, requires_explicit_selection, created_at FROM tags WHERE 1=1 AND is_filterable = TRUE ORDER BY label`,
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
	body := `{"maxPlayers":1,"cardHandSize":6,"limitType":"situations","situationLimit":15,"winnerMode":"leader_only"}`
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
	body := `{"maxPlayers":20,"cardHandSize":6,"limitType":"situations","situationLimit":15,"winnerMode":"leader_only"}`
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
	body := `{"maxPlayers":4,"cardHandSize":6,"limitType":"situations","situationLimit":15,"winnerMode":"leader_and_vote"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/matches", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("POST /api/v1/matches invalid winnerMode: want 400, got %d", w.Code)
	}
}

func TestCreateMatch_WithSeparateTagModes(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Now()
	mock.ExpectQuery(`INSERT INTO matches \(code, max_players, card_hand_size, situation_limit, time_limit_seconds, winner_mode, allowed_tag_ids, meme_tag_ids, situation_tag_ids, situation_tag_mode\)`).
		WithArgs(sqlmock.AnyArg(), 4, 6, sqlmock.AnyArg(), sqlmock.AnyArg(), "leader_only", sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), "any").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "code", "status", "game_started_at", "host_player_id", "max_players", "card_hand_size",
			"situation_limit", "time_limit_seconds", "winner_mode", "allowed_tag_ids",
			"meme_tag_ids", "situation_tag_ids", "situation_tag_mode", "created_at",
		}).AddRow("match-1", "ABC12345", "waiting_for_players", nil, nil, 4, 6, 10, nil, "leader_only", "{tag-old}", "{tag-meme}", "{tag-sit}", "any", now))

	app := NewAppWithGame(db)
	body := `{"maxPlayers":4,"cardHandSize":6,"limitType":"situations","situationLimit":10,"winnerMode":"leader_only","memeTagIds":["tag-meme"],"situationTagIds":["tag-sit"],"situationTagMode":"any"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/matches", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/matches: want 201, got %d body %q", w.Code, w.Body.String())
	}
	var resp struct {
		MemeTagIDs       []string `json:"memeTagIds"`
		SituationTagMode string   `json:"situationTagMode"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.MemeTagIDs) != 1 || resp.MemeTagIDs[0] != "tag-meme" || resp.SituationTagMode != "any" {
		t.Fatalf("unexpected response: %+v", resp)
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
	body := `{"maxPlayers":4,"cardHandSize":6,"limitType":"situations","situationLimit":10,"winnerMode":"leader_only","situationTagMode":"strict"}`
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
	body := `{"maxPlayers":4,"cardHandSize":6,"limitType":"situations","situationLimit":10,"winnerMode":"leader_only","situationTagMode":"only_selected","situationTagIds":[]}`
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
