package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"memes-backend/internal/game"
	"memes-backend/internal/logging"
	"memes-backend/internal/metrics"
	"memes-backend/internal/storage"
	"memes-backend/internal/store"
)

// App holds store, engine, and hub for match actions.
type AppWithGame struct {
	*App
	Engine             *game.Engine
	Hub                *MatchHub
	Admin              *Admin
	Metrics            *metrics.Registry
	SuggestionLimiter  *suggestionLimiter
	SuggestionNotifier suggestionNotifier
	Storage            storage.Storage
}

// NewAppWithGame builds the application with just the game components.
// Admin features require calling WithAdmin afterwards (disabled by default
// so deployments without an admin token are safe).
func NewAppWithGame(db *sql.DB) *AppWithGame {
	base := NewApp(db)
	st := base.Store
	reg := metrics.NewRegistry()
	return &AppWithGame{
		App:               base,
		Engine:            game.NewEngine(st, reg),
		Hub:               NewMatchHub(),
		Metrics:           reg,
		SuggestionLimiter: newSuggestionLimiter(3, time.Hour),
	}
}

func (a *AppWithGame) SetTrustProxyHeaders(trust bool) *AppWithGame {
	if a != nil && a.App != nil {
		a.TrustProxyHeaders = trust
	}
	return a
}

func (a *AppWithGame) SetAllowedOrigins(csv string) *AppWithGame {
	if a != nil && a.App != nil {
		a.OriginPolicy = NewOriginPolicy(csv)
	}
	return a
}

// WithAdmin attaches admin routes + file storage. Browser auth uses
// username/password with a signed cookie; bearer token remains available for
// trusted scripts/bot callbacks.
func (a *AppWithGame) WithAdmin(store storage.Storage, token, username, password, sessionSecret string) *AppWithGame {
	a.Storage = store
	a.Admin = &Admin{
		Store:         a.Store,
		Storage:       store,
		Token:         token,
		Username:      username,
		Password:      password,
		SessionSecret: sessionSecret,
	}
	return a
}

func (a *AppWithGame) handleMetrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	if a == nil || a.Metrics == nil {
		http.Error(w, "metrics not configured", http.StatusServiceUnavailable)
		return
	}
	if a.Store != nil && a.Store.DB != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		n, err := a.Store.CountActiveMatches(ctx)
		cancel()
		if err != nil {
			slog.WarnContext(ctx, "metrics active matches query failed", "err", err)
		} else {
			a.Metrics.SetActiveMatches(n)
		}
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_ = a.Metrics.WritePrometheus(w)
}

// broadcastState sends personalized match state to all WS clients subscribed to this code.
// Runs in a goroutine so it never blocks the HTTP handler.
func (a *AppWithGame) broadcastState(code string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		a.Hub.BroadcastToMatch(code, func(playerID string) []byte {
			state, _ := a.getMatchState(ctx, code, playerID)
			payload, _ := json.Marshal(state)
			return payload
		})
	}()
}

// getMatchState loads match, players, current round, submissions and builds MatchState.
func (a *AppWithGame) getMatchState(ctx context.Context, code, playerID string) (MatchState, error) {
	m, err := a.Store.GetMatchByCode(ctx, code)
	if err != nil {
		return MatchState{}, err
	}
	if m == nil {
		return MatchState{}, sql.ErrNoRows
	}
	return a.getMatchStateForMatch(ctx, m, playerID)
}

func (a *AppWithGame) getMatchStateForMatch(ctx context.Context, m *store.Match, playerID string) (MatchState, error) {
	players, err := a.Store.ListPlayersByMatchID(ctx, m.ID)
	if err != nil {
		return MatchState{}, err
	}
	var currentRound *store.Round
	var submissions []store.Submission
	currentRound, _ = a.Store.GetCurrentRound(ctx, m.ID)
	if currentRound != nil {
		submissions, _ = a.Store.ListSubmissionsForRound(ctx, currentRound.ID)
	}
	return buildMatchState(ctx, a.Store, m, players, currentRound, submissions, playerID), nil
}

