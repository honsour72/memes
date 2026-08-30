package game

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"memes-backend/internal/metrics"
	"memes-backend/internal/store"
)

var (
	ErrNotEnoughActivePlayers = errors.New("not enough active players")
	ErrNoSituationAvailable   = errors.New("no active situations available for selected tags")
	ErrNotEnoughMemes         = errors.New("not enough active memes available for selected tags")
	ErrMemeNotInHand          = store.ErrMemeNotInHand
	ErrMemeAlreadyPlayed      = errors.New("meme was already played in this match")
)

type Engine struct {
	Store   *store.Store
	Metrics *metrics.Registry
}

func NewEngine(s *store.Store, reg *metrics.Registry) *Engine {
	return &Engine{Store: s, Metrics: reg}
}

// StartMatch sets status to in_progress, sets game_started_at if time limit, creates first round, deals hands.
func (e *Engine) StartMatch(ctx context.Context, matchID string) error {
	m, err := e.Store.GetMatchByID(ctx, matchID)
	if err != nil || m == nil {
		return err
	}
	if m.Status != "waiting_for_players" {
		return nil
	}
	players, err := e.Store.ListPlayersByMatchID(ctx, matchID)
	if err != nil || len(players) == 0 {
		return err
	}
	activePlayers := filterActivePlayers(players)
	if len(activePlayers) < m.MaxPlayers {
		return ErrNotEnoughActivePlayers
	}
	leader := activePlayers[0]
	sit, err := e.Store.GetRandomSituationForMatch(ctx, matchID, m.SituationTagIDsForSelection())
	if err != nil {
		return err
	}
	if sit == nil {
		return ErrNoSituationAvailable
	}
	memes, err := e.Store.GetRandomMemesForHand(ctx, m.CardHandSize*len(activePlayers), m.MemeTagIDsForSelection())
	if err != nil {
		return err
	}
	if len(memes) < m.CardHandSize*len(activePlayers) {
		return ErrNotEnoughMemes
	}
	if err := e.Store.UpdateMatchStatus(ctx, matchID, "in_progress"); err != nil {
		return err
	}
	if e.Metrics != nil {
		e.Metrics.IncActiveMatches()
	}
	now := time.Now().UTC()
	if err := e.Store.SetGameStartedAt(ctx, matchID, now); err != nil {
		return err
	}
	if _, err := e.Store.CreateRound(ctx, matchID, 1, leader.ID, sit.ID); err != nil {
		return err
	}
	if err := e.Store.DealHandsForMatch(ctx, matchID, m.CardHandSize); err != nil {
		return err
	}
	_ = e.Store.InsertGameEvent(ctx, matchID, "", "", "match_started", map[string]interface{}{
		"round_index": 1,
		"leader_id":   leader.ID,
	})
	return nil
}

// SubmitMeme records submission and removes the played meme from the player's hand.
func (e *Engine) SubmitMeme(ctx context.Context, roundID, playerID, memeID string) error {
	r, err := e.Store.GetRoundByID(ctx, roundID)
	if err != nil {
		return err
	}
	if r == nil || r.Status != "waiting_for_submissions" {
		return store.ErrRoundNotActive
	}
	player, err := e.Store.GetPlayerByID(ctx, playerID)
	if err != nil {
		return err
	}
	if player == nil || player.MatchID != r.MatchID || !player.IsActive {
		return ErrMemeNotInHand
	}
	hasMeme := false
	for _, id := range player.CurrentHandMemeIDs {
		if id == memeID {
			hasMeme = true
			break
		}
	}
	if !hasMeme {
		return ErrMemeNotInHand
	}
	usedMemeIDs, err := e.Store.UsedMemeIDs(ctx, r.MatchID)
	if err != nil {
		return err
	}
	for _, id := range usedMemeIDs {
		if id == memeID {
			return ErrMemeAlreadyPlayed
		}
	}
	return e.Store.AddSubmission(ctx, r.MatchID, roundID, playerID, memeID)
}

