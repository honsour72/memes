// Package logging configures the process-wide structured logger and provides
// a small set of context helpers that auto-attach request_id, match_code,
// and player_id to every slog record emitted while handling an HTTP request.
//
// Usage from the rest of the codebase:
//
//	ctx = logging.WithMatchCode(ctx, code)
//	ctx = logging.WithPlayerID(ctx, playerID)
//	slog.ErrorContext(ctx, "submit failed", "err", err)
//
// The handler set up by Init reads the values back out of ctx and tags them
// on the record, so callers don't have to pass them as attributes every
// time. This keeps Loki / log search useful: every line for a single request
// can be grouped on `request_id` without any manual plumbing in handlers.
package logging

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
)

// Config controls how Init builds the default logger.
type Config struct {
	Level  slog.Level // default: slog.LevelInfo
	Format string     // "json" (default) or "text"
	Output io.Writer  // default: os.Stderr
}

// ParseLevel maps "debug"/"info"/"warn"/"error" (any case) to slog levels.
// Unknown input falls back to info; that's the right default for prod.
func ParseLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// Init wires up slog.Default with a context-aware handler. Call it before
// emitting any logs from main; downstream packages should rely on
// slog.Default (or slog.InfoContext et al) and never construct their own.
func Init(cfg Config) {
	if cfg.Output == nil {
		cfg.Output = os.Stderr
	}
	opts := &slog.HandlerOptions{Level: cfg.Level}
	var base slog.Handler
	if strings.EqualFold(cfg.Format, "text") {
		base = slog.NewTextHandler(cfg.Output, opts)
	} else {
		base = slog.NewJSONHandler(cfg.Output, opts)
	}
	slog.SetDefault(slog.New(&ctxHandler{inner: base}))
}

// ctxHandler decorates the underlying handler so every log record picks up
// the correlation IDs we stashed in context. WithAttrs / WithGroup are
// preserved because slog calls them on the chain when callers do
// `slog.With(...)` or `slog.Group(...)`.
type ctxHandler struct {
	inner slog.Handler
}

func (h *ctxHandler) Enabled(ctx context.Context, l slog.Level) bool {
	return h.inner.Enabled(ctx, l)
}

func (h *ctxHandler) Handle(ctx context.Context, r slog.Record) error {
	if v, ok := requestIDFromContext(ctx); ok {
		r.AddAttrs(slog.String("request_id", v))
	}
	if v, ok := matchCodeFromContext(ctx); ok {
		r.AddAttrs(slog.String("match_code", v))
	}
	if v, ok := playerIDFromContext(ctx); ok {
		r.AddAttrs(slog.String("player_id", v))
	}
	return h.inner.Handle(ctx, r)
}

func (h *ctxHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &ctxHandler{inner: h.inner.WithAttrs(attrs)}
}

func (h *ctxHandler) WithGroup(name string) slog.Handler {
	return &ctxHandler{inner: h.inner.WithGroup(name)}
}

// ─── Context keys & helpers ────────────────────────────────────────────────
//
// Distinct unexported types so keys can't collide with anything else
// stuffed into context by other packages.

type ctxKey int

const (
	keyRequestID ctxKey = iota
	keyMatchCode
	keyPlayerID
)

// WithRequestID stores `id` on the context. Used by the RequestID
// middleware; rarely useful elsewhere.
func WithRequestID(ctx context.Context, id string) context.Context {
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, keyRequestID, id)
}

// WithMatchCode tags the context with a match invite code so subsequent
// slog calls include it. Empty string is a no-op so handlers don't have to
// special-case missing values.
func WithMatchCode(ctx context.Context, code string) context.Context {
	if code == "" {
		return ctx
	}
	return context.WithValue(ctx, keyMatchCode, code)
}

// WithPlayerID tags the context with the acting player's UUID.
func WithPlayerID(ctx context.Context, id string) context.Context {
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, keyPlayerID, id)
}

func requestIDFromContext(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(keyRequestID).(string)
	return v, ok && v != ""
}

func matchCodeFromContext(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(keyMatchCode).(string)
	return v, ok && v != ""
}

func playerIDFromContext(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(keyPlayerID).(string)
	return v, ok && v != ""
}

// NewRequestID returns a 16-hex-char (64-bit) random string. Short enough
// to be greppable in logs, long enough that collisions in a party-game
// session are not a concern.
func NewRequestID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand failure is essentially "the world is on fire";
		// fall back to a placeholder rather than crashing logging.
		return fmt.Sprintf("rand-fail-%x", b)
	}
	return hex.EncodeToString(b[:])
}