func (a *AppWithGame) handleGetMatchState(w http.ResponseWriter, r *http.Request, code string) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	playerID := ""
	ctx := logging.WithMatchCode(r.Context(), code)
	clientKey := a.roomRateLimitKey(r)
	if a.rejectBlockedRoomProbe(w, clientKey) {
		return
	}
	lookupCtx, lookupCancel := context.WithTimeout(ctx, 5*time.Second)
	m, err := a.Store.GetMatchByCode(lookupCtx, code)
	lookupCancel()
	if err != nil {
		slog.ErrorContext(ctx, "get match", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to load match")
		return
	}
	if m == nil {
		a.recordUnknownRoom(clientKey)
		writeError(w, http.StatusNotFound, "match not found")
		return
	}
	if strings.TrimSpace(r.Header.Get("Authorization")) != "" {
		rawToken, err := bearerToken(r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "invalid Authorization header")
			return
		}
		authCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		player, authErr := a.authenticateTokenForMatch(authCtx, m, rawToken, true)
		cancel()
		if authErr != nil {
			writeError(w, authErr.Status, authErr.Message)
			return
		}
		playerID = player.ID
		ctx = logging.WithPlayerID(ctx, playerID)
	}
	logging.AttachContextToRequest(r, ctx)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	state, err := a.getMatchStateForMatch(ctx, m, playerID)
	if err != nil {
		slog.ErrorContext(ctx, "get match state", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to load state")
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func formatPlayersCount(count int) string {
	mod10 := count % 10
	mod100 := count % 100
	if mod10 == 1 && mod100 != 11 {
		return fmt.Sprintf("%d игрок", count)
	}
	if mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14) {
		return fmt.Sprintf("%d игрока", count)
	}
	return fmt.Sprintf("%d игроков", count)
}

func (a *AppWithGame) handleStartMatch(w http.ResponseWriter, r *http.Request, code string) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	m, player, ok := a.requirePlayer(w, r, code)
	if !ok {
		return
	}
	ctx := r.Context()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if !m.HostPlayerID.Valid || m.HostPlayerID.String != player.ID {
		writeError(w, http.StatusForbidden, "only the host can start the match")
		return
	}
	if m.Status != "waiting_for_players" {
		writeError(w, http.StatusBadRequest, "match already started")
		return
	}
	count, err := a.Store.CountPlayers(ctx, m.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check players")
		return
	}
	if count < m.MaxPlayers {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Осталось: %s", formatPlayersCount(m.MaxPlayers-count)))
		return
	}
	if err := a.Engine.StartMatch(ctx, m.ID); err != nil {
		slog.ErrorContext(ctx, "start match", "err", err)
		switch {
		case errors.Is(err, game.ErrNotEnoughActivePlayers):
			writeError(w, http.StatusBadRequest, "Не все игроки подключились")
		case errors.Is(err, game.ErrNoSituationAvailable):
			writeError(w, http.StatusBadRequest, "Для выбранных тегов нет подходящих ситуаций")
		case errors.Is(err, game.ErrNotEnoughMemes):
			writeError(w, http.StatusBadRequest, "Для выбранных тегов недостаточно мемов")
		default:
			writeError(w, http.StatusInternalServerError, "failed to start match")
		}
		return
	}
	state, _ := a.getMatchState(ctx, code, "")
	writeJSON(w, http.StatusOK, state)
	a.broadcastState(code)
}

type submitRequest struct {
	MemeID string `json:"memeId"`
}