// LeaderPick records leader's chosen submission(s) as winner(s), completes round, advances game.
func (e *Engine) LeaderPick(ctx context.Context, roundID string, submissionIDs []string) error {
	r, err := e.Store.GetRoundByID(ctx, roundID)
	if err != nil || r == nil {
		return err
	}
	if r.Status != "waiting_for_decision" {
		return nil
	}
	subs, err := e.Store.ListSubmissionsForRound(ctx, roundID)
	if err != nil {
		return err
	}
	subByID := make(map[string]store.Submission)
	for _, s := range subs {
		subByID[s.ID] = s
	}
	var winnerPlayerIDs []string
	seen := make(map[string]bool)
	for _, id := range submissionIDs {
		if sub, ok := subByID[id]; ok && !seen[sub.PlayerID] {
			winnerPlayerIDs = append(winnerPlayerIDs, sub.PlayerID)
			seen[sub.PlayerID] = true
		}
	}
	if len(winnerPlayerIDs) == 0 {
		return nil
	}
	if err := e.Store.AddRoundWinners(ctx, roundID, winnerPlayerIDs); err != nil {
		return err
	}
	for _, pid := range winnerPlayerIDs {
		_ = e.Store.IncrementPlayerScore(ctx, pid, 1)
	}
	if err := e.Store.UpdateRoundStatus(ctx, roundID, "completed"); err != nil {
		return err
	}
	payload, _ := json.Marshal(map[string]interface{}{"submission_ids": submissionIDs})
	_ = e.Store.InsertGameEvent(ctx, r.MatchID, roundID, "", "leader_pick", payload)
	return e.advanceAfterRound(ctx, r.MatchID)
}

// RecordVotes counts votes, determines winner(s) by max votes, completes round.
func (e *Engine) RecordVotes(ctx context.Context, roundID string) error {
	r, err := e.Store.GetRoundByID(ctx, roundID)
	if err != nil || r == nil || r.Status != "waiting_for_decision" {
		return err
	}
	counts, err := e.Store.VoteCountsBySubmission(ctx, roundID)
	if err != nil {
		return err
	}
	var maxVotes int
	for _, c := range counts {
		if c > maxVotes {
			maxVotes = c
		}
	}
	subs, err := e.Store.ListSubmissionsForRound(ctx, roundID)
	if err != nil {
		return err
	}
	subByID := make(map[string]store.Submission)
	for _, s := range subs {
		subByID[s.ID] = s
	}
	var winnerPlayerIDs []string
	seen := make(map[string]bool)
	for subID, c := range counts {
		if c == maxVotes && maxVotes > 0 {
			if sub, ok := subByID[subID]; ok && !seen[sub.PlayerID] {
				winnerPlayerIDs = append(winnerPlayerIDs, sub.PlayerID)
				seen[sub.PlayerID] = true
			}
		}
	}
	if len(winnerPlayerIDs) == 0 {
		return nil
	}
	if err := e.Store.AddRoundWinners(ctx, roundID, winnerPlayerIDs); err != nil {
		return err
	}
	for _, pid := range winnerPlayerIDs {
		_ = e.Store.IncrementPlayerScore(ctx, pid, 1)
	}
	if err := e.Store.UpdateRoundStatus(ctx, roundID, "completed"); err != nil {
		return err
	}
	_ = e.Store.InsertGameEvent(ctx, r.MatchID, roundID, "", "vote_winner", nil)
	return e.advanceAfterRound(ctx, r.MatchID)
}

