package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/lib/pq"
)

type Store struct {
	DB *sql.DB
}

var (
	ErrMatchNotJoinable     = errors.New("match is not waiting for players")
	ErrMatchFull            = errors.New("match is full")
	ErrInvalidVote          = errors.New("vote target must be another player's submission in the same round")
	ErrAlreadySubmitted     = errors.New("player already submitted in this round")
	ErrAlreadyVoted         = errors.New("player already voted in this round")
	ErrRoundNotActive       = errors.New("round is not accepting submissions")
	ErrMemeNotInHand        = errors.New("meme is not in player's hand")
	ErrInvalidTagAssignment = errors.New("tag assignment contains an unknown, inactive, hidden, or incompatible tag")
)

func New(db *sql.DB) *Store {
	return &Store{DB: db}
}

type Match struct {
	ID                    string
	Code                  string
	Status                string
	GameStartedAt         sql.NullTime
	HostPlayerID          sql.NullString
	MaxPlayers            int
	CardHandSize          int
	SituationLimit        sql.NullInt32
	TimeLimitSeconds      sql.NullInt32
	RoundTimeLimitSeconds int
	WinnerMode            string
	AllowedTagIDs         []string
	MemeTagIDs            []string
	SituationTagIDs       []string
	SituationTagMode      string
	CreatedAt             time.Time
}

func (m *Match) MemeTagIDsForSelection() []string {
	if m == nil {
		return nil
	}
	if m.MemeTagIDs != nil {
		return m.MemeTagIDs
	}
	return m.AllowedTagIDs
}

func (m *Match) SituationTagIDsForSelection() []string {
	if m == nil {
		return nil
	}
	if m.SituationTagIDs != nil {
		return m.SituationTagIDs
	}
	return m.AllowedTagIDs
}

type Player struct {
	ID                 string
	MatchID            string
	DisplayName        string
	JoinOrder          int
	Score              int
	IsActive           bool
	CurrentHandMemeIDs []string
	CreatedAt          time.Time
}

type Round struct {
	ID                 string
	MatchID            string
	RoundIndex         int
	LeaderPlayerID     string
	SituationID        string
	SituationText      string
	Status             string
	StartedAt          sql.NullTime
	EndedAt            sql.NullTime
	WinnerModeOverride sql.NullString
	CreatedAt          time.Time
}

type Situation struct {
	ID   string
	Text string
}

type Meme struct {
	ID       string
	Title    sql.NullString
	ImageURL string
}

type Submission struct {
	ID          string
	RoundID     string
	PlayerID    string
	MemeID      string
	PlayerName  string
	Meme        Meme
	SubmittedAt time.Time
}

type CompletedRoundSubmission struct {
	ID         string
	PlayerID   string
	PlayerName string
	Meme       Meme
	IsWinner   bool
}

type CompletedRoundResult struct {
	RoundIndex    int
	SituationID   string
	SituationText string
	IsSkipped     bool
	Submissions   []CompletedRoundSubmission
}

type CreateMatchParams struct {
	MaxPlayers            int
	CardHandSize          int
	SituationLimit        *int
	TimeLimitSeconds      *int
	RoundTimeLimitSeconds int
	WinnerMode            string
	AllowedTagIDs         []string
	MemeTagIDs            []string
	SituationTagIDs       []string
	SituationTagMode      string
}

type matchQueryRower interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func createMatch(ctx context.Context, db matchQueryRower, p CreateMatchParams) (*Match, error) {
	code := generateCode()
	var situationLimit sql.NullInt32
	if p.SituationLimit != nil {
		situationLimit = sql.NullInt32{Int32: int32(*p.SituationLimit), Valid: true}
	}
	var timeLimit sql.NullInt32
	if p.TimeLimitSeconds != nil {
		timeLimit = sql.NullInt32{Int32: int32(*p.TimeLimitSeconds), Valid: true}
	}
	tagIDs := p.AllowedTagIDs
	if tagIDs == nil {
		tagIDs = []string{}
	}
	memeTagIDs := p.MemeTagIDs
	if memeTagIDs == nil {
		memeTagIDs = tagIDs
	}
	situationTagIDs := p.SituationTagIDs
	if situationTagIDs == nil {
		situationTagIDs = tagIDs
	}
	if p.SituationTagMode == "" {
		p.SituationTagMode = "only_selected"
	}
	row := db.QueryRowContext(ctx, `
		INSERT INTO matches (code, max_players, card_hand_size, situation_limit, time_limit_seconds, winner_mode, allowed_tag_ids, meme_tag_ids, situation_tag_ids, situation_tag_mode, round_time_limit_seconds)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id, code, status, game_started_at, host_player_id, max_players, card_hand_size, situation_limit, time_limit_seconds, winner_mode, allowed_tag_ids, meme_tag_ids, situation_tag_ids, situation_tag_mode, created_at, round_time_limit_seconds
	`, code, p.MaxPlayers, p.CardHandSize, situationLimit, timeLimit, p.WinnerMode, pq.Array(tagIDs), pq.Array(memeTagIDs), pq.Array(situationTagIDs), p.SituationTagMode, p.RoundTimeLimitSeconds)
	return scanMatch(row)
}

func (s *Store) CreateMatch(ctx context.Context, p CreateMatchParams) (*Match, error) {
	return createMatch(ctx, s.DB, p)
}

func (s *Store) CreateMatchWithHost(ctx context.Context, p CreateMatchParams, displayName string, tokenHash []byte) (*Match, *Player, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	m, err := createMatch(ctx, tx, p)
	if err != nil {
		return nil, nil, err
	}
	host, err := createPlayerTx(ctx, tx, CreatePlayerParams{
		MatchID:          m.ID,
		DisplayName:      displayName,
		SessionTokenHash: tokenHash,
	}, 1)
	if err != nil {
		return nil, nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE matches SET host_player_id = $1 WHERE id = $2`, host.ID, m.ID); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}

	m.HostPlayerID = sql.NullString{String: host.ID, Valid: true}
	return m, host, nil
}

func (s *Store) GetMatchByCode(ctx context.Context, code string) (*Match, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT id, code, status, game_started_at, host_player_id, max_players, card_hand_size, situation_limit, time_limit_seconds, winner_mode, allowed_tag_ids, meme_tag_ids, situation_tag_ids, situation_tag_mode, created_at, round_time_limit_seconds
		FROM matches WHERE code = $1
	`, code)
	return scanMatch(row)
}

func (s *Store) GetMatchByID(ctx context.Context, id string) (*Match, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT id, code, status, game_started_at, host_player_id, max_players, card_hand_size, situation_limit, time_limit_seconds, winner_mode, allowed_tag_ids, meme_tag_ids, situation_tag_ids, situation_tag_mode, created_at, round_time_limit_seconds
		FROM matches WHERE id = $1
	`, id)
	return scanMatch(row)
}

func scanMatch(row *sql.Row) (*Match, error) {
	var m Match
	var gameStartedAt sql.NullTime
	if err := row.Scan(
		&m.ID, &m.Code, &m.Status, &gameStartedAt, &m.HostPlayerID, &m.MaxPlayers, &m.CardHandSize,
		&m.SituationLimit, &m.TimeLimitSeconds, &m.WinnerMode, pq.Array(&m.AllowedTagIDs), pq.Array(&m.MemeTagIDs), pq.Array(&m.SituationTagIDs), &m.SituationTagMode, &m.CreatedAt, &m.RoundTimeLimitSeconds,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	m.GameStartedAt = gameStartedAt
	return &m, nil
}

func (s *Store) UpdateMatchStatus(ctx context.Context, matchID, status string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE matches SET status = $1, updated_at = now() WHERE id = $2`, status, matchID)
	return err
}

func (s *Store) CountActiveMatches(ctx context.Context) (int64, error) {
	var n int64
	if err := s.DB.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM matches
		WHERE status IN ('waiting_for_players', 'in_progress')
	`).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

func (s *Store) DeleteExpiredUnfinishedMatches(ctx context.Context, olderThan time.Duration) (int64, error) {
	cutoff := time.Now().Add(-olderThan)
	res, err := s.DB.ExecContext(ctx, `
		DELETE FROM matches
		WHERE status IN ('waiting_for_players', 'in_progress')
		  AND COALESCE(game_started_at, created_at) < $1
	`, cutoff)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) SetGameStartedAt(ctx context.Context, matchID string, t time.Time) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE matches SET game_started_at = $1, updated_at = now() WHERE id = $2`, t, matchID)
	return err
}