func (a *AppWithGame) handleSubmitMeme(w http.ResponseWriter, r *http.Request, code string) {
	m, player, ok := a.requirePlayer(w, r, code)
	if !ok {
		return
	}
	var req submitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MemeID == "" {
		writeError(w, http.StatusBadRequest, "memeId required")
		return
	}
	playerID := player.ID
	ctx := r.Context()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	round, _ := a.Store.GetCurrentRound(ctx, m.ID)
	if round == nil || round.Status != "waiting_for_submissions" {
		writeError(w, http.StatusBadRequest, "no round or not accepting submissions")
		return
	}
	if round.LeaderPlayerID == playerID {
		writeError(w, http.StatusBadRequest, "leader does not submit a meme")
		return
	}
	if err := a.Engine.SubmitMeme(ctx, round.ID, playerID, req.MemeID); err != nil {
		slog.ErrorContext(ctx, "submit meme", "err", err)
		switch {
		case errors.Is(err, store.ErrAlreadySubmitted):
			writeErrorWithCode(w, http.StatusConflict, "Мем уже отправлен", "already_submitted")
		case errors.Is(err, store.ErrRoundNotActive):
			writeErrorWithCode(w, http.StatusConflict, "Раунд уже завершён", "round_not_active")
		case errors.Is(err, game.ErrMemeNotInHand):
			writeError(w, http.StatusBadRequest, "meme is not in player's hand")
		case errors.Is(err, game.ErrMemeAlreadyPlayed):
			writeError(w, http.StatusBadRequest, "meme was already played")
		default:
			writeError(w, http.StatusInternalServerError, "failed to submit")
		}
		return
	}
	_ = a.Engine.TryTransitionToDecision(ctx, round.ID)
	state, _ := a.getMatchState(ctx, code, playerID)
	writeJSON(w, http.StatusOK, state)
	a.broadcastState(code)
}

type voteRequest struct {
	SubmissionID string `json:"submissionId"`
}

func (a *AppWithGame) handleVote(w http.ResponseWriter, r *http.Request, code string) {
	m, player, ok := a.requirePlayer(w, r, code)
	if !ok {
		return
	}
	if m.WinnerMode != "vote_only" {
		writeError(w, http.StatusForbidden, "voting is disabled for this match")
		return
	}
	var req voteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.SubmissionID == "" {
		writeError(w, http.StatusBadRequest, "submissionId required")
		return
	}
	playerID := player.ID
	ctx := r.Context()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	round, _ := a.Store.GetCurrentRound(ctx, m.ID)
	if round == nil || round.Status != "waiting_for_decision" {
		writeError(w, http.StatusBadRequest, "no round or not voting")
		return
	}
	if round.LeaderPlayerID == playerID {
		writeError(w, http.StatusBadRequest, "leader does not vote")
		return
	}
	if err := a.Store.AddVote(ctx, round.ID, playerID, req.SubmissionID); err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidVote):
			writeErrorWithCode(w, http.StatusBadRequest, "Нельзя голосовать за свой мем", "invalid_vote_target")
		case errors.Is(err, store.ErrAlreadyVoted):
			writeErrorWithCode(w, http.StatusConflict, "Голос уже принят", "already_voted")
		case errors.Is(err, store.ErrRoundNotActive):
			writeErrorWithCode(w, http.StatusConflict, "Раунд уже завершён", "round_not_active")
		default:
			slog.ErrorContext(ctx, "record vote", "err", err)
			writeError(w, http.StatusInternalServerError, "failed to record vote")
		}
		return
	}
	if m.WinnerMode == "vote_only" {
		players, _ := a.Store.ListPlayersByMatchID(ctx, m.ID)
		nonLeaderCount := 0
		for _, p := range players {
			if p.IsActive && p.ID != round.LeaderPlayerID {
				nonLeaderCount++
			}
		}
		voteCount, _ := a.Store.CountVotesForRound(ctx, round.ID)
		if voteCount >= nonLeaderCount {
			if err := a.Engine.RecordVotes(ctx, round.ID); err != nil {
				if errors.Is(err, store.ErrRoundNotActive) {
					writeErrorWithCode(w, http.StatusConflict, "Раунд уже завершён", "round_not_active")
					return
				}
				slog.ErrorContext(ctx, "complete vote round", "err", err)
				writeError(w, http.StatusInternalServerError, "failed to complete vote")
				return
			}
		}
	}
	state, _ := a.getMatchState(ctx, code, playerID)
	writeJSON(w, http.StatusOK, state)
	a.broadcastState(code)
}

