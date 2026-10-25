package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"memes-backend/internal/logging"
	"memes-backend/internal/playersession"
	"memes-backend/internal/store"
)

type App struct {
	Store             *store.Store
	RoomProbeLimiter  *failureLimiter
	JoinLimiter       *attemptLimiter
	TrustProxyHeaders bool
	OriginPolicy      OriginPolicy
}

const apiV1Prefix = "/api/v1"

func NewApp(db *sql.DB) *App {
	return &App{
		Store:            store.New(db),
		RoomProbeLimiter: newFailureLimiter(30, time.Minute, 15*time.Minute, time.Now),
		JoinLimiter:      newAttemptLimiter(30, time.Minute, time.Now),
		OriginPolicy:     NewOriginPolicy(""),
	}
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if a == nil || a.Store == nil || a.Store.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "database not configured")
		return
	}
	if err := a.Store.DB.PingContext(ctx); err != nil {
		slog.ErrorContext(ctx, "health check failed", "err", err)
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"status":   "ok",
		"database": "ok",
	})
}

func (a *App) handleMatches(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		a.handleCreateMatch(w, r)
	default:
		http.NotFound(w, r)
	}
}

type createMatchRequest struct {
	DisplayName           string   `json:"displayName"`
	MaxPlayers            int      `json:"maxPlayers"`
	CardHandSize          int      `json:"cardHandSize"`
	LimitType             string   `json:"limitType"` // "situations" or "playtime"
	SituationLimit        *int     `json:"situationLimit,omitempty"`
	TimeLimitMinutes      *int     `json:"timeLimitMinutes,omitempty"`
	RoundTimeLimitSeconds *int     `json:"roundTimeLimitSeconds,omitempty"`
	WinnerMode            string   `json:"winnerMode"`
	AllowedTagIDs         []string `json:"allowedTagIds"`
	MemeTagIDs            []string `json:"memeTagIds"`
	SituationTagIDs       []string `json:"situationTagIds"`
	SituationTagMode      string   `json:"situationTagMode"`
}

type matchResponse struct {
	ID                    string    `json:"id"`
	Code                  string    `json:"code"`
	MaxPlayers            int       `json:"maxPlayers"`
	CardHandSize          int       `json:"cardHandSize"`
	SituationLimit        *int      `json:"situationLimit,omitempty"`
	TimeLimitSeconds      *int      `json:"timeLimitSeconds,omitempty"`
	RoundTimeLimitSeconds int       `json:"roundTimeLimitSeconds"`
	WinnerMode            string    `json:"winnerMode"`
	AllowedTagIDs         []string  `json:"allowedTagIds"`
	MemeTagIDs            []string  `json:"memeTagIds"`
	SituationTagIDs       []string  `json:"situationTagIds"`
	SituationTagMode      string    `json:"situationTagMode"`
	CreatedAt             time.Time `json:"createdAt"`
}

func matchToResponse(m *store.Match) matchResponse {
	resp := matchResponse{
		ID:                    m.ID,
		Code:                  m.Code,
		MaxPlayers:            m.MaxPlayers,
		CardHandSize:          m.CardHandSize,
		RoundTimeLimitSeconds: m.RoundTimeLimitSeconds,
		WinnerMode:            m.WinnerMode,
		CreatedAt:             m.CreatedAt,
		AllowedTagIDs:         m.AllowedTagIDs,
		MemeTagIDs:            m.MemeTagIDs,
		SituationTagIDs:       m.SituationTagIDs,
		SituationTagMode:      m.SituationTagMode,
	}
	if resp.MemeTagIDs == nil {
		resp.MemeTagIDs = resp.AllowedTagIDs
	}
	if resp.SituationTagIDs == nil {
		resp.SituationTagIDs = resp.AllowedTagIDs
	}
	if resp.SituationTagMode == "" {
		resp.SituationTagMode = "only_selected"
	}
	if m.SituationLimit.Valid {
		v := int(m.SituationLimit.Int32)
		resp.SituationLimit = &v
	}
	if m.TimeLimitSeconds.Valid {
		v := int(m.TimeLimitSeconds.Int32)
		resp.TimeLimitSeconds = &v
	}
	return resp
}

