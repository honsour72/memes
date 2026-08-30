package logging

import (
	"bufio"
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"
)

// requestIDHeader is what we both accept (for distributed tracing — clients
// or upstream proxies can set it) and emit on responses.
const requestIDHeader = "X-Request-ID"

// AttachContextToRequest mutates `r` so its context is replaced with `ctx`.
// Handlers use this after enriching the context with WithMatchCode /
// WithPlayerID so middleware running *after* the handler (e.g. AccessLog)
// sees the same enriched context.
//
// This is the standard pattern used by chi/gorilla and is safe — net/http
// hands every handler its own *http.Request value, and middleware up the
// chain holds the same pointer. Tests that pass a literal request need to
// be aware that this mutates.
func AttachContextToRequest(r *http.Request, ctx context.Context) {
	*r = *r.WithContext(ctx)
}

// RequestID middleware ensures every request has an X-Request-ID. If the
// caller (e.g. nginx or a frontend retry harness) already set one, we
// honour it so traces are continuous across hops; otherwise we generate.
//
// The ID is also stashed on the request context so slog calls anywhere
// downstream pick it up via the ctxHandler.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(r.Header.Get(requestIDHeader))
		if !validRequestID(id) {
			id = NewRequestID()
		}
		w.Header().Set(requestIDHeader, id)
		next.ServeHTTP(w, r.WithContext(WithRequestID(r.Context(), id)))
	})
}

func validRequestID(id string) bool {
	if len(id) == 0 || len(id) > 128 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			continue
		}
		switch c {
		case '-', '_', '.', ':', '/':
			continue
		default:
			return false
		}
	}
	return true
}

// AccessLog logs one structured record per HTTP request after the response
// is written: method, path, status, duration, bytes. Skipped paths are not
// logged at all (use for health checks so log volume stays sensible).
//
// We don't log the request *start* — for an HTTP API the response line is
// where status and duration become known anyway, and double-logging wastes
// ingest budget.
func AccessLog(trustProxyHeaders bool, skipPaths ...string) func(http.Handler) http.Handler {
	skip := make(map[string]bool, len(skipPaths))
	for _, p := range skipPaths {
		skip[p] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if skip[r.URL.Path] {
				next.ServeHTTP(w, r)
				return
			}
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			start := time.Now()
			next.ServeHTTP(rec, r)
			slog.LogAttrs(r.Context(), slog.LevelInfo, "http_request",
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", rec.status),
				slog.Int64("bytes", rec.bytes),
				slog.Duration("duration", time.Since(start)),
				slog.String("remote", clientIP(r, trustProxyHeaders)),
			)
		})
	}
}

// statusRecorder captures status code and response size without buffering
// the body. WriteHeader is invoked at most once per response in net/http,
// but we guard with a sentinel anyway so explicit + implicit (Write before
// WriteHeader) calls don't double-count.
type statusRecorder struct {
	http.ResponseWriter
	status      int
	bytes       int64
	wroteHeader bool
}

func (s *statusRecorder) WriteHeader(code int) {
	if !s.wroteHeader {
		s.status = code
		s.wroteHeader = true
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(p []byte) (int, error) {
	if !s.wroteHeader {
		s.wroteHeader = true
	}
	n, err := s.ResponseWriter.Write(p)
	s.bytes += int64(n)
	return n, err
}

// Hijack passes through so this recorder doesn't break WebSocket upgrades.
// gorilla/websocket calls Hijacker on the response writer; without this
// method WS upgrades fail with "response writer doesn't support hijacking".
//
// The recorder's status/bytes counters stop being meaningful after a
// hijack (the connection escapes net/http), so we don't try to track
// anything past this point — the access log line will show the status set
// by the upgrader (typically 101 Switching Protocols).
func (s *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hj, ok := s.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("logging: underlying ResponseWriter does not support Hijacker")
	}
	s.wroteHeader = true
	return hj.Hijack()
}

// clientIP uses X-Real-IP only when the process is explicitly configured to
// trust a reverse proxy. The bundled nginx overwrites that header; direct
// clients cannot spoof log identity when proxy trust is disabled.
func clientIP(r *http.Request, trustProxyHeaders bool) string {
	if trustProxyHeaders {
		if parsed := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); parsed != nil {
			return parsed.String()
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}