func (a *AppWithGame) handleLeaveMatch(w http.ResponseWriter, r *http.Request, code string) {
	m, player, ok := a.requirePlayer(w, r, code)
	if !ok {
		return
	}
	playerID := player.ID
	ctx := r.Context()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := a.deactivatePlayer(ctx, m, playerID, playerID); err != nil {
		slog.ErrorContext(ctx, "leave match", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to leave match")
		return
	}
	state, _ := a.getMatchState(ctx, code, "")
	writeJSON(w, http.StatusOK, state)
	a.broadcastState(code)
}

func (a *AppWithGame) handleKickPlayer(w http.ResponseWriter, r *http.Request, code, targetPlayerID string) {
	m, requester, ok := a.requirePlayer(w, r, code)
	if !ok {
		return
	}
	requesterID := requester.ID
	ctx := r.Context()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if !a.canManagePlayers(m, requesterID) {
		writeError(w, http.StatusForbidden, "only the host can remove players")
		return
	}
	if requesterID == targetPlayerID {
		writeError(w, http.StatusBadRequest, "use leave instead")
		return
	}
	if err := a.deactivatePlayer(ctx, m, targetPlayerID, requesterID); err != nil {
		slog.ErrorContext(ctx, "kick player", "err", err, "target_player_id", targetPlayerID)
		writeError(w, http.StatusInternalServerError, "failed to remove player")
		return
	}
	state, _ := a.getMatchState(ctx, code, requesterID)
	writeJSON(w, http.StatusOK, state)
	a.broadcastState(code)
}

func (a *AppWithGame) handleSkipRoundWait(w http.ResponseWriter, r *http.Request, code string) {
	m, player, ok := a.requirePlayer(w, r, code)
	if !ok {
		return
	}
	playerID := player.ID
	ctx := r.Context()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if !m.HostPlayerID.Valid || m.HostPlayerID.String != playerID {
		writeError(w, http.StatusForbidden, "only the host can skip waiting")
		return
	}
	round, err := a.Store.GetCurrentRound(ctx, m.ID)
	if err != nil || round == nil {
		writeError(w, http.StatusBadRequest, "no active round")
		return
	}
	if err := a.Engine.SkipRound(ctx, round.ID, playerID); err != nil {
		if errors.Is(err, store.ErrRoundNotActive) {
			writeErrorWithCode(w, http.StatusConflict, "Раунд уже завершён", "round_not_active")
			return
		}
		slog.ErrorContext(ctx, "skip round wait", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to skip waiting")
		return
	}
	state, _ := a.getMatchState(ctx, code, playerID)
	writeJSON(w, http.StatusOK, state)
	a.broadcastState(code)
}

type leaderPickRequest struct {
	SubmissionIDs []string `json:"submissionIds"`
}

type roundHistoryResponse struct {
	Rounds []roundHistoryItem `json:"rounds"`
}

type roundHistoryItem struct {
	RoundIndex    int                      `json:"roundIndex"`
	SituationID   string                   `json:"situationId"`
	SituationText string                   `json:"situationText"`
	IsSkipped     bool                     `json:"isSkipped"`
	Submissions   []roundHistorySubmission `json:"submissions"`
}

type roundHistorySubmission struct {
	ID         string         `json:"id"`
	PlayerID   string         `json:"playerId"`
	PlayerName string         `json:"playerName"`
	Meme       MatchStateMeme `json:"meme"`
	IsWinner   bool           `json:"isWinner"`
}

func (a *AppWithGame) handleLeaderPick(w http.ResponseWriter, r *http.Request, code string) {
	m, player, ok := a.requirePlayer(w, r, code)
	if !ok {
		return
	}
	if m.WinnerMode != "leader_only" {
		writeError(w, http.StatusForbidden, "leader pick is disabled for this match")
		return
	}
	var req leaderPickRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	playerID := player.ID
	ctx := r.Context()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	round, _ := a.Store.GetCurrentRound(ctx, m.ID)
	if round == nil || round.Status != "waiting_for_decision" {
		writeError(w, http.StatusBadRequest, "no round or not waiting for leader")
		return
	}
	if round.LeaderPlayerID != playerID {
		writeError(w, http.StatusForbidden, "only leader can pick")
		return
	}
	if len(req.SubmissionIDs) != 1 {
		writeErrorWithCode(w, http.StatusBadRequest, "Нужно выбрать ровно один мем", "single_winner_required")
		return
	}
	if err := a.Engine.LeaderPick(ctx, round.ID, req.SubmissionIDs); err != nil {
		switch {
		case errors.Is(err, game.ErrSingleWinnerRequired):
			writeErrorWithCode(w, http.StatusBadRequest, "Нужно выбрать ровно один мем", "single_winner_required")
		case errors.Is(err, game.ErrInvalidWinner):
			writeErrorWithCode(w, http.StatusBadRequest, "Этот мем не относится к текущему раунду", "invalid_winner")
		case errors.Is(err, store.ErrRoundNotActive):
			writeErrorWithCode(w, http.StatusConflict, "Раунд уже завершён", "round_not_active")
		default:
			slog.ErrorContext(ctx, "leader pick", "err", err)
			writeError(w, http.StatusInternalServerError, "failed to pick")
		}
		return
	}
	state, _ := a.getMatchState(ctx, code, playerID)
	writeJSON(w, http.StatusOK, state)
	a.broadcastState(code)
}

func (a *AppWithGame) handleRoundHistory(w http.ResponseWriter, r *http.Request, code string) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	ctx := logging.WithMatchCode(r.Context(), code)
	logging.AttachContextToRequest(r, ctx)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	m, err := a.Store.GetMatchByCode(ctx, code)
	if err != nil || m == nil {
		writeError(w, http.StatusNotFound, "match not found")
		return
	}
	rounds, err := a.Store.ListCompletedRoundResults(ctx, m.ID)
	if err != nil {
		slog.ErrorContext(ctx, "list round history", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to load round history")
		return
	}
	resp := roundHistoryResponse{Rounds: make([]roundHistoryItem, 0, len(rounds))}
	for _, round := range rounds {
		item := roundHistoryItem{
			RoundIndex:    round.RoundIndex,
			SituationID:   round.SituationID,
			SituationText: round.SituationText,
			IsSkipped:     round.IsSkipped,
			Submissions:   make([]roundHistorySubmission, 0, len(round.Submissions)),
		}
		for _, sub := range round.Submissions {
			var title *string
			if sub.Meme.Title.Valid {
				title = &sub.Meme.Title.String
			}
			item.Submissions = append(item.Submissions, roundHistorySubmission{
				ID:         sub.ID,
				PlayerID:   sub.PlayerID,
				PlayerName: sub.PlayerName,
				Meme:       MatchStateMeme{ID: sub.Meme.ID, Title: title, ImageURL: sub.Meme.ImageURL},
				IsWinner:   sub.IsWinner,
			})
		}
		resp.Rounds = append(resp.Rounds, item)
	}
	writeJSON(w, http.StatusOK, resp)
}

type situationRatingRequest struct {
	SituationID string `json:"situationId"`
	Rating      int    `json:"rating"`
}

func (a *AppWithGame) handleRateSituation(w http.ResponseWriter, r *http.Request, code string) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	m, player, ok := a.requirePlayer(w, r, code)
	if !ok {
		return
	}
	var req situationRatingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if req.SituationID == "" || req.Rating < 1 || req.Rating > 5 {
		writeError(w, http.StatusBadRequest, "situationId and rating 1..5 required")
		return
	}
	playerID := player.ID
	ctx := r.Context()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := a.Store.RateSituation(ctx, req.SituationID, m.ID, playerID, req.Rating); err != nil {
		slog.ErrorContext(ctx, "rate situation", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to rate situation")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Handler returns the HTTP handler with game and WS routes.
func (a *AppWithGame) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", a.handleHealth)
	mux.HandleFunc("/metrics", a.handleMetrics)
	mux.HandleFunc(apiV1Prefix+"/suggestions", a.handleSuggestMeme)
	mux.HandleFunc(apiV1Prefix+"/matches", a.handleMatches)
	mux.HandleFunc(apiV1Prefix+"/matches/", a.handleMatchByCodeWithGame)
	// Public read-only tags endpoint, used by CreateMatchPage to let
	// players filter the content pool without needing the admin token.
	mux.HandleFunc(apiV1Prefix+"/tags", a.handlePublicTags)
	// Admin API; when token is empty, all handlers return 404.
	if a.Admin != nil {
		mux.HandleFunc(apiV1Prefix+"/admin/", a.Admin.handleAdmin)
	}
	// Placeholder SVG endpoint must win over the file server for that prefix.
	mux.HandleFunc("/static/placeholder/", a.handlePlaceholder)
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
	mux.HandleFunc(apiV1Prefix+"/ws/match/", a.handleWebSocket)
	return a.withCORS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &metricsRecorder{ResponseWriter: w, status: http.StatusOK}
		mux.ServeHTTP(rec, r)
		if a != nil && a.Metrics != nil {
			a.Metrics.ObserveHTTPRequest(routeLabel(r.URL.Path), r.Method, rec.status, time.Since(start))
		}
	}))
}