func (e *Engine) advanceAfterRound(ctx context.Context, matchID string) error {
	m, err := e.Store.GetMatchByID(ctx, matchID)
	if err != nil || m == nil {
		return err
	}
	// Check end conditions
	roundsDone, _ := e.Store.UsedSituationIDs(ctx, matchID)
	if m.SituationLimit.Valid && len(roundsDone) >= int(m.SituationLimit.Int32) {
		if err := e.Store.UpdateMatchStatus(ctx, matchID, "completed"); err != nil {
			return err
		}
		if e.Metrics != nil {
			e.Metrics.DecActiveMatches()
		}
		return nil
	}
	if m.TimeLimitSeconds.Valid && m.GameStartedAt.Valid {
		elapsed := time.Since(m.GameStartedAt.Time).Seconds()
		if elapsed >= float64(m.TimeLimitSeconds.Int32) {
			if err := e.Store.UpdateMatchStatus(ctx, matchID, "completed"); err != nil {
				return err
			}
			if e.Metrics != nil {
				e.Metrics.DecActiveMatches()
			}
			return nil
		}
	}
	if err := e.Store.AddRandomMemeToActivePlayerHands(ctx, matchID); err != nil {
		slog.WarnContext(ctx, "add random meme after round", "err", err)
	}
	// Next round
	players, err := e.Store.ListPlayersByMatchID(ctx, matchID)
	if err != nil || len(players) == 0 {
		return err
	}
	players = filterActivePlayers(players)
	if len(players) < 2 {
		if err := e.Store.UpdateMatchStatus(ctx, matchID, "completed"); err != nil {
			return err
		}
		if e.Metrics != nil {
			e.Metrics.DecActiveMatches()
		}
		return nil
	}
	// Use GetLatestRound (not GetCurrentRound) so we still find the leader
	// of the round we just completed — GetCurrentRound filters out completed
	// rounds and would return nil here, causing the leader to never rotate.
	latest, _ := e.Store.GetLatestRound(ctx, matchID)
	var nextLeaderIndex int
	if latest != nil {
		for i, p := range players {
			if p.ID == latest.LeaderPlayerID {
				nextLeaderIndex = (i + 1) % len(players)
				break
			}
		}
	}
	nextLeader := players[nextLeaderIndex]
	roundIndex := len(roundsDone) + 1
	sit, err := e.Store.GetRandomSituationForMatch(ctx, matchID, m.SituationTagIDsForSelection())
	if err != nil {
		return err
	}
	// No more situations available — end the match instead of leaving it stuck
	// with a completed round and no next one.
	if sit == nil {
		if err := e.Store.UpdateMatchStatus(ctx, matchID, "completed"); err != nil {
			return err
		}
		if e.Metrics != nil {
			e.Metrics.DecActiveMatches()
		}
		return nil
	}
	if _, err := e.Store.CreateRound(ctx, matchID, roundIndex, nextLeader.ID, sit.ID); err != nil {
		return err
	}
	return nil
}

// TryTransitionToDecision moves round to waiting_for_decision when all non-leader players have submitted.
func (e *Engine) TryTransitionToDecision(ctx context.Context, roundID string) error {
	r, err := e.Store.GetRoundByID(ctx, roundID)
	if err != nil || r == nil || r.Status != "waiting_for_submissions" {
		return err
	}
	players, err := e.Store.ListPlayersByMatchID(ctx, r.MatchID)
	if err != nil {
		return err
	}
	expectedSubmissions := 0
	for _, p := range players {
		if p.IsActive && p.ID != r.LeaderPlayerID {
			expectedSubmissions++
		}
	}
	count, err := e.Store.CountSubmissionsForRound(ctx, roundID)
	if err != nil {
		return err
	}
	if count < expectedSubmissions {
		return nil
	}
	return e.Store.UpdateRoundStatus(ctx, roundID, "waiting_for_decision")
}

func (e *Engine) SkipWaiting(ctx context.Context, roundID string) error {
	r, err := e.Store.GetRoundByID(ctx, roundID)
	if err != nil || r == nil {
		return err
	}

	switch r.Status {
	case "waiting_for_submissions":
		count, err := e.Store.CountSubmissionsForRound(ctx, roundID)
		if err != nil {
			return err
		}
		if count == 0 {
			if err := e.Store.UpdateRoundStatus(ctx, roundID, "completed"); err != nil {
				return err
			}
			return e.advanceAfterRound(ctx, r.MatchID)
		}
		return e.Store.UpdateRoundStatus(ctx, roundID, "waiting_for_decision")
	case "waiting_for_decision":
		m, err := e.Store.GetMatchByID(ctx, r.MatchID)
		if err != nil || m == nil {
			return err
		}
		if m.WinnerMode != "vote_only" {
			if err := e.Store.UpdateRoundStatus(ctx, roundID, "completed"); err != nil {
				return err
			}
			return e.advanceAfterRound(ctx, r.MatchID)
		}
		counts, err := e.Store.VoteCountsBySubmission(ctx, roundID)
		if err != nil {
			return err
		}
		if len(counts) == 0 {
			if err := e.Store.UpdateRoundStatus(ctx, roundID, "completed"); err != nil {
				return err
			}
			return e.advanceAfterRound(ctx, r.MatchID)
		}
		return e.RecordVotes(ctx, roundID)
	default:
		return nil
	}
}

func filterActivePlayers(players []store.Player) []store.Player {
	active := make([]store.Player, 0, len(players))
	for _, p := range players {
		if p.IsActive {
			active = append(active, p)
		}
	}
	return active
}
