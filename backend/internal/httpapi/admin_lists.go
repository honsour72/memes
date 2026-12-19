package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func adminPage(w http.ResponseWriter, r *http.Request, defaultLimit, maxLimit int) (limit, offset int, ok bool) {
	q := r.URL.Query()
	limit = defaultLimit
	var err error
	if q.Has("limit") {
		limit, err = strconv.Atoi(q.Get("limit"))
	}
	if err == nil && q.Has("offset") {
		offset, err = strconv.Atoi(q.Get("offset"))
	}
	if err != nil || limit < 1 || limit > maxLimit || offset < 0 {
		writeError(w, http.StatusBadRequest, "Некорректные параметры страницы")
		return 0, 0, false
	}
	return limit, offset, true
}

func catalogStatus(w http.ResponseWriter, r *http.Request) (*bool, bool) {
	switch r.URL.Query().Get("status") {
	case "", "all":
		return nil, true
	case "active", "hidden":
		active := r.URL.Query().Get("status") == "active"
		return &active, true
	default:
		writeError(w, http.StatusBadRequest, "Неизвестный статус")
		return nil, false
	}
}

func (a *Admin) handleGames(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	limit, offset, ok := adminPage(w, r, 20, 100)
	if !ok {
		return
	}
	q := r.URL.Query()
	days := 0
	switch q.Get("period") {
	case "7":
		days = 7
	case "30":
		days = 30
	case "all", "":
	default:
		writeError(w, 400, "Неизвестный период")
		return
	}
	status := q.Get("status")
	switch status {
	case "", "completed", "in_progress", "waiting_for_players":
	default:
		writeError(w, 400, "Неизвестный статус")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	report, err := a.Store.AdminGames(ctx, days, status, strings.TrimSpace(q.Get("q")), limit, offset)
	if err != nil {
		slog.ErrorContext(ctx, "admin games", "err", err)
		writeError(w, 500, "Не удалось загрузить статистику игр")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, report)
}