func routeLabel(path string) string {
	switch {
	case path == "/health":
		return "health"
	case path == "/metrics":
		return "metrics"
	case path == apiV1Prefix+"/matches":
		return "matches"
	case strings.HasPrefix(path, apiV1Prefix+"/matches/") && strings.HasSuffix(path, "/join"):
		return "match_join"
	case strings.HasPrefix(path, apiV1Prefix+"/matches/") && strings.HasSuffix(path, "/leave"):
		return "match_leave"
	case strings.HasPrefix(path, apiV1Prefix+"/matches/") && strings.HasSuffix(path, "/start"):
		return "match_start"
	case strings.HasPrefix(path, apiV1Prefix+"/matches/") && strings.Contains(path, "/players/") && strings.HasSuffix(path, "/kick"):
		return "match_kick"
	case strings.HasPrefix(path, apiV1Prefix+"/matches/") && strings.Contains(path, "/rounds/current/submit"):
		return "match_submit"
	case strings.HasPrefix(path, apiV1Prefix+"/matches/") && strings.Contains(path, "/rounds/current/vote"):
		return "match_vote"
	case strings.HasPrefix(path, apiV1Prefix+"/matches/") && strings.Contains(path, "/rounds/current/leader-pick"):
		return "match_leader_pick"
	case strings.HasPrefix(path, apiV1Prefix+"/matches/") && strings.Contains(path, "/rounds/current/skip"):
		return "match_skip_wait"
	case strings.HasPrefix(path, apiV1Prefix+"/matches/") && strings.Contains(path, "/rounds/history"):
		return "match_round_history"
	case strings.HasPrefix(path, apiV1Prefix+"/matches/") && strings.Contains(path, "/rounds/ratings"):
		return "match_situation_rating"
	case strings.HasPrefix(path, apiV1Prefix+"/matches/"):
		return "match_state"
	case path == apiV1Prefix+"/tags":
		return "tags"
	case strings.HasPrefix(path, apiV1Prefix+"/admin/"):
		return "admin"
	case strings.HasPrefix(path, apiV1Prefix+"/ws/match/"):
		return "ws_match"
	case strings.HasPrefix(path, "/static/placeholder/"):
		return "placeholder"
	case strings.HasPrefix(path, "/static/"):
		return "static"
	default:
		return "other"
	}
}