func (s *Store) CountPlayers(ctx context.Context, matchID string) (int, error) {
	var count int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM players WHERE match_id = $1 AND is_active = TRUE`, matchID).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) ListPlayersByMatchID(ctx context.Context, matchID string) ([]Player, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, match_id, display_name, join_order, score, is_active, COALESCE(current_hand_meme_ids, '{}'), created_at
		FROM players WHERE match_id = $1 ORDER BY join_order
	`, matchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Player
	for rows.Next() {
		var p Player
		var hand []string
		if err := rows.Scan(&p.ID, &p.MatchID, &p.DisplayName, &p.JoinOrder, &p.Score, &p.IsActive, pq.Array(&hand), &p.CreatedAt); err != nil {
			return nil, err
		}
		p.CurrentHandMemeIDs = hand
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) GetPlayerByID(ctx context.Context, playerID string) (*Player, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT id, match_id, display_name, join_order, score, is_active, COALESCE(current_hand_meme_ids, '{}'), created_at
		FROM players WHERE id = $1
	`, playerID)
	var p Player
	if err := row.Scan(&p.ID, &p.MatchID, &p.DisplayName, &p.JoinOrder, &p.Score, &p.IsActive, pq.Array(&p.CurrentHandMemeIDs), &p.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &p, nil
}

func (s *Store) GetPlayerBySessionTokenHash(ctx context.Context, tokenHash []byte) (*Player, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT id, match_id, display_name, join_order, score, is_active, COALESCE(current_hand_meme_ids, '{}'), created_at
		FROM players WHERE session_token_hash = $1
	`, tokenHash)
	var p Player
	if err := row.Scan(&p.ID, &p.MatchID, &p.DisplayName, &p.JoinOrder, &p.Score, &p.IsActive, pq.Array(&p.CurrentHandMemeIDs), &p.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &p, nil
}

type CreatePlayerParams struct {
	MatchID          string
	DisplayName      string
	SessionTokenHash []byte
}

func createPlayerTx(ctx context.Context, tx *sql.Tx, p CreatePlayerParams, joinOrder int) (*Player, error) {
	row := tx.QueryRowContext(ctx, `
		INSERT INTO players (match_id, display_name, session_token_hash, join_order)
		VALUES ($1, $2, $3, $4)
		RETURNING id, match_id, display_name, join_order, score, is_active, current_hand_meme_ids, created_at
	`, p.MatchID, p.DisplayName, p.SessionTokenHash, joinOrder)
	var player Player
	if err := row.Scan(
		&player.ID,
		&player.MatchID,
		&player.DisplayName,
		&player.JoinOrder,
		&player.Score,
		&player.IsActive,
		pq.Array(&player.CurrentHandMemeIDs),
		&player.CreatedAt,
	); err != nil {
		return nil, err
	}
	return &player, nil
}

// CreatePlayer serializes joins for one match by locking its row. Status,
// capacity and join order are checked under that lock, so concurrent requests
// cannot add players after start or exceed max_players.
func (s *Store) CreatePlayer(ctx context.Context, p CreatePlayerParams) (*Player, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var status string
	var maxPlayers, activePlayers, joinOrder int
	err = tx.QueryRowContext(ctx, `
		SELECT status, max_players,
		       (SELECT COUNT(*) FROM players WHERE match_id = matches.id AND is_active = TRUE),
		       (SELECT COALESCE(MAX(join_order), 0) + 1 FROM players WHERE match_id = matches.id)
		FROM matches
		WHERE id = $1
		FOR UPDATE
	`, p.MatchID).Scan(&status, &maxPlayers, &activePlayers, &joinOrder)
	if err != nil {
		return nil, err
	}
	if status != "waiting_for_players" {
		return nil, ErrMatchNotJoinable
	}
	if activePlayers >= maxPlayers {
		return nil, ErrMatchFull
	}

	player, err := createPlayerTx(ctx, tx, p, joinOrder)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return player, nil
}

func (s *Store) SetPlayerActive(ctx context.Context, playerID string, isActive bool) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE players SET is_active = $1 WHERE id = $2`, isActive, playerID)
	return err
}

func (s *Store) DeactivatePlayerAndTransferHost(ctx context.Context, matchID, playerID string) (string, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	var currentHostID sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT host_player_id FROM matches WHERE id = $1 FOR UPDATE`, matchID).Scan(&currentHostID); err != nil {
		return "", err
	}
	result, err := tx.ExecContext(ctx, `UPDATE players SET is_active = FALSE WHERE id = $1 AND match_id = $2`, playerID, matchID)
	if err != nil {
		return "", err
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return "", err
	}
	if rowsAffected == 0 {
		return "", sql.ErrNoRows
	}

	if !currentHostID.Valid || currentHostID.String != playerID {
		if err := tx.Commit(); err != nil {
			return "", err
		}
		return currentHostID.String, nil
	}

	var newHostID string
	err = tx.QueryRowContext(ctx, `
		SELECT id FROM players
		WHERE match_id = $1 AND is_active = TRUE
		ORDER BY join_order LIMIT 1 FOR UPDATE
	`, matchID).Scan(&newHostID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if errors.Is(err, sql.ErrNoRows) {
		newHostID = ""
		if _, err := tx.ExecContext(ctx, `UPDATE matches SET host_player_id = NULL, updated_at = now() WHERE id = $1`, matchID); err != nil {
			return "", err
		}
	} else if _, err := tx.ExecContext(ctx, `UPDATE matches SET host_player_id = $1, updated_at = now() WHERE id = $2`, newHostID, matchID); err != nil {
		return "", err
	}

	if err := tx.Commit(); err != nil {
		return "", err
	}
	return newHostID, nil
}

func (s *Store) UpdateRoundLeader(ctx context.Context, roundID, leaderPlayerID string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE rounds SET leader_player_id = $1 WHERE id = $2`, leaderPlayerID, roundID)
	return err
}

func (s *Store) IncrementPlayerScore(ctx context.Context, playerID string, delta int) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE players SET score = score + $1 WHERE id = $2`, delta, playerID)
	return err
}

// UsedSituationIDs returns situation IDs already used in this match.
func (s *Store) UsedSituationIDs(ctx context.Context, matchID string) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT situation_id FROM rounds WHERE match_id = $1`, matchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// GetRandomSituationForMatch picks a random unused situation. In only_selected
// mode it must carry at least one selected tag. In every mode, a situation that
// carries an explicit-selection tag is eligible only when every such tag was
// explicitly selected for the match.
func (s *Store) GetRandomSituationForMatch(ctx context.Context, matchID string, selectedTagIDs []string, mode string) (*Situation, error) {
	used, err := s.UsedSituationIDs(ctx, matchID)
	if err != nil {
		return nil, err
	}
	if used == nil {
		used = []string{}
	}
	if selectedTagIDs == nil {
		selectedTagIDs = []string{}
	}
	row := s.DB.QueryRowContext(ctx, `
		SELECT s.id, s.text FROM situations s
		WHERE s.is_active = TRUE
		  AND NOT (s.id = ANY($1::uuid[]))
		  AND (
			$3 <> 'only_selected'
			OR EXISTS (
				SELECT 1 FROM situation_tags st
				WHERE st.situation_id = s.id
				  AND st.tag_id = ANY($2::uuid[])
			)
		  )
		  AND NOT EXISTS (
			SELECT 1 FROM situation_tags st
			JOIN tags t ON t.id = st.tag_id
			WHERE st.situation_id = s.id
			  AND t.requires_explicit_selection = TRUE
			  AND NOT (st.tag_id = ANY($2::uuid[]))
		  )
		ORDER BY random() LIMIT 1
	`, pq.Array(used), pq.Array(selectedTagIDs), mode)
	var sit Situation
	if err := row.Scan(&sit.ID, &sit.Text); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &sit, nil
}

// GetRandomMemesForHand returns up to `count` random active memes optionally
// constrained to those carrying at least one of `allowedTagIDs`. Empty list
// → no tag filter.
func (s *Store) GetRandomMemesForHand(ctx context.Context, count int, allowedTagIDs []string) ([]Meme, error) {
	return s.GetRandomMemesForHandExcluding(ctx, count, allowedTagIDs, nil)
}

func (s *Store) GetRandomMemesForHandExcluding(ctx context.Context, count int, allowedTagIDs, excludeMemeIDs []string) ([]Meme, error) {
	if excludeMemeIDs == nil {
		excludeMemeIDs = []string{}
	}
	if len(allowedTagIDs) == 0 {
		rows, err := s.DB.QueryContext(ctx, `
			SELECT id, title, image_url FROM memes
			WHERE is_active = TRUE AND NOT (id = ANY($1::uuid[])) AND NOT EXISTS (
				SELECT 1 FROM meme_tags mt
				JOIN tags t ON t.id = mt.tag_id
				WHERE mt.meme_id = memes.id AND t.requires_explicit_selection = TRUE
			)
			ORDER BY random() LIMIT $2
		`, pq.Array(excludeMemeIDs), count)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		return scanMemes(rows)
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT m.id, m.title, m.image_url FROM memes m
		WHERE m.is_active = TRUE AND NOT (m.id = ANY($1::uuid[])) AND EXISTS (
			SELECT 1 FROM meme_tags mt
			WHERE mt.meme_id = m.id AND mt.tag_id = ANY($2::uuid[])
		) AND NOT EXISTS (
			SELECT 1 FROM meme_tags mt
			JOIN tags t ON t.id = mt.tag_id
			WHERE mt.meme_id = m.id
			  AND t.requires_explicit_selection = TRUE
			  AND NOT (mt.tag_id = ANY($2::uuid[]))
		)
		ORDER BY random() LIMIT $3
	`, pq.Array(excludeMemeIDs), pq.Array(allowedTagIDs), count)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMemes(rows)
}