func (a *App) handleCreateMatch(w http.ResponseWriter, r *http.Request) {
	var req createMatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	displayName := strings.TrimSpace(req.DisplayName)
	if displayName == "" {
		writeError(w, http.StatusBadRequest, "displayName required")
		return
	}

	if req.MaxPlayers < 2 || req.MaxPlayers > 10 {
		writeError(w, http.StatusBadRequest, "maxPlayers must be between 2 and 10")
		return
	}
	if req.CardHandSize < 3 || req.CardHandSize > 12 {
		writeError(w, http.StatusBadRequest, "cardHandSize must be between 3 and 12")
		return
	}
	roundTimeLimitSeconds := 60
	if req.RoundTimeLimitSeconds != nil {
		roundTimeLimitSeconds = *req.RoundTimeLimitSeconds
	}
	if roundTimeLimitSeconds != 0 && (roundTimeLimitSeconds < 15 || roundTimeLimitSeconds > 600) {
		writeError(w, http.StatusBadRequest, "roundTimeLimitSeconds must be 0 or between 15 and 600")
		return
	}

	var situationLimit *int
	var timeLimitSeconds *int
	switch req.LimitType {
	case "situations":
		if req.SituationLimit == nil || *req.SituationLimit <= 0 {
			writeError(w, http.StatusBadRequest, "situationLimit must be positive when limitType is 'situations'")
			return
		}
		situationLimit = req.SituationLimit
	case "playtime":
		if req.TimeLimitMinutes == nil || *req.TimeLimitMinutes <= 0 {
			writeError(w, http.StatusBadRequest, "timeLimitMinutes must be positive when limitType is 'playtime'")
			return
		}
		seconds := *req.TimeLimitMinutes * 60
		timeLimitSeconds = &seconds
	default:
		writeError(w, http.StatusBadRequest, "limitType must be 'situations' or 'playtime'")
		return
	}

	if req.WinnerMode == "" {
		req.WinnerMode = "leader_only"
	}
	if req.WinnerMode != "leader_only" && req.WinnerMode != "vote_only" {
		writeError(w, http.StatusBadRequest, "winnerMode must be 'leader_only' or 'vote_only'")
		return
	}
	if req.MemeTagIDs == nil {
		req.MemeTagIDs = req.AllowedTagIDs
	}
	if req.SituationTagIDs == nil {
		req.SituationTagIDs = req.AllowedTagIDs
	}
	if req.SituationTagMode == "" {
		req.SituationTagMode = "only_selected"
	}
	if req.SituationTagMode != "only_selected" && req.SituationTagMode != "selected_plus_all" && req.SituationTagMode != "any" {
		writeError(w, http.StatusBadRequest, "situationTagMode must be 'only_selected', 'selected_plus_all', or 'any'")
		return
	}
	if req.SituationTagMode == "only_selected" && len(req.SituationTagIDs) == 0 {
		writeError(w, http.StatusBadRequest, "situationTagIds required when situationTagMode is 'only_selected'")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := a.Store.ValidateSelectableTagIDs(ctx, req.MemeTagIDs, "meme"); err != nil {
		if errors.Is(err, store.ErrInvalidTagAssignment) {
			writeError(w, http.StatusBadRequest, "memeTagIds contain an unknown, inactive, hidden, or incompatible tag")
			return
		}
		slog.ErrorContext(ctx, "validate meme tags", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to validate meme tags")
		return
	}
	if err := a.Store.ValidateSelectableTagIDs(ctx, req.SituationTagIDs, "situation"); err != nil {
		if errors.Is(err, store.ErrInvalidTagAssignment) {
			writeError(w, http.StatusBadRequest, "situationTagIds contain an unknown, inactive, hidden, or incompatible tag")
			return
		}
		slog.ErrorContext(ctx, "validate situation tags", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to validate situation tags")
		return
	}

	rawToken, tokenHash, err := playersession.New()
	if err != nil {
		slog.ErrorContext(ctx, "create player session", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to create player session")
		return
	}

	m, host, err := a.Store.CreateMatchWithHost(ctx, store.CreateMatchParams{
		MaxPlayers:            req.MaxPlayers,
		CardHandSize:          req.CardHandSize,
		SituationLimit:        situationLimit,
		TimeLimitSeconds:      timeLimitSeconds,
		RoundTimeLimitSeconds: roundTimeLimitSeconds,
		WinnerMode:            req.WinnerMode,
		AllowedTagIDs:         req.AllowedTagIDs,
		MemeTagIDs:            req.MemeTagIDs,
		SituationTagIDs:       req.SituationTagIDs,
		SituationTagMode:      req.SituationTagMode,
	}, displayName, tokenHash)
	if err != nil {
		slog.ErrorContext(ctx, "create match", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to create match")
		return
	}

	writeJSON(w, http.StatusCreated, playerSessionResponse{
		Match:       matchToResponse(m),
		Player:      playerToResponse(host),
		PlayerToken: rawToken,
	})
}

func (a *App) handleGetMatch(w http.ResponseWriter, r *http.Request, code string) {
	ctx := logging.WithMatchCode(r.Context(), code)
	logging.AttachContextToRequest(r, ctx)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	m, err := a.Store.GetMatchByCode(ctx, code)
	if err != nil {
		slog.ErrorContext(ctx, "get match", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to load match")
		return
	}
	if m == nil {
		writeError(w, http.StatusNotFound, "match not found")
		return
	}

	writeJSON(w, http.StatusOK, matchToResponse(m))
}

type joinMatchRequest struct {
	DisplayName string `json:"displayName"`
}

type playerResponse struct {
	ID          string `json:"id"`
	MatchID     string `json:"matchId"`
	DisplayName string `json:"displayName"`
	JoinOrder   int    `json:"joinOrder"`
	Score       int    `json:"score"`
	IsActive    bool   `json:"isActive"`
}

type playerSessionResponse struct {
	Match       matchResponse  `json:"match"`
	Player      playerResponse `json:"player"`
	PlayerToken string         `json:"playerToken"`
}

func playerToResponse(player *store.Player) playerResponse {
	return playerResponse{
		ID:          player.ID,
		MatchID:     player.MatchID,
		DisplayName: player.DisplayName,
		JoinOrder:   player.JoinOrder,
		Score:       player.Score,
		IsActive:    player.IsActive,
	}
}

func (a *App) handleJoinMatch(w http.ResponseWriter, r *http.Request, code string) bool {
	clientKey := a.roomRateLimitKey(r)
	if a.JoinLimiter != nil {
		allowed, retryAfter := a.JoinLimiter.allow(clientKey)
		if !allowed {
			writeRateLimited(w, retryAfter, "Слишком много попыток входа")
			return false
		}
	}
	if a.rejectBlockedRoomProbe(w, clientKey) {
		return false
	}

	var req joinMatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	name := strings.TrimSpace(req.DisplayName)
	if name == "" {
		name = "Player"
	}

	ctx := logging.WithMatchCode(r.Context(), code)
	logging.AttachContextToRequest(r, ctx)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	m, err := a.Store.GetMatchByCode(ctx, code)
	if err != nil {
		slog.ErrorContext(ctx, "join: get match", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to load match")
		return false
	}
	if m == nil {
		a.recordUnknownRoom(clientKey)
		writeError(w, http.StatusNotFound, "match not found")
		return false
	}
	if m.Status != "waiting_for_players" {
		writeErrorWithCode(w, http.StatusConflict, "Игра уже началась", "match_already_started")
		return false
	}

	rawToken, tokenHash, err := playersession.New()
	if err != nil {
		slog.ErrorContext(ctx, "join: create player session", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to create player session")
		return false
	}

	pl, err := a.Store.CreatePlayer(ctx, store.CreatePlayerParams{
		MatchID:          m.ID,
		DisplayName:      name,
		SessionTokenHash: tokenHash,
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrMatchNotJoinable):
			writeErrorWithCode(w, http.StatusConflict, "Игра уже началась", "match_already_started")
			return false
		case errors.Is(err, store.ErrMatchFull):
			writeErrorWithCode(w, http.StatusConflict, "Матч уже собран", "match_full")
			return false
		}
		slog.ErrorContext(ctx, "join: create player", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to join match")
		return false
	}

	writeJSON(w, http.StatusCreated, playerSessionResponse{
		Match:       matchToResponse(m),
		Player:      playerToResponse(pl),
		PlayerToken: rawToken,
	})
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

type errorResponse struct {
	Error  string `json:"error"`
	Code   string `json:"code,omitempty"`
	Status int    `json:"status"`
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeErrorWithCode(w, status, msg, "")
}

func writeErrorWithCode(w http.ResponseWriter, status int, msg, code string) {
	resp := errorResponse{
		Error:  msg,
		Code:   code,
		Status: status,
	}
	writeJSON(w, status, resp)
}

func (a *AppWithGame) withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin != "" && !a.OriginPolicy.Allows(r, a.TrustProxyHeaders) {
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return
		}
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}