func (a *AppWithGame) handleMatchByCodeWithGame(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, apiV1Prefix+"/matches/")
	parts := strings.SplitN(rest, "/", 3)
	if len(parts) < 1 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	code := parts[0]
	if len(parts) == 1 {
		switch r.Method {
		case http.MethodGet:
			a.handleGetMatchState(w, r, code)
		default:
			http.NotFound(w, r)
		}
		return
	}
	switch parts[1] {
	case "join":
		if r.Method == http.MethodPost {
			if a.handleJoinMatch(w, r, code) {
				a.broadcastState(code)
			}
		} else {
			http.NotFound(w, r)
		}
	case "start":
		a.handleStartMatch(w, r, code)
	case "rounds":
		if len(parts) < 3 {
			http.NotFound(w, r)
			return
		}
		sub := parts[2] // "current/submit" or "current/vote" or "current/leader-pick"
		if sub == "history" {
			a.handleRoundHistory(w, r, code)
		} else if strings.HasPrefix(sub, "ratings") {
			a.handleRateSituation(w, r, code)
		} else if strings.HasPrefix(sub, "current/submit") {
			a.handleSubmitMeme(w, r, code)
		} else if strings.HasPrefix(sub, "current/vote") {
			a.handleVote(w, r, code)
		} else if strings.HasPrefix(sub, "current/leader-pick") {
			a.handleLeaderPick(w, r, code)
		} else if strings.HasPrefix(sub, "current/skip") {
			a.handleSkipRoundWait(w, r, code)
		} else {
			http.NotFound(w, r)
		}
	case "leave":
		if r.Method == http.MethodPost {
			a.handleLeaveMatch(w, r, code)
		} else {
			http.NotFound(w, r)
		}
	case "players":
		if len(parts) < 3 {
			http.NotFound(w, r)
			return
		}
		playerSub := strings.Split(strings.TrimPrefix(parts[2], "/"), "/")
		if len(playerSub) == 2 && playerSub[1] == "kick" && r.Method == http.MethodPost {
			a.handleKickPlayer(w, r, code, playerSub[0])
		} else {
			http.NotFound(w, r)
		}
	default:
		http.NotFound(w, r)
	}
}