func scanMemes(rows *sql.Rows) ([]Meme, error) {
	var out []Meme
	for rows.Next() {
		var m Meme
		if err := rows.Scan(&m.ID, &m.Title, &m.ImageURL); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// UsedMemeIDs returns meme IDs already submitted in this match.
func (s *Store) UsedMemeIDs(ctx context.Context, matchID string) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT DISTINCT rs.meme_id
		FROM round_submissions rs
		JOIN rounds r ON r.id = rs.round_id
		WHERE r.match_id = $1
	`, matchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// DealHandsForMatch sets each player's current_hand_meme_ids to `cardCount`
// random memes drawn from the match's meme-tag pool. A meme is dealt to at
// most one active player at a time.
func (s *Store) DealHandsForMatch(ctx context.Context, matchID string, cardCount int) error {
	m, err := s.GetMatchByID(ctx, matchID)
	if err != nil || m == nil {
		return err
	}
	players, err := s.ListPlayersByMatchID(ctx, matchID)
	if err != nil {
		return err
	}
	activePlayers := make([]Player, 0, len(players))
	for _, p := range players {
		if p.IsActive {
			activePlayers = append(activePlayers, p)
		}
	}
	pool, err := s.GetRandomMemesForHand(ctx, cardCount*len(activePlayers), m.MemeTagIDsForSelection())
	if err != nil {
		return err
	}
	pos := 0
	for _, p := range activePlayers {
		ids := make([]string, 0, cardCount)
		for len(ids) < cardCount && pos < len(pool) {
			ids = append(ids, pool[pos].ID)
			pos++
		}
		if err := s.SetPlayerHand(ctx, p.ID, ids); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) SetPlayerHand(ctx context.Context, playerID string, memeIDs []string) error {
	if memeIDs == nil {
		memeIDs = []string{}
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE players SET current_hand_meme_ids = $1 WHERE id = $2`, pq.Array(memeIDs), playerID)
	return err
}

func (s *Store) RemoveMemeFromHand(ctx context.Context, playerID, playedMemeID string) error {
	p, err := s.GetPlayerByID(ctx, playerID)
	if err != nil || p == nil {
		return err
	}
	newHand := make([]string, 0, len(p.CurrentHandMemeIDs))
	for _, id := range p.CurrentHandMemeIDs {
		if id != playedMemeID {
			newHand = append(newHand, id)
		}
	}
	return s.SetPlayerHand(ctx, playerID, newHand)
}

func (s *Store) AddRandomMemeToActivePlayerHands(ctx context.Context, matchID string) error {
	m, err := s.GetMatchByID(ctx, matchID)
	if err != nil || m == nil {
		return err
	}
	players, err := s.ListPlayersByMatchID(ctx, matchID)
	if err != nil {
		return err
	}
	excluded, err := s.UsedMemeIDs(ctx, matchID)
	if err != nil {
		return err
	}
	used := make(map[string]struct{}, len(excluded))
	for _, id := range excluded {
		used[id] = struct{}{}
	}
	held := make(map[string]struct{})
	cleanHands := make(map[string][]string, len(players))
	for _, p := range players {
		if !p.IsActive {
			continue
		}
		cleanHand := make([]string, 0, len(p.CurrentHandMemeIDs))
		changed := false
		for _, id := range p.CurrentHandMemeIDs {
			if id == "" {
				changed = true
				continue
			}
			if _, ok := used[id]; ok {
				changed = true
				continue
			}
			if _, ok := held[id]; ok {
				changed = true
				continue
			}
			held[id] = struct{}{}
			excluded = append(excluded, id)
			cleanHand = append(cleanHand, id)
		}
		cleanHands[p.ID] = cleanHand
		if changed {
			if err := s.SetPlayerHand(ctx, p.ID, cleanHand); err != nil {
				return err
			}
		}
	}
	for _, p := range players {
		if !p.IsActive {
			continue
		}
		p.CurrentHandMemeIDs = cleanHands[p.ID]
		missing := m.CardHandSize - len(p.CurrentHandMemeIDs)
		if missing <= 0 {
			continue
		}
		newCards, err := s.GetRandomMemesForHandExcluding(ctx, missing, m.MemeTagIDsForSelection(), excluded)
		if err != nil {
			return err
		}
		if len(newCards) == 0 {
			continue
		}
		next := append([]string{}, p.CurrentHandMemeIDs...)
		for _, meme := range newCards {
			next = append(next, meme.ID)
			excluded = append(excluded, meme.ID)
		}
		if err := s.SetPlayerHand(ctx, p.ID, next); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) GetMemeByID(ctx context.Context, id string) (*Meme, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT id, title, image_url FROM memes WHERE id = $1`, id)
	var m Meme
	if err := row.Scan(&m.ID, &m.Title, &m.ImageURL); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (s *Store) GetSituationByID(ctx context.Context, id string) (*Situation, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT id, text FROM situations WHERE id = $1`, id)
	var sit Situation
	if err := row.Scan(&sit.ID, &sit.Text); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &sit, nil
}

// CreateRound creates a new round; leader and situation must be set.
func (s *Store) CreateRound(ctx context.Context, matchID string, roundIndex int, leaderPlayerID, situationID string) (*Round, error) {
	row := s.DB.QueryRowContext(ctx, `
		INSERT INTO rounds (match_id, round_index, leader_player_id, situation_id, status, started_at)
		VALUES ($1, $2, $3, $4, 'waiting_for_submissions', now())
		RETURNING id, match_id, round_index, leader_player_id, situation_id, status, started_at, ended_at, winner_mode_override, created_at
	`, matchID, roundIndex, leaderPlayerID, situationID)
	var r Round
	var startedAt, endedAt sql.NullTime
	var winnerModeOverride sql.NullString
	if err := row.Scan(&r.ID, &r.MatchID, &r.RoundIndex, &r.LeaderPlayerID, &r.SituationID, &r.Status, &startedAt, &endedAt, &winnerModeOverride, &r.CreatedAt); err != nil {
		return nil, err
	}
	r.StartedAt = startedAt
	r.EndedAt = endedAt
	r.WinnerModeOverride = winnerModeOverride
	sit, _ := s.GetSituationByID(ctx, situationID)
	if sit != nil {
		r.SituationText = sit.Text
	}
	return &r, nil
}

// GetLatestRound returns the most recent round for a match regardless of
// status. Used by advanceAfterRound to find who the previous leader was so
// we can rotate to the next player.
func (s *Store) GetLatestRound(ctx context.Context, matchID string) (*Round, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT r.id, r.match_id, r.round_index, r.leader_player_id, r.situation_id, r.status, r.started_at, r.ended_at, r.winner_mode_override, r.created_at, s.text
		FROM rounds r JOIN situations s ON s.id = r.situation_id
		WHERE r.match_id = $1
		ORDER BY r.round_index DESC LIMIT 1
	`, matchID)
	return scanRoundRow(row)
}

func (s *Store) GetCurrentRound(ctx context.Context, matchID string) (*Round, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT r.id, r.match_id, r.round_index, r.leader_player_id, r.situation_id, r.status, r.started_at, r.ended_at, r.winner_mode_override, r.created_at, s.text
		FROM rounds r
		JOIN situations s ON s.id = r.situation_id
		WHERE r.match_id = $1 AND r.status != 'completed'
		ORDER BY r.round_index DESC LIMIT 1
	`, matchID)
	return scanRoundRow(row)
}

func (s *Store) GetRoundByID(ctx context.Context, roundID string) (*Round, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT r.id, r.match_id, r.round_index, r.leader_player_id, r.situation_id, r.status, r.started_at, r.ended_at, r.winner_mode_override, r.created_at, s.text
		FROM rounds r JOIN situations s ON s.id = r.situation_id WHERE r.id = $1
	`, roundID)
	return scanRoundRow(row)
}

func scanRoundRow(row *sql.Row) (*Round, error) {
	var r Round
	var startedAt, endedAt sql.NullTime
	var winnerModeOverride sql.NullString
	if err := row.Scan(&r.ID, &r.MatchID, &r.RoundIndex, &r.LeaderPlayerID, &r.SituationID, &r.Status, &startedAt, &endedAt, &winnerModeOverride, &r.CreatedAt, &r.SituationText); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	r.StartedAt = startedAt
	r.EndedAt = endedAt
	r.WinnerModeOverride = winnerModeOverride
	return &r, nil
}

func (s *Store) UpdateRoundStatus(ctx context.Context, roundID, status string) error {
	if status == "completed" {
		_, err := s.DB.ExecContext(ctx, `UPDATE rounds SET status = 'completed', ended_at = now() WHERE id = $1`, roundID)
		return err
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE rounds SET status = $1 WHERE id = $2`, status, roundID)
	return err
}

