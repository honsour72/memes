package store

import (
	"context"
	"database/sql"
	"time"
)

type GameReport struct {
	Completed  int             `json:"completed"`
	Waiting    int             `json:"waiting"`
	InProgress int             `json:"inProgress"`
	AvgPlayers float64         `json:"avgPlayers"`
	AvgSeconds float64         `json:"avgSeconds"`
	AvgRounds  float64         `json:"avgRounds"`
	Memes      []MemeRank      `json:"memes"`
	Rated      []SituationRank `json:"rated"`
	Frequent   []SituationRank `json:"frequent"`
	Games      []GameRow       `json:"games"`
	Total      int             `json:"total"`
}

type MemeRank struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	ImageURL string `json:"imageUrl"`
	Played   int    `json:"played"`
	Wins     int    `json:"wins"`
}

type SituationRank struct {
	ID      string  `json:"id"`
	Text    string  `json:"text"`
	Played  int     `json:"played"`
	Rating  float64 `json:"rating"`
	Ratings int     `json:"ratings"`
}

type GameRow struct {
	Code    string    `json:"code"`
	Status  string    `json:"status"`
	Mode    string    `json:"mode"`
	Players int       `json:"players"`
	Rounds  int       `json:"rounds"`
	Date    time.Time `json:"date"`
	Seconds *int      `json:"seconds"`
}

// The last completed round is a stable end timestamp. A host transfer can
// change matches.updated_at even after play ends. The lobby must fill to start.
const reportMatches = `
		WITH counts AS (
		  SELECT match_id, count(*) AS rounds, max(ended_at) AS ended
		  FROM rounds WHERE status='completed' GROUP BY match_id
		), games AS (
		  SELECT m.id, m.code, m.status, m.winner_mode, m.max_players, m.game_started_at, coalesce(c.rounds, 0) AS rounds,
		      coalesce(c.ended,m.updated_at) AS finished,
		      CASE WHEN m.status='completed' THEN coalesce(c.ended,m.updated_at)
		                ELSE coalesce(m.game_started_at,m.created_at) END AS event_time
		  FROM matches m LEFT JOIN counts c ON c.match_id = m.id
		  WHERE m.status IN ('in_progress','waiting_for_players')
		        OR (m.status='completed' AND ($1::int=0 OR coalesce(c.ended,m.updated_at) >= now()-$1::int * interval '24 hours'))
		)`

const reportRounds = reportMatches + `,
		played AS (
		  SELECT r.id,r.situation_id,r.match_id FROM rounds r JOIN games g ON g.id = r.match_id
		  WHERE g.status='completed' AND r.status='completed' AND NOT EXISTS (
		    SELECT 1 FROM game_events e WHERE e.round_id = r.id AND e.event_type='round_skipped'
		  )
		)`

func (s *Store) AdminGames(ctx context.Context, days int, status, search string, limit, offset int) (*GameReport, error) {
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	report := GameReport{Memes: []MemeRank{}, Rated: []SituationRank{}, Frequent: []SituationRank{}, Games: []GameRow{}}
	const filtered = ` FROM games g WHERE ($2::text='' OR g.status::text=$2) AND strpos(g.code,upper($3))>0`
	err = tx.QueryRowContext(ctx, reportMatches+`
		SELECT count(*) FILTER (WHERE status='completed'),
		count(*) FILTER (WHERE status='waiting_for_players'), count(*) FILTER (WHERE status='in_progress'),
		coalesce(avg(max_players) FILTER (WHERE status='completed'),0),
		coalesce(avg(extract(epoch from finished-game_started_at)) FILTER (WHERE status='completed' AND finished>=game_started_at),0),
		coalesce(avg(rounds) FILTER (WHERE status='completed'),0),
		(SELECT count(*)`+filtered+`) FROM games`, days, status, search).Scan(&report.Completed, &report.Waiting, &report.InProgress, &report.AvgPlayers, &report.AvgSeconds, &report.AvgRounds, &report.Total)
	if err != nil {
		return nil, err
	}
	err = readReportRows(ctx, tx, reportMatches+`
		SELECT code,status,winner_mode,
		CASE WHEN status='waiting_for_players' THEN (SELECT count(*) FROM players WHERE match_id = g.id AND is_active) ELSE max_players END,
		rounds,event_time,CASE WHEN status='completed' AND finished>=game_started_at THEN extract(epoch from finished-game_started_at)::int END
		`+filtered+` ORDER BY event_time DESC, code LIMIT $4 OFFSET $5`, func(rows *sql.Rows) error {
		var row GameRow
		if err := rows.Scan(&row.Code, &row.Status, &row.Mode, &row.Players, &row.Rounds, &row.Date, &row.Seconds); err != nil {
			return err
		}
		report.Games = append(report.Games, row)
		return nil
	}, days, status, search, limit, offset)
	if err != nil {
		return nil, err
	}

	err = readReportRows(ctx, tx, reportRounds+`
		SELECT m.id,coalesce(m.title,''),m.image_url,count(*) AS played_count,count(w.player_id) AS wins
		FROM played r JOIN round_submissions sub ON sub.round_id = r.id
		JOIN memes m ON m.id = sub.meme_id
		LEFT JOIN round_winners w ON w.round_id = r.id AND w.player_id = sub.player_id
		GROUP BY m.id HAVING count(w.player_id)>0
		ORDER BY wins DESC, played_count DESC, m.id LIMIT 10`, func(rows *sql.Rows) error {
		var row MemeRank
		if err := rows.Scan(&row.ID, &row.Title, &row.ImageURL, &row.Played, &row.Wins); err != nil {
			return err
		}
		report.Memes = append(report.Memes, row)
		return nil
	}, days)
	if err != nil {
		return nil, err
	}

	// Count rounds before joining ratings so a popular vote never inflates frequency.
	err = readReportRows(ctx, tx, reportRounds+`,
		popularity AS (
		  SELECT situation_id, count(*) AS uses FROM played GROUP BY situation_id
		), scores AS (
		  SELECT r.situation_id,avg(v.rating) AS mean,count(*) AS votes
		  FROM (SELECT DISTINCT match_id,situation_id FROM played) r
		  JOIN situation_ratings v USING (match_id,situation_id) GROUP BY r.situation_id
		), ranked AS (
		  SELECT s.id,s.text,p.uses,coalesce(v.mean,0) AS rating,coalesce(v.votes,0) AS votes
		  FROM popularity p JOIN situations s ON s.id = p.situation_id LEFT JOIN scores v ON v.situation_id = s.id
		)
		SELECT kind,id,text,uses,rating,votes FROM (
		  SELECT 'frequent' AS kind,*,row_number() OVER (ORDER BY uses DESC,id) AS pos FROM ranked
		  UNION ALL
		  SELECT 'rated',*,row_number() OVER (ORDER BY rating DESC,votes DESC,id) FROM ranked WHERE votes>=3
		) top_rows WHERE pos<=10 ORDER BY kind,pos`, func(rows *sql.Rows) error {
		var kind string
		var row SituationRank
		if err := rows.Scan(&kind, &row.ID, &row.Text, &row.Played, &row.Rating, &row.Ratings); err != nil {
			return err
		}
		if kind == "rated" {
			report.Rated = append(report.Rated, row)
		} else {
			report.Frequent = append(report.Frequent, row)
		}
		return nil
	}, days)
	if err != nil {
		return nil, err
	}
	return &report, tx.Commit()
}

func readReportRows(ctx context.Context, tx *sql.Tx, query string, scan func(*sql.Rows) error, args ...any) error {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}
