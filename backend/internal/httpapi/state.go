package httpapi

import (
	"context"
	"time"

	"memes-backend/internal/store"
)

// MatchState is the full state sent to clients (lobby, play, table).
type MatchState struct {
	Match        MatchStateMatch      `json:"match"`
	Players      []MatchStatePlayer   `json:"players"`
	CurrentRound *MatchStateRound     `json:"currentRound,omitempty"`
	MyHand       []MatchStateMeme     `json:"myHand,omitempty"`    // only for an authenticated player
	LastRound    *MatchStateLastRound `json:"lastRound,omitempty"` // last completed round (for winner banner)
}

type MatchStateMatch struct {
	ID               string     `json:"id"`
	Code             string     `json:"code"`
	Status           string     `json:"status"`
	HostPlayerID     string     `json:"hostPlayerId,omitempty"`
	GameStartedAt    *time.Time `json:"gameStartedAt,omitempty"`
	MaxPlayers       int        `json:"maxPlayers"`
	CardHandSize     int        `json:"cardHandSize"`
	SituationLimit   *int       `json:"situationLimit,omitempty"`
	TimeLimitSeconds *int       `json:"timeLimitSeconds,omitempty"`
	WinnerMode       string     `json:"winnerMode"`
	AllowedTagIDs    []string   `json:"allowedTagIds"`
	MemeTagIDs       []string   `json:"memeTagIds"`
	SituationTagIDs  []string   `json:"situationTagIds"`
	SituationTagMode string     `json:"situationTagMode"`
}

type MatchStatePlayer struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	JoinOrder   int    `json:"joinOrder"`
	Score       int    `json:"score"`
	IsLeader    bool   `json:"isLeader,omitempty"`
	IsActive    bool   `json:"isActive"`
}

type MatchStateRound struct {
	ID                 string                 `json:"id"`
	RoundIndex         int                    `json:"roundIndex"`
	LeaderPlayerID     string                 `json:"leaderPlayerId"`
	SituationText      string                 `json:"situationText"`
	Status             string                 `json:"status"`
	Submissions        []MatchStateSubmission `json:"submissions,omitempty"` // meme details, only during waiting_for_decision
	SubmittedPlayerIDs []string               `json:"submittedPlayerIds"`    // who has submitted (no meme data), always present
	SubmittedCount     int                    `json:"submittedCount"`        // number of submissions so far
	PlayerCount        int                    `json:"playerCount"`           // non-leader players (expected submissions)
	HasSubmitted       bool                   `json:"hasSubmitted"`          // current player has already submitted
	CanVote            bool                   `json:"canVote"`
	CanLeaderPick      bool                   `json:"canLeaderPick"`
	MySubmission       *MatchStateSubmission  `json:"mySubmission,omitempty"`
}

type MatchStateSubmission struct {
	ID         string         `json:"id"`
	PlayerID   string         `json:"playerId,omitempty"`
	PlayerName string         `json:"playerName,omitempty"`
	Meme       MatchStateMeme `json:"meme"`
}

type MatchStateMeme struct {
	ID       string  `json:"id"`
	Title    *string `json:"title,omitempty"`
	ImageURL string  `json:"imageUrl"`
}

// MatchStateLastRound holds info about the round that just completed (for winner announcement).
type MatchStateLastRound struct {
	RoundIndex    int      `json:"roundIndex"`
	SituationText string   `json:"situationText"`
	WinnerNames   []string `json:"winnerNames"`
}