func (s *Store) CompleteRoundAsSkipped(ctx context.Context, matchID, roundID, actorPlayerID string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		UPDATE rounds
		SET status = 'completed', ended_at = now()
		WHERE id = $1 AND match_id = $2
		  AND status IN ('waiting_for_submissions', 'waiting_for_decision')
	`, roundID, matchID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrRoundNotActive
	}
	if err := insertGameEventTx(ctx, tx, matchID, roundID, actorPlayerID, "round_skipped", nil); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) CompleteRoundWithWinners(
	ctx context.Context,
	matchID, roundID string,
	winnerPlayerIDs []string,
	eventType string,
	payload interface{},
) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		UPDATE rounds
		SET status = 'completed', ended_at = now()
		WHERE id = $1 AND match_id = $2
		  AND status = 'waiting_for_decision'
	`, roundID, matchID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrRoundNotActive
	}

	for _, playerID := range winnerPlayerIDs {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO round_winners (round_id, player_id) VALUES ($1, $2)
		`, roundID, playerID); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `
			UPDATE players SET score = score + 1 WHERE id = $1 AND match_id = $2
		`, playerID, matchID)
		if err != nil {
			return err
		}
		updated, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if updated != 1 {
			return fmt.Errorf("winner player %s does not belong to match %s", playerID, matchID)
		}
	}
	if err := insertGameEventTx(ctx, tx, matchID, roundID, "", eventType, payload); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) UpdateRoundStatusIfCurrent(ctx context.Context, roundID, from, to string) (bool, error) {
	query := `UPDATE rounds SET status = $1 WHERE id = $2 AND status = $3`
	if to == "completed" {
		query = `UPDATE rounds SET status = $1, ended_at = now() WHERE id = $2 AND status = $3`
	}
	result, err := s.DB.ExecContext(ctx, query, to, roundID, from)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected == 1, nil
}

func (s *Store) AddSubmission(ctx context.Context, matchID, roundID, playerID, memeID string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var status string
	if err := tx.QueryRowContext(ctx, `
		SELECT status FROM rounds WHERE id = $1 AND match_id = $2 FOR UPDATE
	`, roundID, matchID).Scan(&status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrRoundNotActive
		}
		return err
	}
	if status != "waiting_for_submissions" {
		return ErrRoundNotActive
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO round_submissions (round_id, player_id, meme_id) VALUES ($1, $2, $3)
	`, roundID, playerID, memeID); err != nil {
		return mapSubmissionError(err)
	}

	result, err := tx.ExecContext(ctx, `
		UPDATE players
		SET current_hand_meme_ids = array_remove(current_hand_meme_ids, $1::uuid)
		WHERE id = $2
		  AND match_id = $3
		  AND is_active = TRUE
		  AND $1::uuid = ANY(current_hand_meme_ids)
	`, memeID, playerID, matchID)
	if err != nil {
		return err
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if updated != 1 {
		return ErrMemeNotInHand
	}

	if err := insertGameEventTx(ctx, tx, matchID, roundID, playerID, "meme_submitted", map[string]string{"meme_id": memeID}); err != nil {
		return err
	}
	return tx.Commit()
}

func mapSubmissionError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) &&
		pgErr.Code == "23505" &&
		pgErr.ConstraintName == "round_submissions_round_id_player_id_key" {
		return ErrAlreadySubmitted
	}
	return err
}

func insertGameEventTx(ctx context.Context, tx *sql.Tx, matchID, roundID, playerID, eventType string, payload interface{}) error {
	var b []byte
	if payload != nil {
		var err error
		b, err = json.Marshal(payload)
		if err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO game_events (match_id, round_id, player_id, event_type, payload)
		VALUES ($1, $2, $3, $4, $5)
	`, nilIfEmpty(matchID), nilIfEmpty(roundID), nilIfEmpty(playerID), eventType, b)
	return err
}

func (s *Store) ListSubmissionsForRound(ctx context.Context, roundID string) ([]Submission, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT rs.id, rs.round_id, rs.player_id, rs.meme_id, rs.submitted_at, p.display_name, m.title, m.image_url
		FROM round_submissions rs
		JOIN players p ON p.id = rs.player_id
		JOIN memes m ON m.id = rs.meme_id
		WHERE rs.round_id = $1 ORDER BY rs.id
	`, roundID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Submission
	for rows.Next() {
		var sub Submission
		var title sql.NullString
		if err := rows.Scan(&sub.ID, &sub.RoundID, &sub.PlayerID, &sub.MemeID, &sub.SubmittedAt, &sub.PlayerName, &title, &sub.Meme.ImageURL); err != nil {
			return nil, err
		}
		sub.Meme.ID = sub.MemeID
		sub.Meme.Title = title
		out = append(out, sub)
	}
	return out, rows.Err()
}

func (s *Store) CountSubmissionsForRound(ctx context.Context, roundID string) (int, error) {
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM round_submissions WHERE round_id = $1`, roundID).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

func (s *Store) AddVote(ctx context.Context, roundID, voterPlayerID, submissionID string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var status string
	if err := tx.QueryRowContext(ctx, `
		SELECT status FROM rounds WHERE id = $1 FOR UPDATE
	`, roundID).Scan(&status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrRoundNotActive
		}
		return err
	}
	if status != "waiting_for_decision" {
		return ErrRoundNotActive
	}

	result, err := tx.ExecContext(ctx, `
		INSERT INTO round_votes (round_id, voter_player_id, submission_id)
		SELECT $1, $2, rs.id
		FROM round_submissions rs
		WHERE rs.id = $3
		  AND rs.round_id = $1
		  AND rs.player_id <> $2
	`, roundID, voterPlayerID, submissionID)
	if err != nil {
		return mapVoteError(err)
	}
	inserted, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if inserted != 1 {
		return ErrInvalidVote
	}
	return tx.Commit()
}

func mapVoteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) &&
		pgErr.Code == "23505" &&
		pgErr.ConstraintName == "round_votes_round_id_voter_player_id_key" {
		return ErrAlreadyVoted
	}
	return err
}

func (s *Store) CountVotesForRound(ctx context.Context, roundID string) (int, error) {
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM round_votes WHERE round_id = $1`, roundID).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

func (s *Store) HasPlayerVoted(ctx context.Context, roundID, playerID string) (bool, error) {
	var voted bool
	err := s.DB.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM round_votes WHERE round_id = $1 AND voter_player_id = $2
		)
	`, roundID, playerID).Scan(&voted)
	return voted, err
}

// VoteCountsBySubmission returns map[submissionID]vote_count for a round.
func (s *Store) VoteCountsBySubmission(ctx context.Context, roundID string) (map[string]int, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT submission_id, COUNT(*) FROM round_votes WHERE round_id = $1 GROUP BY submission_id
	`, roundID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]int)
	for rows.Next() {
		var subID string
		var c int
		if err := rows.Scan(&subID, &c); err != nil {
			return nil, err
		}
		out[subID] = c
	}
	return out, rows.Err()
}

