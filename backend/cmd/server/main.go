package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"

	"memes-backend/internal/httpapi"
	"memes-backend/internal/logging"
	"memes-backend/internal/migrate"
	"memes-backend/internal/storage"
	"memes-backend/migrations"
)

func main() {
	_ = godotenv.Load()

	logging.Init(logging.Config{
		Level:  logging.ParseLevel(os.Getenv("LOG_LEVEL")),
		Format: getEnv("LOG_FORMAT", "json"),
	})

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = buildPostgresDSN()
	}

	if dsn == "" {
		slog.Error("DATABASE_URL or DB_* environment variables are required")
		os.Exit(1)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		slog.Error("open db", "err", err)
		os.Exit(1)
	}
	defer db.Close()

	// Connection pool sizing for a small party game: a handful of concurrent
	// WebSocket broadcasts + HTTP handlers. Keep idle low so Postgres doesn't
	// accumulate stale sessions during long matches.
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(1 * time.Hour)

	if err := db.Ping(); err != nil {
		slog.Error("failed to connect to database", "err", err)
		os.Exit(1)
	}

	// Apply pending migrations before serving any traffic. Set
	// DISABLE_AUTO_MIGRATE=true if you need to start the server with a
	// schema you intend to migrate manually (e.g. mid-incident recovery).
	if os.Getenv("DISABLE_AUTO_MIGRATE") == "true" {
		slog.Warn("DISABLE_AUTO_MIGRATE=true — skipping migrations")
	} else {
		migCtx, migCancel := context.WithTimeout(context.Background(), 60*time.Second)
		err := migrate.Apply(migCtx, db, migrations.FS, func(name string) {
			slog.Info("migration applied", "filename", name)
		})
		migCancel()
		if err != nil {
			slog.Error("migrations failed", "err", err)
			os.Exit(1)
		}
	}

	app := httpapi.NewAppWithGame(db)
	app.SetTrustProxyHeaders(os.Getenv("TRUST_PROXY_HEADERS") == "true")
	app.SetAllowedOrigins(os.Getenv("ALLOWED_ORIGINS"))
	expiredMatchTTL := getDurationEnv("UNFINISHED_MATCH_TTL", 24*time.Hour)
	runExpiredMatchCleanup(context.Background(), app, expiredMatchTTL)
	if app.Metrics != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		active, err := app.Store.CountActiveMatches(ctx)
		cancel()
		if err != nil {
			slog.Warn("failed to prime active matches metric", "err", err)
		} else {
			app.Metrics.SetActiveMatches(active)
		}
	}
	app.SuggestionNotifier = httpapi.NewTelegramSuggestionNotifier(
		os.Getenv("TELEGRAM_BOT_TOKEN"),
		os.Getenv("TELEGRAM_CHAT_ID"),
	)

	// Optional admin UI: browser login uses username/password + HttpOnly
	// session cookie. ADMIN_TOKEN remains supported for trusted bot/script
	// calls. With neither configured, admin routes respond 404.
	adminToken := os.Getenv("ADMIN_TOKEN")
	adminUsername := os.Getenv("ADMIN_USERNAME")
	adminPassword := os.Getenv("ADMIN_PASSWORD")
	adminSessionSecret := os.Getenv("ADMIN_SESSION_SECRET")
	if adminSessionSecret == "" && adminToken != "" {
		adminSessionSecret = adminToken
	}
	if adminSessionSecret == "" && adminUsername != "" && adminPassword != "" {
		var err error
		adminSessionSecret, err = randomHex(32)
		if err != nil {
			slog.Error("admin session secret generation", "err", err)
			os.Exit(1)
		}
		slog.Warn("ADMIN_SESSION_SECRET not set; admin browser sessions will expire on backend restart")
	}
	storageDir := getEnv("STORAGE_DIR", "static/uploads/memes")
	diskStorage, err := storage.NewLocalDisk(storageDir, "/static/uploads/memes")
	if err != nil {
		slog.Error("storage init", "err", err)
		os.Exit(1)
	}
	app.WithAdmin(diskStorage, adminToken, adminUsername, adminPassword, adminSessionSecret)
	if adminToken == "" && (adminUsername == "" || adminPassword == "") {
		slog.Info("admin endpoints disabled (ADMIN_TOKEN or ADMIN_USERNAME/ADMIN_PASSWORD not set)")
	} else {
		slog.Info("admin endpoints enabled")
	}

	host := getEnv("HOST_IP", "0.0.0.0")
	port := getEnv("HTTP_PORT", "8080")
	addr := host + ":" + port

	// Middleware chain: RequestID first (so AccessLog and downstream
	// handlers can see the id on context). AccessLog skips /health and the
	// WebSocket route — health is noise, and WS sticks around indefinitely
	// so logging at "request end" would never fire.
	handler := logging.RequestID(
		logging.AccessLog(app.TrustProxyHeaders, "/health")(app.Handler()),
	)

	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	// Run server in a goroutine so we can block on signal handling below.
	serverErr := make(chan error, 1)
	go func() {
		slog.Info("http server starting", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	cleanupCtx, cleanupStop := context.WithCancel(context.Background())
	defer cleanupStop()
	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				runExpiredMatchCleanup(cleanupCtx, app, expiredMatchTTL)
			case <-cleanupCtx.Done():
				return
			}
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-serverErr:
		slog.Error("server error", "err", err)
		os.Exit(1)
	case <-ctx.Done():
		slog.Info("shutdown signal received, draining connections")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Warn("graceful shutdown failed", "err", err)
	}
	slog.Info("backend stopped")
}

func buildPostgresDSN() string {
	host := getEnv("DB_HOST", "localhost")
	port := getEnv("DB_PORT", "5432")
	name := getEnv("DB_NAME", "memes")
	sslMode := getEnv("DB_SSLMODE", "disable")

	user := os.Getenv("DB_USER")
	password := os.Getenv("DB_PASSWORD")

	var auth string
	if user != "" {
		if password != "" {
			auth = fmt.Sprintf("%s:%s@", user, password)
		} else {
			auth = fmt.Sprintf("%s@", user)
		}
	}

	return fmt.Sprintf("postgres://%s%s:%s/%s?sslmode=%s", auth, host, port, name, sslMode)
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}

func getDurationEnv(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		slog.Warn("invalid duration env, using fallback", "key", key, "value", v, "fallback", fallback.String())
		return fallback
	}
	return d
}

func runExpiredMatchCleanup(parent context.Context, app *httpapi.AppWithGame, ttl time.Duration) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	deleted, err := app.Store.DeleteExpiredUnfinishedMatches(ctx, ttl)
	if err != nil {
		slog.Warn("expired match cleanup failed", "err", err)
		return
	}
	if deleted > 0 {
		slog.Info("expired unfinished matches deleted", "count", deleted, "ttl", ttl.String())
	}
	if app.Metrics != nil {
		active, err := app.Store.CountActiveMatches(ctx)
		if err != nil {
			slog.Warn("failed to refresh active matches metric", "err", err)
		} else {
			app.Metrics.SetActiveMatches(active)
		}
	}
}
