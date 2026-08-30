package httpapi

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestFailureLimiterBlocksAfterThresholdAndExpires(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	clock := func() time.Time { return now }
	limiter := newFailureLimiter(3, time.Minute, 15*time.Minute, clock)

	for i := 0; i < 3; i++ {
		if blocked, _ := limiter.blocked("ip-a"); blocked {
			t.Fatalf("blocked before failure %d", i+1)
		}
		limiter.recordFailure("ip-a")
	}
	if blocked, retry := limiter.blocked("ip-a"); !blocked || retry != 15*time.Minute {
		t.Fatalf("blocked=%t retry=%s, want true and 15m", blocked, retry)
	}
	if blocked, _ := limiter.blocked("ip-b"); blocked {
		t.Fatal("failure bucket leaked to another IP")
	}
	now = now.Add(15 * time.Minute)
	if blocked, _ := limiter.blocked("ip-a"); blocked {
		t.Fatal("failure block did not expire")
	}
}

func TestAttemptLimiterAllowsThresholdAndRejectsNextAttempt(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	clock := func() time.Time { return now }
	limiter := newAttemptLimiter(30, time.Minute, clock)

	for i := 0; i < 30; i++ {
		if allowed, _ := limiter.allow("ip-a"); !allowed {
			t.Fatalf("attempt %d was blocked early", i+1)
		}
	}
	if allowed, retry := limiter.allow("ip-a"); allowed || retry != time.Minute {
		t.Fatalf("31st attempt allowed=%t retry=%s, want false and 1m", allowed, retry)
	}
	if allowed, _ := limiter.allow("ip-b"); !allowed {
		t.Fatal("attempt bucket leaked to another IP")
	}
	now = now.Add(time.Minute)
	if allowed, _ := limiter.allow("ip-a"); !allowed {
		t.Fatal("attempt window did not reset")
	}
}

func TestClientIPTrustsOnlyValidRealIPWhenEnabled(t *testing.T) {
	tests := []struct {
		name      string
		trust     bool
		realIP    string
		forwarded string
		remote    string
		want      string
	}{
		{name: "direct client", remote: "192.0.2.10:4321", want: "192.0.2.10"},
		{name: "untrusted header", realIP: "203.0.113.5", remote: "192.0.2.10:4321", want: "192.0.2.10"},
		{name: "trusted real ip", trust: true, realIP: "203.0.113.5", remote: "192.0.2.10:4321", want: "203.0.113.5"},
		{name: "invalid real ip", trust: true, realIP: "attacker", remote: "192.0.2.10:4321", want: "192.0.2.10"},
		{name: "forwarded for ignored", trust: true, forwarded: "203.0.113.9", remote: "192.0.2.10:4321", want: "192.0.2.10"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tc.remote
			req.Header.Set("X-Real-IP", tc.realIP)
			req.Header.Set("X-Forwarded-For", tc.forwarded)
			if got := requestClientIP(req, tc.trust); got != tc.want {
				t.Fatalf("requestClientIP = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestUnknownRoomFailuresAreRateLimitedButKnownRoomIsNotAFailure(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	app := NewAppWithGame(db)
	app.RoomProbeLimiter = newFailureLimiter(2, time.Minute, 15*time.Minute, time.Now)
	remote := "203.0.113.10:4321"

	expectUnknownRoom := func() {
		mock.ExpectQuery(`FROM matches WHERE code = \$1`).
			WithArgs("UNKNOWN").
			WillReturnError(sql.ErrNoRows)
	}
	expectUnknownRoom()
	assertRoomRequestStatus(t, app, http.MethodGet, "/api/v1/matches/UNKNOWN", "", remote, http.StatusNotFound)

	expectMatchByCode(mock, "ROOM", "match-1", "host-1", "waiting_for_players")
	mock.ExpectQuery(`FROM players WHERE match_id = \$1 ORDER BY join_order`).
		WithArgs("match-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "match_id", "display_name", "join_order", "score", "is_active", "current_hand_meme_ids", "created_at",
		}))
	mock.ExpectQuery(`FROM rounds r`).WithArgs("match-1").WillReturnError(sql.ErrNoRows)
	assertRoomRequestStatus(t, app, http.MethodGet, "/api/v1/matches/ROOM", "", remote, http.StatusOK)

	expectUnknownRoom()
	assertRoomRequestStatus(t, app, http.MethodGet, "/api/v1/matches/UNKNOWN", "", remote, http.StatusNotFound)
	assertRoomRequestStatus(t, app, http.MethodGet, "/api/v1/matches/UNKNOWN", "", remote, http.StatusTooManyRequests)

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestJoinAttemptsAreRateLimitedBeforeDatabaseLookup(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	app := NewAppWithGame(db)
	app.JoinLimiter = newAttemptLimiter(2, time.Minute, time.Now)
	app.RoomProbeLimiter = newFailureLimiter(100, time.Minute, 15*time.Minute, time.Now)
	for i, want := range []int{http.StatusNotFound, http.StatusNotFound, http.StatusTooManyRequests} {
		if i < 2 {
			mock.ExpectQuery(`FROM matches WHERE code = \$1`).
				WithArgs("UNKNOWN").
				WillReturnError(sql.ErrNoRows)
		}
		assertRoomRequestStatus(t, app, http.MethodPost, "/api/v1/matches/UNKNOWN/join", `{"displayName":"Alice"}`, "203.0.113.20:4321", want)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("rate-limited join touched database: %v", err)
	}
}

func assertRoomRequestStatus(t *testing.T, app *AppWithGame, method, path, body, remote string, want int) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = remote
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	app.Handler().ServeHTTP(recorder, req)
	if recorder.Code != want {
		t.Fatalf("%s %s: got %d body %q, want %d", method, path, recorder.Code, recorder.Body.String(), want)
	}
	if want == http.StatusTooManyRequests {
		if recorder.Header().Get("Retry-After") == "" {
			t.Fatal("429 response has no Retry-After header")
		}
		var response errorResponse
		if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
			t.Fatalf("decode rate limit response: %v", err)
		}
		if response.Code != "rate_limited" {
			t.Fatalf("rate limit code = %q, want rate_limited", response.Code)
		}
	}
}