// AddRoundWinners records winner player(s) for the round (e.g. leader pick or vote tie).
func (s *Store) AddRoundWinners(ctx context.Context, roundID string, playerIDs []string) error {
	for _, pid := range playerIDs {
		_, err := s.DB.ExecContext(ctx, `INSERT INTO round_winners (round_id, player_id) VALUES ($1, $2)`, roundID, pid)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) InsertGameEvent(ctx context.Context, matchID, roundID, playerID, eventType string, payload interface{}) error {
	var b []byte
	if payload != nil {
		var err error
		b, err = json.Marshal(payload)
		if err != nil {
			return err
		}
	}
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO game_events (match_id, round_id, player_id, event_type, payload)
		VALUES ($1, $2, $3, $4, $5)
	`, nilIfEmpty(matchID), nilIfEmpty(roundID), nilIfEmpty(playerID), eventType, b)
	return err
}

// LastRoundResult holds info about the most recently completed round.
type LastRoundResult struct {
	RoundIndex    int
	SituationText string
	WinnerNames   []string
	IsSkipped     bool
}

// GetLastCompletedRoundResult returns the most recently completed round with winner display names.
func (s *Store) GetLastCompletedRoundResult(ctx context.Context, matchID string) (*LastRoundResult, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT r.id, r.round_index, si.text,
			EXISTS (
				SELECT 1 FROM game_events ge
				WHERE ge.round_id = r.id AND ge.event_type = 'round_skipped'
			) AS is_skipped
		FROM rounds r
		JOIN situations si ON si.id = r.situation_id
		WHERE r.match_id = $1 AND r.status = 'completed'
		ORDER BY r.round_index DESC LIMIT 1
	`, matchID)
	var roundID, text string
	var idx int
	var isSkipped bool
	if err := row.Scan(&roundID, &idx, &text, &isSkipped); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT p.display_name FROM round_winners rw
		JOIN players p ON p.id = rw.player_id
		WHERE rw.round_id = $1
	`, roundID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := make([]string, 0)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return &LastRoundResult{
		RoundIndex:    idx,
		SituationText: text,
		WinnerNames:   names,
		IsSkipped:     isSkipped,
	}, rows.Err()
}

func (s *Store) ListCompletedRoundResults(ctx context.Context, matchID string) ([]CompletedRoundResult, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT
			r.round_index,
			r.situation_id,
			si.text,
			EXISTS (
				SELECT 1 FROM game_events ge
				WHERE ge.round_id = r.id AND ge.event_type = 'round_skipped'
			) AS is_skipped,
			rs.id,
			rs.player_id,
			p.display_name,
			m.id,
			m.title,
			m.image_url,
			(rw.player_id IS NOT NULL) AS is_winner
		FROM rounds r
		JOIN situations si ON si.id = r.situation_id
		LEFT JOIN round_submissions rs ON rs.round_id = r.id
		LEFT JOIN players p ON p.id = rs.player_id
		LEFT JOIN memes m ON m.id = rs.meme_id
		LEFT JOIN round_winners rw ON rw.round_id = r.id AND rw.player_id = rs.player_id
		WHERE r.match_id = $1 AND r.status = 'completed'
		ORDER BY r.round_index ASC, is_winner DESC, rs.submitted_at ASC
	`, matchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []CompletedRoundResult
	roundByIndex := map[int]int{}
	for rows.Next() {
		var roundIndex int
		var situationID, situationText string
		var isSkipped bool
		var subID, playerID, playerName, memeID, imageURL sql.NullString
		var title sql.NullString
		var isWinner bool
		if err := rows.Scan(&roundIndex, &situationID, &situationText, &isSkipped, &subID, &playerID, &playerName, &memeID, &title, &imageURL, &isWinner); err != nil {
			return nil, err
		}
		idx, ok := roundByIndex[roundIndex]
		if !ok {
			out = append(out, CompletedRoundResult{
				RoundIndex:    roundIndex,
				SituationID:   situationID,
				SituationText: situationText,
				IsSkipped:     isSkipped,
				Submissions:   make([]CompletedRoundSubmission, 0),
			})
			idx = len(out) - 1
			roundByIndex[roundIndex] = idx
		}
		if !subID.Valid {
			continue
		}
		out[idx].Submissions = append(out[idx].Submissions, CompletedRoundSubmission{
			ID:         subID.String,
			PlayerID:   playerID.String,
			PlayerName: playerName.String,
			Meme:       Meme{ID: memeID.String, Title: title, ImageURL: imageURL.String},
			IsWinner:   isWinner,
		})
	}
	return out, rows.Err()
}

func nilIfEmpty(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

// ─── Tags ──────────────────────────────────────────────────────────────────
//
// Tags replace the old meme_categories / situation_categories split. A single
// flat tag namespace shared between memes and situations, with `applies_to`
// hiding mismatches in the admin UI and `is_filterable` / `is_safe_default`
// driving CreateMatch behaviour.

type Tag struct {
	ID                        string
	Slug                      string
	Label                     string
	AppliesTo                 string // 'meme' | 'situation' | 'both'
	IsFilterable              bool
	IsSafeDefault             bool
	RequiresExplicitSelection bool
	IsActive                  bool
	CreatedAt                 time.Time
}

type ListTagsOpts struct {
	// AppliesTo, when non-empty, returns only tags whose applies_to matches OR
	// equals 'both'. Pass "meme" to fetch tags applicable to memes (incl. both).
	AppliesTo string
	// FilterableOnly omits tags with is_filterable=false. Used by the public
	// CreateMatch endpoint so internal grouping tags don't show up.
	FilterableOnly bool
	// IncludeArchived is reserved for the admin taxonomy view. Public callers
	// leave it false so archived tags cannot be selected for new matches.
	IncludeArchived bool
}

func (s *Store) ListTags(ctx context.Context, opts ListTagsOpts) ([]Tag, error) {
	q := `SELECT id, slug, label, applies_to, is_filterable, is_safe_default, requires_explicit_selection, is_active, created_at FROM tags WHERE 1=1`
	var args []interface{}
	if !opts.IncludeArchived {
		q += " AND is_active = TRUE"
	}
	if opts.AppliesTo != "" {
		args = append(args, opts.AppliesTo)
		q += fmt.Sprintf(" AND (applies_to = $%d OR applies_to = 'both')", len(args))
	}
	if opts.FilterableOnly {
		q += " AND is_filterable = TRUE"
	}
	q += " ORDER BY label"
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Tag
	for rows.Next() {
		var t Tag
		if err := rows.Scan(&t.ID, &t.Slug, &t.Label, &t.AppliesTo, &t.IsFilterable, &t.IsSafeDefault, &t.RequiresExplicitSelection, &t.IsActive, &t.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

type CreateTagParams struct {
	Slug                      string
	Label                     string
	AppliesTo                 string // defaults to 'both'
	IsFilterable              bool
	IsSafeDefault             bool
	RequiresExplicitSelection bool
}

func (s *Store) CreateTag(ctx context.Context, p CreateTagParams) (*Tag, error) {
	if p.AppliesTo == "" {
		p.AppliesTo = "both"
	}
	if p.IsSafeDefault && p.RequiresExplicitSelection {
		return nil, errors.New("tag cannot be default and explicit-only at the same time")
	}
	if (p.IsSafeDefault || p.RequiresExplicitSelection) && !p.IsFilterable {
		return nil, errors.New("default and explicit-only tags must be visible to players")
	}
	row := s.DB.QueryRowContext(ctx, `
		INSERT INTO tags (slug, label, applies_to, is_filterable, is_safe_default, requires_explicit_selection)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, slug, label, applies_to, is_filterable, is_safe_default, requires_explicit_selection, is_active, created_at
	`, p.Slug, p.Label, p.AppliesTo, p.IsFilterable, p.IsSafeDefault, p.RequiresExplicitSelection)
	var t Tag
	if err := row.Scan(&t.ID, &t.Slug, &t.Label, &t.AppliesTo, &t.IsFilterable, &t.IsSafeDefault, &t.RequiresExplicitSelection, &t.IsActive, &t.CreatedAt); err != nil {
		return nil, err
	}
	return &t, nil
}

type UpdateTagParams struct {
	Label                     *string
	AppliesTo                 *string
	IsFilterable              *bool
	IsSafeDefault             *bool
	RequiresExplicitSelection *bool
	IsActive                  *bool
}

func (s *Store) UpdateTag(ctx context.Context, id string, p UpdateTagParams) (*Tag, error) {
	current, err := s.getTagByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, sql.ErrNoRows
	}
	nextSafeDefault := current.IsSafeDefault
	if p.IsSafeDefault != nil {
		nextSafeDefault = *p.IsSafeDefault
	}
	nextRequiresExplicit := current.RequiresExplicitSelection
	if p.RequiresExplicitSelection != nil {
		nextRequiresExplicit = *p.RequiresExplicitSelection
	}
	nextFilterable := current.IsFilterable
	if p.IsFilterable != nil {
		nextFilterable = *p.IsFilterable
	}
	if nextSafeDefault && nextRequiresExplicit {
		return nil, errors.New("tag cannot be default and explicit-only at the same time")
	}
	if (nextSafeDefault || nextRequiresExplicit) && !nextFilterable {
		return nil, errors.New("default and explicit-only tags must be visible to players")
	}
	sets := []string{}
	args := []interface{}{}
	if p.Label != nil {
		args = append(args, *p.Label)
		sets = append(sets, fmt.Sprintf("label = $%d", len(args)))
	}
	if p.AppliesTo != nil {
		args = append(args, *p.AppliesTo)
		sets = append(sets, fmt.Sprintf("applies_to = $%d", len(args)))
	}
	if p.IsFilterable != nil {
		args = append(args, *p.IsFilterable)
		sets = append(sets, fmt.Sprintf("is_filterable = $%d", len(args)))
	}
	if p.IsSafeDefault != nil {
		args = append(args, *p.IsSafeDefault)
		sets = append(sets, fmt.Sprintf("is_safe_default = $%d", len(args)))
	}
	if p.RequiresExplicitSelection != nil {
		args = append(args, *p.RequiresExplicitSelection)
		sets = append(sets, fmt.Sprintf("requires_explicit_selection = $%d", len(args)))
	}
	if p.IsActive != nil {
		args = append(args, *p.IsActive)
		sets = append(sets, fmt.Sprintf("is_active = $%d", len(args)))
	}
	if len(sets) == 0 {
		// Nothing to update; just return the current row.
		return s.getTagByID(ctx, id)
	}
	args = append(args, id)
	q := fmt.Sprintf(`UPDATE tags SET %s WHERE id = $%d
		RETURNING id, slug, label, applies_to, is_filterable, is_safe_default, requires_explicit_selection, is_active, created_at`,
		strings.Join(sets, ", "), len(args))
	row := s.DB.QueryRowContext(ctx, q, args...)
	var t Tag
	if err := row.Scan(&t.ID, &t.Slug, &t.Label, &t.AppliesTo, &t.IsFilterable, &t.IsSafeDefault, &t.RequiresExplicitSelection, &t.IsActive, &t.CreatedAt); err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Store) getTagByID(ctx context.Context, id string) (*Tag, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT id, slug, label, applies_to, is_filterable, is_safe_default, requires_explicit_selection, is_active, created_at
		FROM tags WHERE id = $1
	`, id)
	var t Tag
	if err := row.Scan(&t.ID, &t.Slug, &t.Label, &t.AppliesTo, &t.IsFilterable, &t.IsSafeDefault, &t.RequiresExplicitSelection, &t.IsActive, &t.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &t, nil
}

func (s *Store) DeleteTag(ctx context.Context, id string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE tags SET is_active = FALSE WHERE id = $1`, id)
	return err
}

// SetMemeTags replaces the tag set for a meme (delete-all + insert-all).
// Wrapped in a transaction so we don't end up with a half-replaced set on
// failure.
func (s *Store) SetMemeTags(ctx context.Context, memeID string, tagIDs []string) error {
	return setEntityTags(ctx, s, "meme_tags", "meme_id", "meme", memeID, tagIDs)
}

func (s *Store) SetSituationTags(ctx context.Context, situationID string, tagIDs []string) error {
	return setEntityTags(ctx, s, "situation_tags", "situation_id", "situation", situationID, tagIDs)
}

func setEntityTags(ctx context.Context, s *Store, table, fkCol, appliesTo, entityID string, tagIDs []string) error {
	if err := s.validateTagIDs(ctx, tagIDs, appliesTo, false); err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := replaceTags(ctx, tx, table, fkCol, entityID, tagIDs); err != nil {
		return err
	}
	return tx.Commit()
}

func replaceTags(ctx context.Context, tx *sql.Tx, table, fkCol, entityID string, tagIDs []string) error {
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE %s = $1`, table, fkCol), entityID); err != nil {
		return err
	}
	for _, tagID := range tagIDs {
		if tagID == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			fmt.Sprintf(`INSERT INTO %s (%s, tag_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, table, fkCol),
			entityID, tagID,
		); err != nil {
			return err
		}
	}
	return nil
}

