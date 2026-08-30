package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gorilla/websocket"
)

func TestOriginPolicyAllowsOnlySameOrExplicitOrigins(t *testing.T) {
	tests := []struct {
		name       string
		origin     string
		host       string
		forwarded  string
		allowlist  string
		trustProxy bool
		want       bool
	}{
		{name: "no origin", host: "memes.example", want: true},
		{name: "direct same origin", origin: "http://memes.example", host: "memes.example", want: true},
		{name: "https same origin behind trusted proxy", origin: "https://memes.example", host: "memes.example", forwarded: "https", trustProxy: true, want: true},
		{name: "spoofed proto is ignored", origin: "https://memes.example", host: "memes.example", forwarded: "https", want: false},
		{name: "explicit vite origin", origin: "http://127.0.0.1:5173", host: "127.0.0.1:8080", allowlist: "http://127.0.0.1:5173", want: true},
		{name: "foreign origin", origin: "https://evil.example", host: "memes.example", forwarded: "https", trustProxy: true, want: false},
		{name: "host suffix attack", origin: "https://memes.example.evil.example", host: "memes.example", forwarded: "https", trustProxy: true, want: false},
		{name: "userinfo rejected", origin: "https://user@memes.example", host: "memes.example", forwarded: "https", trustProxy: true, want: false},
		{name: "path rejected", origin: "https://memes.example/path", host: "memes.example", forwarded: "https", trustProxy: true, want: false},
		{name: "malformed rejected", origin: "://bad", host: "memes.example", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "http://"+tc.host+"/", nil)
			req.Host = tc.host
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if tc.forwarded != "" {
				req.Header.Set("X-Forwarded-Proto", tc.forwarded)
			}
			if got := NewOriginPolicy(tc.allowlist).Allows(req, tc.trustProxy); got != tc.want {
				t.Fatalf("Allows = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestCORSRejectsForeignOriginAndAllowsConfiguredPreflight(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	app := NewAppWithGame(db).SetAllowedOrigins("http://127.0.0.1:5173")
	foreign := httptest.NewRequest(http.MethodGet, "http://memes.example/api/v1/tags", nil)
	foreign.Header.Set("Origin", "https://evil.example")
	foreignRecorder := httptest.NewRecorder()
	app.Handler().ServeHTTP(foreignRecorder, foreign)
	if foreignRecorder.Code != http.StatusForbidden {
		t.Fatalf("foreign CORS status = %d, want 403", foreignRecorder.Code)
	}
	if got := foreignRecorder.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("foreign CORS reflected origin %q", got)
	}

	preflight := httptest.NewRequest(http.MethodOptions, "http://127.0.0.1:8080/api/v1/matches", nil)
	preflight.Header.Set("Origin", "http://127.0.0.1:5173")
	preflight.Header.Set("Access-Control-Request-Method", http.MethodPost)
	preflightRecorder := httptest.NewRecorder()
	app.Handler().ServeHTTP(preflightRecorder, preflight)
	if preflightRecorder.Code != http.StatusNoContent {
		t.Fatalf("configured preflight status = %d, want 204", preflightRecorder.Code)
	}
	if got := preflightRecorder.Header().Get("Access-Control-Allow-Origin"); got != "http://127.0.0.1:5173" {
		t.Fatalf("configured preflight allow origin = %q", got)
	}
}

func TestWSRejectsForeignOriginBeforeRoomLookup(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	app := NewAppWithGame(db)
	server := httptest.NewServer(app.Handler())
	defer server.Close()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/v1/ws/match/ROOM"
	header := http.Header{"Origin": []string{"https://evil.example"}}
	conn, response, err := websocket.DefaultDialer.Dial(wsURL, header)
	if conn != nil {
		_ = conn.Close()
	}
	if err == nil {
		t.Fatal("foreign websocket origin unexpectedly upgraded")
	}
	if response == nil || response.StatusCode != http.StatusForbidden {
		status := 0
		if response != nil {
			status = response.StatusCode
			_ = response.Body.Close()
		}
		t.Fatalf("foreign websocket status = %d, want 403 (err=%v)", status, err)
	}
	_ = response.Body.Close()
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("foreign websocket reached room lookup: %v", err)
	}
}
