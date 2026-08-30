package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// newTestLogger gives us a slog.Logger backed by the same ctxHandler the
// rest of the system uses, but writing to a buffer so the test can decode
// each line.
func newTestLogger(t *testing.T) (*slog.Logger, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	base := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})
	return slog.New(&ctxHandler{inner: base}), &buf
}

func decodeLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimRight(buf.String(), "\n"), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("decode log line %q: %v", line, err)
		}
		out = append(out, m)
	}
	return out
}

func TestCtxHandler_AttachesAllFields(t *testing.T) {
	lg, buf := newTestLogger(t)
	ctx := context.Background()
	ctx = WithRequestID(ctx, "rid-1")
	ctx = WithMatchCode(ctx, "ABCD")
	ctx = WithPlayerID(ctx, "pid-7")

	lg.InfoContext(ctx, "hello")
	lines := decodeLines(t, buf)
	if len(lines) != 1 {
		t.Fatalf("want 1 line, got %d", len(lines))
	}
	for _, k := range []string{"request_id", "match_code", "player_id"} {
		if _, ok := lines[0][k]; !ok {
			t.Errorf("expected key %q in log line, got %v", k, lines[0])
		}
	}
	if got := lines[0]["request_id"]; got != "rid-1" {
		t.Errorf("request_id: got %v, want rid-1", got)
	}
}

func TestCtxHandler_OmitsMissingFields(t *testing.T) {
	lg, buf := newTestLogger(t)
	lg.InfoContext(context.Background(), "no ctx fields")
	lines := decodeLines(t, buf)
	if len(lines) != 1 {
		t.Fatalf("want 1 line, got %d", len(lines))
	}
	for _, k := range []string{"request_id", "match_code", "player_id"} {
		if _, ok := lines[0][k]; ok {
			t.Errorf("did not expect key %q in log line, got %v", k, lines[0])
		}
	}
}

func TestWithHelpers_EmptyValuesAreNoop(t *testing.T) {
	ctx := WithMatchCode(context.Background(), "")
	if v, ok := matchCodeFromContext(ctx); ok || v != "" {
		t.Errorf("WithMatchCode(\"\") should be a no-op, got (%q, %v)", v, ok)
	}
	ctx = WithRequestID(context.Background(), "")
	if v, ok := requestIDFromContext(ctx); ok || v != "" {
		t.Errorf("WithRequestID(\"\") should be a no-op, got (%q, %v)", v, ok)
	}
}

func TestParseLevel(t *testing.T) {
	cases := map[string]slog.Level{
		"debug":   slog.LevelDebug,
		"INFO":    slog.LevelInfo,
		"":        slog.LevelInfo,
		"warn":    slog.LevelWarn,
		"warning": slog.LevelWarn,
		"error":   slog.LevelError,
		"garbage": slog.LevelInfo,
	}
	for input, want := range cases {
		if got := ParseLevel(input); got != want {
			t.Errorf("ParseLevel(%q) = %v, want %v", input, got, want)
		}
	}
}

func TestNewRequestID_FormatAndUniqueness(t *testing.T) {
	a := NewRequestID()
	b := NewRequestID()
	if len(a) != 16 || len(b) != 16 {
		t.Errorf("expected 16 hex chars, got %d / %d", len(a), len(b))
	}
	if a == b {
		t.Errorf("two consecutive IDs should not collide: %s", a)
	}
}

func TestRequestIDMiddleware_GeneratesAndExposesID(t *testing.T) {
	var seen string
	h := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen, _ = requestIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))

	if seen == "" {
		t.Fatal("handler saw empty request id; middleware did not attach to ctx")
	}
	if got := rec.Header().Get(requestIDHeader); got != seen {
		t.Errorf("response header %s = %q, want %q (must echo what handler saw)", requestIDHeader, got, seen)
	}
}

func TestRequestIDMiddleware_HonorsExistingHeader(t *testing.T) {
	var seen string
	h := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen, _ = requestIDFromContext(r.Context())
	}))
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set(requestIDHeader, "upstream-trace-42")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if seen != "upstream-trace-42" {
		t.Errorf("expected upstream id to flow through, got %q", seen)
	}
	if got := rec.Header().Get(requestIDHeader); got != "upstream-trace-42" {
		t.Errorf("response did not echo upstream trace id, got %q", got)
	}
}

func TestRequestIDMiddleware_RejectsUntrustedFormat(t *testing.T) {
	var seen string
	h := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen, _ = requestIDFromContext(r.Context())
	}))
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set(requestIDHeader, strings.Repeat("x", 129))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if seen == strings.Repeat("x", 129) || len(seen) != 16 {
		t.Fatalf("invalid caller request id must be replaced, got %q", seen)
	}
}

func TestAccessLog_LogsResponseLine(t *testing.T) {
	lg, buf := newTestLogger(t)
	prev := slog.Default()
	slog.SetDefault(lg)
	defer slog.SetDefault(prev)

	mw := AccessLog(false, "/health")
	called := false
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("hi"))
	}))

	// Skipped path emits nothing.
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/health", nil))
	if buf.Len() != 0 {
		t.Errorf("AccessLog should skip /health entirely, got: %s", buf.String())
	}

	// Non-skipped path logs status and method.
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/x", nil))
	if !called {
		t.Fatal("inner handler never ran")
	}
	lines := decodeLines(t, buf)
	if len(lines) != 1 {
		t.Fatalf("want 1 access log line, got %d", len(lines))
	}
	rec := lines[0]
	if rec["msg"] != "http_request" {
		t.Errorf("msg: got %v, want http_request", rec["msg"])
	}
	if rec["status"].(float64) != 201 {
		t.Errorf("status: got %v, want 201", rec["status"])
	}
	if rec["method"] != "POST" {
		t.Errorf("method: got %v, want POST", rec["method"])
	}
	if rec["path"] != "/api/x" {
		t.Errorf("path: got %v, want /api/x", rec["path"])
	}
	if _, ok := rec["duration"]; !ok {
		t.Errorf("expected duration in access log, got %v", rec)
	}
}

func TestClientIP_UsesProxyHeaderOnlyWhenTrusted(t *testing.T) {
	cases := []struct {
		name  string
		trust bool
		real  string
		want  string
	}{
		{name: "ignore spoofed header", trust: false, real: "203.0.113.8", want: "192.0.2.10"},
		{name: "trusted proxy", trust: true, real: "203.0.113.8", want: "203.0.113.8"},
		{name: "invalid trusted header", trust: true, real: "not-an-ip", want: "192.0.2.10"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/x", nil)
			req.RemoteAddr = "192.0.2.10:4321"
			req.Header.Set("X-Real-IP", tc.real)
			req.Header.Set("X-Forwarded-For", "198.51.100.99")
			if got := clientIP(req, tc.trust); got != tc.want {
				t.Fatalf("clientIP() = %q, want %q", got, tc.want)
			}
		})
	}
}