// ValidateSelectableTagIDs verifies tag IDs received from the public match
// settings. Only active, player-visible tags that apply to the requested
// content type may be selected.
func (s *Store) ValidateSelectableTagIDs(ctx context.Context, tagIDs []string, appliesTo string) error {
	return s.validateTagIDs(ctx, tagIDs, appliesTo, true)
}

func (s *Store) validateTagIDs(ctx context.Context, tagIDs []string, appliesTo string, requireFilterable bool) error {
	if appliesTo != "meme" && appliesTo != "situation" {
		return fmt.Errorf("%w: invalid content type", ErrInvalidTagAssignment)
	}
	unique := make([]string, 0, len(tagIDs))
	seen := make(map[string]struct{}, len(tagIDs))
	for _, rawID := range tagIDs {
		id := strings.TrimSpace(rawID)
		if id == "" {
			return fmt.Errorf("%w: empty tag ID", ErrInvalidTagAssignment)
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	if len(unique) == 0 {
		return nil
	}

	query := `
		SELECT COUNT(*)
		FROM tags
		WHERE id = ANY($1::uuid[])
		  AND is_active = TRUE
		  AND (applies_to = $2 OR applies_to = 'both')
	`
	if requireFilterable {
		query += ` AND is_filterable = TRUE`
	}
	var validCount int
	if err := s.DB.QueryRowContext(ctx, query, pq.Array(unique), appliesTo).Scan(&validCount); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return fmt.Errorf("%w: malformed tag ID", ErrInvalidTagAssignment)
		}
		return err
	}
	if validCount != len(unique) {
		return ErrInvalidTagAssignment
	}
	return nil
}

// ─── Admin / content management ────────────────────────────────────────────

type MemeListItem struct {
	ID       string
	Title    sql.NullString
	ImageURL string
	Language sql.NullString
	TagIDs   []string // populated by ListMemes/GetMemeRaw
	TagSlugs []string // human-readable mirror of TagIDs
	IsActive bool
}

type SituationListItem struct {
	ID       string
	Text     string
	Language sql.NullString
	TagIDs   []string
	TagSlugs []string
	IsActive bool
}

type Suggestion struct {
	ID              string
	Kind            string
	Title           sql.NullString
	ImageURL        sql.NullString
	Text            sql.NullString
	Language        sql.NullString
	Notes           sql.NullString
	TagIDs          []string
	SubmitterIPHash string
	Status          string
	MemeID          sql.NullString
	SituationID     sql.NullString
	ModerationNote  sql.NullString
	CreatedAt       time.Time
	UpdatedAt       time.Time
	ReviewedAt      sql.NullTime
}

type CreateMemeParams struct {
	Title       string
	ImageURL    string
	ImageSHA256 string
	Language    string
	TagIDs      []string
	IsActive    bool
}

type UpdateMemeParams struct {
	Title    *string
	Language *string
	TagIDs   []string
	IsActive *bool
}

type AdminSummary struct {
	MemesTotal         int64
	MemesActive        int64
	MemesHidden        int64
	SituationsTotal    int64
	SituationsActive   int64
	SituationsHidden   int64
	TagsTotal          int64
	SuggestionsTotal   int64
	SuggestionsPending int64
	MatchesTotal       int64
	MatchesActive      int64
}

type CreateSituationParams struct {
	Text     string
	Language string
	TagIDs   []string
	IsActive bool
}

type UpdateSituationParams struct {
	Text     *string
	Language *string
	TagIDs   []string
	IsActive *bool
}

func (s *Store) CreateMeme(ctx context.Context, p CreateMemeParams) (*MemeListItem, error) {
	if err := s.validateTagIDs(ctx, p.TagIDs, "meme", false); err != nil {
		return nil, err
	}
	var title interface{}
	if p.Title != "" {
		title = p.Title
	}
	var language interface{}
	if p.Language != "" {
		language = p.Language
	}
	var imageSHA256 interface{}
	if p.ImageSHA256 != "" {
		imageSHA256 = p.ImageSHA256
	}
	// Publish the meme and its explicit-only tags in one transaction.
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	row := tx.QueryRowContext(ctx, `
		INSERT INTO memes (title, image_url, image_sha256, language, is_active)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, title, image_url, language, is_active
	`, title, p.ImageURL, imageSHA256, language, p.IsActive)
	var m MemeListItem
	if err := row.Scan(&m.ID, &m.Title, &m.ImageURL, &m.Language, &m.IsActive); err != nil {
		return nil, err
	}
	if len(p.TagIDs) > 0 {
		if err := replaceTags(ctx, tx, "meme_tags", "meme_id", m.ID, p.TagIDs); err != nil {
			return nil, err
		}
	}
	if err := populateMemeTags(ctx, tx, &m); err != nil {
		return nil, err
	}
	return &m, tx.Commit()
}