func buildMatchState(ctx context.Context, s *store.Store, m *store.Match, players []store.Player, currentRound *store.Round, submissions []store.Submission, playerID string) MatchState {
	tagIDs := m.AllowedTagIDs
	if tagIDs == nil {
		tagIDs = []string{}
	}
	memeTagIDs := m.MemeTagIDs
	if memeTagIDs == nil {
		memeTagIDs = tagIDs
	}
	situationTagIDs := m.SituationTagIDs
	if situationTagIDs == nil {
		situationTagIDs = tagIDs
	}
	situationTagMode := m.SituationTagMode
	if situationTagMode == "" {
		situationTagMode = "only_selected"
	}
	state := MatchState{
		Match: MatchStateMatch{
			ID:               m.ID,
			Code:             m.Code,
			Status:           m.Status,
			MaxPlayers:       m.MaxPlayers,
			CardHandSize:     m.CardHandSize,
			WinnerMode:       m.WinnerMode,
			AllowedTagIDs:    tagIDs,
			MemeTagIDs:       memeTagIDs,
			SituationTagIDs:  situationTagIDs,
			SituationTagMode: situationTagMode,
		},
		Players: make([]MatchStatePlayer, 0, len(players)),
	}
	if m.HostPlayerID.Valid {
		state.Match.HostPlayerID = m.HostPlayerID.String
	}
	if m.GameStartedAt.Valid {
		state.Match.GameStartedAt = &m.GameStartedAt.Time
	}
	if m.SituationLimit.Valid {
		v := int(m.SituationLimit.Int32)
		state.Match.SituationLimit = &v
	}
	if m.TimeLimitSeconds.Valid {
		v := int(m.TimeLimitSeconds.Int32)
		state.Match.TimeLimitSeconds = &v
	}

	var leaderID string
	if currentRound != nil {
		leaderID = currentRound.LeaderPlayerID
	}
	for _, p := range players {
		state.Players = append(state.Players, MatchStatePlayer{
			ID:          p.ID,
			DisplayName: p.DisplayName,
			JoinOrder:   p.JoinOrder,
			Score:       p.Score,
			IsLeader:    p.ID == leaderID,
			IsActive:    p.IsActive,
		})
	}

	if currentRound != nil {
		// Count non-leader players (expected number of submissions).
		nonLeaderCount := 0
		for _, p := range players {
			if p.IsActive && p.ID != currentRound.LeaderPlayerID {
				nonLeaderCount++
			}
		}

		hasVoted := false
		if playerID != "" && currentRound.Status == "waiting_for_decision" &&
			(m.WinnerMode == "vote_only" || m.WinnerMode == "leader_and_vote") {
			var err error
			hasVoted, err = s.HasPlayerVoted(ctx, currentRound.ID, playerID)
			if err != nil {
				hasVoted = true
			}
		}

		r := MatchStateRound{
			ID:                 currentRound.ID,
			RoundIndex:         currentRound.RoundIndex,
			LeaderPlayerID:     currentRound.LeaderPlayerID,
			SituationText:      currentRound.SituationText,
			Status:             currentRound.Status,
			SubmittedPlayerIDs: make([]string, 0, len(submissions)),
			SubmittedCount:     len(submissions),
			PlayerCount:        nonLeaderCount,
		}

		// Always track who has submitted (for progress display) — no meme data here.
		for _, sub := range submissions {
			r.SubmittedPlayerIDs = append(r.SubmittedPlayerIDs, sub.PlayerID)
			if sub.PlayerID == playerID {
				r.HasSubmitted = true
			}
			var title *string
			if sub.Meme.Title.Valid {
				title = &sub.Meme.Title.String
			}
			if sub.PlayerID == playerID {
				r.MySubmission = &MatchStateSubmission{
					ID:         sub.ID,
					PlayerID:   sub.PlayerID,
					PlayerName: sub.PlayerName,
					Meme:       MatchStateMeme{ID: sub.Meme.ID, ImageURL: sub.Meme.ImageURL, Title: title},
				}
			}
		}

		// Full submission details (with meme images) only visible during decision phase.
		if currentRound.Status == "waiting_for_decision" {
			r.Submissions = make([]MatchStateSubmission, 0, len(submissions))
			for _, sub := range submissions {
				var title *string
				if sub.Meme.Title.Valid {
					title = &sub.Meme.Title.String
				}
				r.Submissions = append(r.Submissions, MatchStateSubmission{
					ID:   sub.ID,
					Meme: MatchStateMeme{ID: sub.Meme.ID, ImageURL: sub.Meme.ImageURL, Title: title},
				})
			}
		}

		if playerID != "" {
			r.CanLeaderPick = currentRound.LeaderPlayerID == playerID && currentRound.Status == "waiting_for_decision"
			r.CanVote = currentRound.LeaderPlayerID != playerID && currentRound.Status == "waiting_for_decision" &&
				(m.WinnerMode == "vote_only" || m.WinnerMode == "leader_and_vote") && !hasVoted
		}
		state.CurrentRound = &r

		// MyHand: meme objects for this player's current hand.
		if playerID != "" {
			usedMemeIDs, _ := s.UsedMemeIDs(ctx, m.ID)
			usedMemeIDSet := make(map[string]struct{}, len(usedMemeIDs))
			for _, id := range usedMemeIDs {
				usedMemeIDSet[id] = struct{}{}
			}
			seenHandIDs := make(map[string]struct{})
			for _, p := range players {
				if p.ID == playerID {
					for _, memeID := range p.CurrentHandMemeIDs {
						if _, ok := usedMemeIDSet[memeID]; ok {
							continue
						}
						if _, ok := seenHandIDs[memeID]; ok {
							continue
						}
						seenHandIDs[memeID] = struct{}{}
						mm, _ := s.GetMemeByID(ctx, memeID)
						if mm != nil {
							var title *string
							if mm.Title.Valid {
								title = &mm.Title.String
							}
							state.MyHand = append(state.MyHand, MatchStateMeme{ID: mm.ID, Title: title, ImageURL: mm.ImageURL})
						}
					}
					break
				}
			}
		}
	}

	// Last completed round — used by clients to show a winner banner.
	if m.Status == "in_progress" || m.Status == "completed" {
		lastRound, _ := s.GetLastCompletedRoundResult(ctx, m.ID)
		if lastRound != nil {
			state.LastRound = &MatchStateLastRound{
				RoundIndex:    lastRound.RoundIndex,
				SituationText: lastRound.SituationText,
				WinnerNames:   lastRound.WinnerNames,
			}
		}
	}

	return state
}