func (a *AppWithGame) canManagePlayers(m *store.Match, requesterID string) bool {
	return m != nil && m.HostPlayerID.Valid && m.HostPlayerID.String == requesterID
}

func (a *AppWithGame) deactivatePlayer(ctx context.Context, m *store.Match, targetPlayerID, actorPlayerID string) error {
	if m == nil {
		return sql.ErrNoRows
	}
	player, err := a.Store.GetPlayerByID(ctx, targetPlayerID)
	if err != nil {
		return err
	}
	if player == nil {
		return sql.ErrNoRows
	}
	if player.MatchID != m.ID {
		return sql.ErrNoRows
	}
	if !player.IsActive {
		return nil
	}
	if _, err := a.Store.DeactivatePlayerAndTransferHost(ctx, m.ID, targetPlayerID); err != nil {
		return err
	}
	_ = a.Store.InsertGameEvent(ctx, m.ID, "", actorPlayerID, "player_left", map[string]string{
		"target_player_id": targetPlayerID,
	})

	players, err := a.Store.ListPlayersByMatchID(ctx, m.ID)
	if err != nil {
		return err
	}
	activePlayers := make([]store.Player, 0, len(players))
	for _, p := range players {
		if p.IsActive {
			activePlayers = append(activePlayers, p)
		}
	}

	if m.Status == "in_progress" {
		round, err := a.Store.GetCurrentRound(ctx, m.ID)
		if err != nil {
			return err
		}
		if round != nil && round.LeaderPlayerID == targetPlayerID && len(activePlayers) > 0 {
			nextLeaderID := activePlayers[0].ID
			for i, p := range activePlayers {
				if p.ID == targetPlayerID {
					nextLeaderID = activePlayers[(i+1)%len(activePlayers)].ID
					break
				}
			}
			if err := a.Store.UpdateRoundLeader(ctx, round.ID, nextLeaderID); err != nil {
				return err
			}
		}
	}

	if len(activePlayers) < 2 && m.Status == "in_progress" {
		if a.Metrics != nil {
			a.Metrics.DecActiveMatches()
		}
		return a.Store.UpdateMatchStatus(ctx, m.ID, "completed")
	}

	if m.Status != "in_progress" {
		return nil
	}
	round, err := a.Store.GetCurrentRound(ctx, m.ID)
	if err != nil || round == nil {
		return err
	}
	if round.Status == "waiting_for_submissions" {
		return a.Engine.TryTransitionToDecision(ctx, round.ID)
	}
	if round.Status == "waiting_for_decision" && m.WinnerMode == "vote_only" {
		voteCount, err := a.Store.CountVotesForRound(ctx, round.ID)
		if err != nil {
			return err
		}
		eligibleVoters := 0
		for _, p := range activePlayers {
			if p.ID != round.LeaderPlayerID {
				eligibleVoters++
			}
		}
		if voteCount >= eligibleVoters {
			return a.Engine.RecordVotes(ctx, round.ID)
		}
	}
	return nil
}