func (s *Store) UpdateMeme(ctx context.Context, id string, p UpdateMemeParams) (*MemeListItem, error) {
	if p.TagIDs != nil {
		if err := s.validateTagIDs(ctx, p.TagIDs, "meme", false); err != nil {
			return nil, err
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	// Do not publish a previously hidden meme until its final tags are in place.
	var m MemeListItem
	err = tx.QueryRowContext(ctx, `
		UPDATE memes
		SET title = CASE WHEN $1::text IS NULL THEN title ELSE NULLIF(trim($1), '') END,
		    language = CASE WHEN $2::text IS NULL THEN language ELSE NULLIF(trim($2), '') END,
		    is_active = COALESCE($3, is_active)
		WHERE id = $4
		RETURNING id, title, image_url, language, is_active
	`, p.Title, p.Language, p.IsActive, id).Scan(&m.ID, &m.Title, &m.ImageURL, &m.Language, &m.IsActive)
	if err != nil {
		return nil, err
	}
	if p.TagIDs != nil {
		if err := replaceTags(ctx, tx, "meme_tags", "meme_id", id, p.TagIDs); err != nil {
			return nil, err
		}
	}
	if err := populateMemeTags(ctx, tx, &m); err != nil {
		return nil, err
	}
	return &m, tx.Commit()
}

func (s *Store) UpdateMemeImage(ctx context.Context, id, imageURL string) (*MemeListItem, error) {
	return s.UpdateMemeImageWithHash(ctx, id, imageURL, "")
}

func (s *Store) UpdateMemeImageWithHash(ctx context.Context, id, imageURL, imageSHA256 string) (*MemeListItem, error) {
	if strings.TrimSpace(imageURL) == "" {
		return nil, errors.New("imageURL required")
	}
	var imageSHA256Arg interface{}
	if imageSHA256 != "" {
		imageSHA256Arg = imageSHA256
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE memes SET image_url = $1, image_sha256 = $2 WHERE id = $3`, imageURL, imageSHA256Arg, id); err != nil {
		return nil, err
	}
	return s.GetMemeRaw(ctx, id)
}

func (s *Store) MemeImageHashExists(ctx context.Context, imageSHA256, excludeID string) (bool, error) {
	if strings.TrimSpace(imageSHA256) == "" {
		return false, nil
	}
	q := `SELECT EXISTS (SELECT 1 FROM memes WHERE image_sha256 = $1`
	args := []interface{}{imageSHA256}
	if excludeID != "" {
		args = append(args, excludeID)
		q += fmt.Sprintf(" AND id <> $%d", len(args))
	}
	q += `)`
	var exists bool
	if err := s.DB.QueryRowContext(ctx, q, args...).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

func (s *Store) BulkUpdateMemeTags(ctx context.Context, ids, addTagIDs, removeTagIDs []string) error {
	if err := s.validateTagIDs(ctx, addTagIDs, "meme", false); err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, memeID := range ids {
		for _, tagID := range removeTagIDs {
			if strings.TrimSpace(tagID) == "" {
				continue
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM meme_tags WHERE meme_id = $1 AND tag_id = $2`, memeID, tagID); err != nil {
				return err
			}
		}
		for _, tagID := range addTagIDs {
			if strings.TrimSpace(tagID) == "" {
				continue
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO meme_tags (meme_id, tag_id)
				VALUES ($1, $2)
				ON CONFLICT DO NOTHING
			`, memeID, tagID); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

type ListMemesOpts struct {
	Active *bool
	TagID  string // exact tag ID filter; empty = no tag filter
	Query  string // ILIKE on title, language or a linked tag
	Limit  int
	Offset int
}

func (s *Store) ListMemes(ctx context.Context, opts ListMemesOpts) ([]MemeListItem, int, error) {
	if opts.Limit <= 0 || opts.Limit > 500 {
		opts.Limit = 100
	}
	q := `
		SELECT m.id, m.title, m.image_url, m.language, m.is_active
		FROM memes m
		WHERE 1=1
	`
	args := []interface{}{}
	if opts.Active != nil {
		args = append(args, *opts.Active)
		q += fmt.Sprintf(" AND m.is_active=$%d", len(args))
	}
	if opts.TagID != "" {
		args = append(args, opts.TagID)
		q += fmt.Sprintf(" AND EXISTS (SELECT 1 FROM meme_tags mt WHERE mt.meme_id = m.id AND mt.tag_id = $%d)", len(args))
	}
	if opts.Query != "" {
		args = append(args, "%"+opts.Query+"%")
		q += fmt.Sprintf(` AND (m.title ILIKE $%[1]d OR m.language ILIKE $%[1]d OR EXISTS (
			SELECT 1 FROM meme_tags mt JOIN tags t ON mt.tag_id = t.id
			WHERE mt.meme_id = m.id AND (t.slug ILIKE $%[1]d OR t.label ILIKE $%[1]d)
		))`, len(args))
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, "SELECT count(*) FROM ("+q+") filtered", args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, opts.Limit, opts.Offset)
	q += fmt.Sprintf(" ORDER BY m.created_at DESC, m.id DESC LIMIT $%d OFFSET $%d", len(args)-1, len(args))

	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []MemeListItem
	for rows.Next() {
		var m MemeListItem
		if err := rows.Scan(&m.ID, &m.Title, &m.ImageURL, &m.Language, &m.IsActive); err != nil {
			return nil, 0, err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	// One round-trip per page to backfill tags rather than N+1.
	if err := s.attachMemeTags(ctx, out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func populateMemeTags(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, m *MemeListItem) error {
	rows, err := db.QueryContext(ctx, `
		SELECT t.id, t.slug FROM meme_tags mt
		JOIN tags t ON t.id = mt.tag_id
		WHERE mt.meme_id = $1
	`, m.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, slug string
		if err := rows.Scan(&id, &slug); err != nil {
			return err
		}
		m.TagIDs = append(m.TagIDs, id)
		m.TagSlugs = append(m.TagSlugs, slug)
	}
	return rows.Err()
}

func (s *Store) attachMemeTags(ctx context.Context, items []MemeListItem) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]string, len(items))
	for i, m := range items {
		ids[i] = m.ID
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT mt.meme_id, t.id, t.slug FROM meme_tags mt
		JOIN tags t ON t.id = mt.tag_id
		WHERE mt.meme_id = ANY($1::uuid[])
	`, pq.Array(ids))
	if err != nil {
		return err
	}
	defer rows.Close()
	byID := make(map[string]*MemeListItem, len(items))
	for i := range items {
		byID[items[i].ID] = &items[i]
	}
	for rows.Next() {
		var memeID, tagID, slug string
		if err := rows.Scan(&memeID, &tagID, &slug); err != nil {
			return err
		}
		if m, ok := byID[memeID]; ok {
			m.TagIDs = append(m.TagIDs, tagID)
			m.TagSlugs = append(m.TagSlugs, slug)
		}
	}
	return rows.Err()
}

// GetMemeRaw returns a MemeListItem (with tags) used by deletion to know the file path.
func (s *Store) GetMemeRaw(ctx context.Context, id string) (*MemeListItem, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT m.id, m.title, m.image_url, m.language, m.is_active FROM memes m WHERE m.id = $1
	`, id)
	var m MemeListItem
	if err := row.Scan(&m.ID, &m.Title, &m.ImageURL, &m.Language, &m.IsActive); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if err := populateMemeTags(ctx, s.DB, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *Store) DeleteMeme(ctx context.Context, id string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE memes SET is_active = FALSE WHERE id = $1`, id)
	return err
}

func (s *Store) AdminSummary(ctx context.Context) (*AdminSummary, error) {
	var out AdminSummary
	if err := s.DB.QueryRowContext(ctx, `
		SELECT
			(SELECT count(*) FROM memes),
			(SELECT count(*) FROM memes WHERE is_active = TRUE),
			(SELECT count(*) FROM memes WHERE is_active = FALSE),
			(SELECT count(*) FROM situations),
			(SELECT count(*) FROM situations WHERE is_active = TRUE),
			(SELECT count(*) FROM situations WHERE is_active = FALSE),
			(SELECT count(*) FROM tags),
			(SELECT count(*) FROM suggestions),
			(SELECT count(*) FROM suggestions WHERE status = 'pending'),
			(SELECT count(*) FROM matches),
			(SELECT count(*) FROM matches WHERE status IN ('waiting_for_players', 'in_progress'))
	`).Scan(
		&out.MemesTotal, &out.MemesActive, &out.MemesHidden,
		&out.SituationsTotal, &out.SituationsActive, &out.SituationsHidden,
		&out.TagsTotal, &out.SuggestionsTotal, &out.SuggestionsPending,
		&out.MatchesTotal, &out.MatchesActive,
	); err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *Store) CreateSituation(ctx context.Context, p CreateSituationParams) (*SituationListItem, error) {
	if err := s.validateTagIDs(ctx, p.TagIDs, "situation", false); err != nil {
		return nil, err
	}
	var language interface{}
	if p.Language != "" {
		language = p.Language
	}
	row := s.DB.QueryRowContext(ctx, `
		INSERT INTO situations (text, language, is_active)
		VALUES ($1, $2, $3)
		RETURNING id, text, language, is_active
	`, p.Text, language, p.IsActive)
	var si SituationListItem
	if err := row.Scan(&si.ID, &si.Text, &si.Language, &si.IsActive); err != nil {
		return nil, err
	}
	if len(p.TagIDs) > 0 {
		if err := s.SetSituationTags(ctx, si.ID, p.TagIDs); err != nil {
			return nil, err
		}
	}
	if err := s.populateSituationTags(ctx, &si); err != nil {
		return nil, err
	}
	return &si, nil
}

func (s *Store) UpdateSituation(ctx context.Context, id string, p UpdateSituationParams) (*SituationListItem, error) {
	if p.TagIDs != nil {
		if err := s.validateTagIDs(ctx, p.TagIDs, "situation", false); err != nil {
			return nil, err
		}
	}
	current, err := s.GetSituationRaw(ctx, id)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, sql.ErrNoRows
	}
	text := current.Text
	if p.Text != nil {
		text = strings.TrimSpace(*p.Text)
	}
	language := current.Language
	if p.Language != nil {
		v := strings.TrimSpace(*p.Language)
		language = sql.NullString{String: v, Valid: v != ""}
	}
	isActive := current.IsActive
	if p.IsActive != nil {
		isActive = *p.IsActive
	}
	if _, err := s.DB.ExecContext(ctx, `
		UPDATE situations
		SET text = $1, language = $2, is_active = $3
		WHERE id = $4
	`, text, language, isActive, id); err != nil {
		return nil, err
	}
	if p.TagIDs != nil {
		if err := s.SetSituationTags(ctx, id, p.TagIDs); err != nil {
			return nil, err
		}
	}
	return s.GetSituationRaw(ctx, id)
}

type ListSituationsOpts struct {
	Active *bool
	TagID  string
	Query  string
	Limit  int
	Offset int
}

func (s *Store) ListSituations(ctx context.Context, opts ListSituationsOpts) ([]SituationListItem, int, error) {
	if opts.Limit <= 0 || opts.Limit > 500 {
		opts.Limit = 100
	}
	q := `
		SELECT s.id, s.text, s.language, s.is_active
		FROM situations s
		WHERE 1=1
	`
	args := []interface{}{}
	if opts.Active != nil {
		args = append(args, *opts.Active)
		q += fmt.Sprintf(" AND s.is_active=$%d", len(args))
	}
	if opts.TagID != "" {
		args = append(args, opts.TagID)
		q += fmt.Sprintf(" AND EXISTS (SELECT 1 FROM situation_tags st WHERE st.situation_id = s.id AND st.tag_id = $%d)", len(args))
	}
	if opts.Query != "" {
		args = append(args, "%"+opts.Query+"%")
		q += fmt.Sprintf(" AND s.text ILIKE $%d", len(args))
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, "SELECT count(*) FROM ("+q+") filtered", args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, opts.Limit, opts.Offset)
	q += fmt.Sprintf(" ORDER BY s.created_at DESC, s.id DESC LIMIT $%d OFFSET $%d", len(args)-1, len(args))

	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []SituationListItem
	for rows.Next() {
		var si SituationListItem
		if err := rows.Scan(&si.ID, &si.Text, &si.Language, &si.IsActive); err != nil {
			return nil, 0, err
		}
		out = append(out, si)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := s.attachSituationTags(ctx, out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func (s *Store) populateSituationTags(ctx context.Context, si *SituationListItem) error {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT t.id, t.slug FROM situation_tags st
		JOIN tags t ON t.id = st.tag_id
		WHERE st.situation_id = $1
	`, si.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, slug string
		if err := rows.Scan(&id, &slug); err != nil {
			return err
		}
		si.TagIDs = append(si.TagIDs, id)
		si.TagSlugs = append(si.TagSlugs, slug)
	}
	return rows.Err()
}

func (s *Store) attachSituationTags(ctx context.Context, items []SituationListItem) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]string, len(items))
	for i, si := range items {
		ids[i] = si.ID
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT st.situation_id, t.id, t.slug FROM situation_tags st
		JOIN tags t ON t.id = st.tag_id
		WHERE st.situation_id = ANY($1::uuid[])
	`, pq.Array(ids))
	if err != nil {
		return err
	}
	defer rows.Close()
	byID := make(map[string]*SituationListItem, len(items))
	for i := range items {
		byID[items[i].ID] = &items[i]
	}
	for rows.Next() {
		var situationID, tagID, slug string
		if err := rows.Scan(&situationID, &tagID, &slug); err != nil {
			return err
		}
		if si, ok := byID[situationID]; ok {
			si.TagIDs = append(si.TagIDs, tagID)
			si.TagSlugs = append(si.TagSlugs, slug)
		}
	}
	return rows.Err()
}

func (s *Store) DeleteSituation(ctx context.Context, id string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE situations SET is_active = FALSE WHERE id = $1`, id)
	return err
}

func (s *Store) GetSituationRaw(ctx context.Context, id string) (*SituationListItem, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT s.id, s.text, s.language, s.is_active FROM situations s WHERE s.id = $1
	`, id)
	var si SituationListItem
	if err := row.Scan(&si.ID, &si.Text, &si.Language, &si.IsActive); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if err := s.populateSituationTags(ctx, &si); err != nil {
		return nil, err
	}
	return &si, nil
}

type CreateSuggestionParams struct {
	Kind            string
	Title           string
	ImageURL        string
	Text            string
	Language        string
	Notes           string
	TagIDs          []string
	SubmitterIPHash string
}

func (s *Store) CreateSuggestion(ctx context.Context, p CreateSuggestionParams) (*Suggestion, error) {
	if p.Kind == "" {
		p.Kind = "meme"
	}
	var title interface{}
	if p.Title != "" {
		title = p.Title
	}
	var imageURL interface{}
	if p.ImageURL != "" {
		imageURL = p.ImageURL
	}
	var text interface{}
	if p.Text != "" {
		text = p.Text
	}
	var language interface{}
	if p.Language != "" {
		language = p.Language
	}
	var notes interface{}
	if p.Notes != "" {
		notes = p.Notes
	}
	tagIDs := p.TagIDs
	if tagIDs == nil {
		tagIDs = []string{}
	}
	row := s.DB.QueryRowContext(ctx, `
		INSERT INTO suggestions (kind, title, image_url, text, language, notes, tag_ids, submitter_ip_hash)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, kind, title, image_url, text, language, notes, tag_ids, submitter_ip_hash, status, meme_id, situation_id, moderation_note, created_at, updated_at, reviewed_at
	`, p.Kind, title, imageURL, text, language, notes, pq.Array(tagIDs), p.SubmitterIPHash)
	var sug Suggestion
	if err := row.Scan(&sug.ID, &sug.Kind, &sug.Title, &sug.ImageURL, &sug.Text, &sug.Language, &sug.Notes, pq.Array(&sug.TagIDs), &sug.SubmitterIPHash, &sug.Status, &sug.MemeID, &sug.SituationID, &sug.ModerationNote, &sug.CreatedAt, &sug.UpdatedAt, &sug.ReviewedAt); err != nil {
		return nil, err
	}
	return &sug, nil
}

type ListSuggestionsOpts struct {
	Status string
	Limit  int
	Offset int
}

func (s *Store) ListSuggestions(ctx context.Context, opts ListSuggestionsOpts) ([]Suggestion, int, error) {
	if opts.Limit <= 0 || opts.Limit > 200 {
		opts.Limit = 50
	}
	q := `
		SELECT id, kind, title, image_url, text, language, notes, tag_ids, submitter_ip_hash, status, meme_id, situation_id, moderation_note, created_at, updated_at, reviewed_at
		FROM suggestions
		WHERE 1=1
	`
	args := []interface{}{}
	if opts.Status != "" {
		args = append(args, opts.Status)
		q += fmt.Sprintf(" AND status = $%d", len(args))
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, "SELECT count(*) FROM ("+q+") filtered", args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, opts.Limit, opts.Offset)
	q += fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d", len(args)-1, len(args))
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []Suggestion
	for rows.Next() {
		var sug Suggestion
		if err := rows.Scan(&sug.ID, &sug.Kind, &sug.Title, &sug.ImageURL, &sug.Text, &sug.Language, &sug.Notes, pq.Array(&sug.TagIDs), &sug.SubmitterIPHash, &sug.Status, &sug.MemeID, &sug.SituationID, &sug.ModerationNote, &sug.CreatedAt, &sug.UpdatedAt, &sug.ReviewedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, sug)
	}
	return out, total, rows.Err()
}

func (s *Store) GetSuggestionByID(ctx context.Context, id string) (*Suggestion, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT id, kind, title, image_url, text, language, notes, tag_ids, submitter_ip_hash, status, meme_id, situation_id, moderation_note, created_at, updated_at, reviewed_at
		FROM suggestions WHERE id = $1
	`, id)
	var sug Suggestion
	if err := row.Scan(&sug.ID, &sug.Kind, &sug.Title, &sug.ImageURL, &sug.Text, &sug.Language, &sug.Notes, pq.Array(&sug.TagIDs), &sug.SubmitterIPHash, &sug.Status, &sug.MemeID, &sug.SituationID, &sug.ModerationNote, &sug.CreatedAt, &sug.UpdatedAt, &sug.ReviewedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &sug, nil
}

func (s *Store) UpdateSuggestionModeration(ctx context.Context, id, status, moderationNote, memeID string) error {
	return s.UpdateSuggestionModerationWithEntity(ctx, id, status, moderationNote, memeID, "")
}

func (s *Store) UpdateSuggestionModerationWithEntity(ctx context.Context, id, status, moderationNote, memeID, situationID string) error {
	var memeArg interface{}
	if memeID != "" {
		memeArg = memeID
	}
	var situationArg interface{}
	if situationID != "" {
		situationArg = situationID
	}
	var noteArg interface{}
	if moderationNote != "" {
		noteArg = moderationNote
	}
	_, err := s.DB.ExecContext(ctx, `
		UPDATE suggestions
		SET status = $2, moderation_note = $3, meme_id = $4, situation_id = $5, reviewed_at = now(), updated_at = now()
		WHERE id = $1
	`, id, status, noteArg, memeArg, situationArg)
	return err
}

func (s *Store) RateSituation(ctx context.Context, situationID, matchID, playerID string, rating int) error {
	if rating < 1 || rating > 5 {
		return errors.New("rating must be between 1 and 5")
	}
	var playerArg interface{}
	if playerID != "" {
		playerArg = playerID
	}
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO situation_ratings (situation_id, match_id, player_id, rating)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (situation_id, match_id, player_id)
		DO UPDATE SET rating = EXCLUDED.rating, updated_at = now()
	`, situationID, matchID, playerArg, rating)
	return err
}

func generateCode() string {
	b := make([]byte, 5)
	if _, err := rand.Read(b); err != nil {
		return "GAME"
	}
	code := strings.ToUpper(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b))
	if len(code) > 8 {
		code = code[:8]
	}
	return code
}
