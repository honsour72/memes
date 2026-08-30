# MVP1 Backend Gameplay Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (- [ ]) syntax for tracking.

**Goal:** Привести публичное и персонализированное состояние игры, пропуск раунда и защиту публичных кодов к утверждённым правилам MVP1.

**Architecture:** PostgreSQL и game.Engine остаются источником истины. httpapi формирует публичный либо персонализированный MatchState, а WebSocket рассылает тот же DTO. Пропуск становится отдельным доменным действием с атомарной записью события, а rate limit живёт в HTTP-слое и доверяет X-Real-IP только за явно настроенным reverse proxy.

**Tech Stack:** Go 1.25, net/http, PostgreSQL, pgx, gorilla/websocket, sqlmock, testing.

**Spec:** docs/superpowers/specs/2026-08-30-mvp1-product-and-ui-design.md

## Global Constraints

- Режимы победителя только leader_only и vote_only.
- Ведущий раунда не отправляет мем и не голосует.
- Мем и имя автора публичны сразу после успешной отправки.
- Публичное состояние не содержит myHand, player token или token hash.
- Повторная отправка не меняет первую заявку.
- Решение начинается только после заявок всех активных неведущих игроков.
- Пропуск завершает раунд без победителя и очков и запускает следующий.
- Публичный стол read-only и доступен по коду без player token.
- Лимиты: 30 неуспешных неизвестных кодов в минуту, затем блок 15 минут; 30 join attempts в минуту.
- Схема до релиза живёт только в backend/migrations/001_init.sql; задачи ниже не требуют её изменения.
- Credentials не попадают в URL или логи.

---

### Task 1: Немедленно раскрывать именованные заявки без утечки рук

**Files:**
- Modify: backend/internal/httpapi/state.go
- Modify: backend/internal/httpapi/state_test.go
- Modify: backend/internal/httpapi/multiplayer_api_integration_test.go

**Interfaces:**
- Consumes: buildMatchState(ctx, store, match, players, currentRound, submissions, playerID) MatchState.
- Produces: MatchStateRound.Submissions во время waiting_for_submissions и waiting_for_decision.
- Preserves: MyHand только при непустом проверенном playerID.

- [ ] **Step 1: Заменить тест старой анонимности падающим тестом нового контракта**

~~~go
func TestBuildMatchStateShowsNamedSubmissionsWhileCollecting(t *testing.T) {
	state := buildMatchState(
		context.Background(),
		&store.Store{},
		&store.Match{ID: "match-1", Code: "ROOM", Status: "in_progress", WinnerMode: "leader_only"},
		[]store.Player{
			{ID: "leader-1", DisplayName: "Leader", IsActive: true},
			{ID: "player-2", DisplayName: "Alice", IsActive: true},
		},
		&store.Round{ID: "round-1", RoundIndex: 1, LeaderPlayerID: "leader-1", Status: "waiting_for_submissions"},
		[]store.Submission{{
			ID: "submission-1", PlayerID: "player-2", PlayerName: "Alice",
			Meme: store.Meme{ID: "meme-1", ImageURL: "/first.jpg"},
		}},
		"",
	)

	if state.CurrentRound == nil || len(state.CurrentRound.Submissions) != 1 {
		t.Fatalf("public submissions = %#v, want one", state.CurrentRound)
	}
	got := state.CurrentRound.Submissions[0]
	if got.PlayerID != "player-2" || got.PlayerName != "Alice" || got.Meme.ID != "meme-1" {
		t.Fatalf("named submission = %#v", got)
	}
	if state.MyHand != nil {
		t.Fatalf("public state exposed hand: %#v", state.MyHand)
	}
}
~~~

Добавить второй sqlmock-тест: авторизованный player-2 получает только свои current_hand_meme_ids и не получает карту player-3.

- [ ] **Step 2: Запустить тест и подтвердить ожидаемое падение**

~~~bash
cd backend
go test ./internal/httpapi -run 'TestBuildMatchState(ShowsNamedSubmissionsWhileCollecting|KeepsOtherPlayersHandsPrivate)' -count=1
~~~

Expected: тест раскрытия FAIL, потому что Submissions пуст в waiting_for_submissions.

- [ ] **Step 3: Формировать заявки в одном проходе**

~~~go
r.Submissions = make([]MatchStateSubmission, 0, len(submissions))
for _, sub := range submissions {
	r.SubmittedPlayerIDs = append(r.SubmittedPlayerIDs, sub.PlayerID)
	if sub.PlayerID == playerID {
		r.HasSubmitted = true
	}
	var title *string
	if sub.Meme.Title.Valid {
		title = &sub.Meme.Title.String
	}
	visible := MatchStateSubmission{
		ID:         sub.ID,
		PlayerID:   sub.PlayerID,
		PlayerName: sub.PlayerName,
		Meme: MatchStateMeme{
			ID: sub.Meme.ID, Title: title, ImageURL: sub.Meme.ImageURL,
		},
	}
	r.Submissions = append(r.Submissions, visible)
	if sub.PlayerID == playerID {
		copy := visible
		r.MySubmission = &copy
	}
}
~~~

Удалить ветку, которая наполняет Submissions только в waiting_for_decision. Условие построения MyHand не менять.

- [ ] **Step 4: Проверить DTO tests**

~~~bash
cd backend
go test ./internal/httpapi -run TestBuildMatchState -count=1
~~~

Expected: PASS.

- [ ] **Step 5: Добавить PostgreSQL-проверку постепенного раскрытия**

В TestMultiplayerAPIRoundFlow после каждой отправки читать state без Bearer token:

~~~go
publicState := fetchMultiplayerState(t, server.Client(), matchURL, "")
if got, want := len(publicState.CurrentRound.Submissions), i+1; got != want {
	t.Fatalf("visible submissions after step %d = %d, want %d", i, got, want)
}
visible := publicState.CurrentRound.Submissions[i]
if visible.PlayerID != participants[i].ID || visible.PlayerName != participants[i].Name {
	t.Fatalf("visible author = %#v", visible)
}
if publicState.MyHand != nil {
	t.Fatalf("public state exposed myHand: %#v", publicState.MyHand)
}
~~~

Для отправившего игрока проверить hasSubmitted=true, совпадающий mySubmission, hand size 2 и отсутствие сыгранной карты.

- [ ] **Step 6: Запустить integration test**

~~~bash
cd backend
TEST_DATABASE_URL='postgres://memes-admin:memes-admin@127.0.0.1:6404/memes?sslmode=disable' go test ./internal/httpapi -run TestMultiplayerAPIRoundFlow -count=1
~~~

Expected: PASS for leader_only and vote_only.

- [ ] **Step 7: Commit**

~~~bash
git add backend/internal/httpapi/state.go backend/internal/httpapi/state_test.go backend/internal/httpapi/multiplayer_api_integration_test.go
git commit -m "feat: reveal named submissions on shared table"
~~~

---

### Task 2: Атомарно фиксировать неизменяемую отправку

**Files:**
- Modify: backend/internal/store/store.go
- Modify: backend/internal/store/store_test.go
- Modify: backend/internal/store/integration_test.go
- Modify: backend/internal/game/engine.go
- Modify: backend/internal/game/engine_test.go
- Modify: backend/internal/httpapi/handlers_match.go
- Modify: backend/internal/httpapi/multiplayer_api_integration_test.go

**Interfaces:**
- Produces: store.ErrAlreadySubmitted.
- Produces: store.ErrRoundNotActive.
- Changes: Store.AddSubmission(ctx, matchID, roundID, playerID, memeID string) commits submission, hand removal and game event in one transaction.
- Produces: HTTP 409 with error code already_submitted.
- Consumes: unique(round_id, player_id) from baseline schema.

- [ ] **Step 1: Написать падающий store test**

ExpectExec для INSERT INTO round_submissions возвращает:

~~~go
&pgconn.PgError{
	Code:           "23505",
	ConstraintName: "round_submissions_round_id_player_id_key",
}
~~~

Assert errors.Is(err, ErrAlreadySubmitted).

- [ ] **Step 2: Запустить test**

~~~bash
cd backend
go test ./internal/store -run TestAddSubmissionMapsPlayerRoundUniqueViolation -count=1
~~~

Expected: FAIL until sentinel exists.

- [ ] **Step 3: Распознать только нужный constraint**

~~~go
var ErrAlreadySubmitted = errors.New("player already submitted in this round")

var pgErr *pgconn.PgError
if errors.As(err, &pgErr) &&
	pgErr.Code == "23505" &&
	pgErr.ConstraintName == "round_submissions_round_id_player_id_key" {
	return ErrAlreadySubmitted
}
~~~

Сначала сверить фактическое имя constraint в 001_init.sql. Прочие SQL errors возвращать без подмены.

- [ ] **Step 4: Собрать submission, hand update и event в одну transaction**

В начале transaction блокировать row раунда через SELECT ... FOR UPDATE и заново проверять status=waiting_for_submissions. Затем INSERT submission, удалить meme из массива руки с проверкой RowsAffected()==1 и записать meme_submitted. Любая ошибка откатывает все три изменения.

~~~go
func (s *Store) AddSubmission(ctx context.Context, matchID, roundID, playerID, memeID string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil { return err }
	defer tx.Rollback()

	var status string
	if err := tx.QueryRowContext(ctx,
		`SELECT status FROM rounds WHERE id = $1 AND match_id = $2 FOR UPDATE`,
		roundID, matchID,
	).Scan(&status); err != nil { return err }
	if status != "waiting_for_submissions" { return ErrRoundNotActive }
	if err := insertSubmission(ctx, tx, roundID, playerID, memeID); err != nil { return mapSubmissionError(err) }
	if err := removeSubmittedMeme(ctx, tx, playerID, memeID); err != nil { return err }
	if err := insertGameEventTx(ctx, tx, matchID, roundID, playerID, "meme_submitted", map[string]string{"meme_id": memeID}); err != nil { return err }
	return tx.Commit()
}
~~~

Engine передаёт matchID и удаляет отдельные RemoveMemeFromHand/InsertGameEvent calls. Test cases: event failure rolls back submission and hand; skip holding the round lock wins first and makes submit return ErrRoundNotActive; submit holding the lock first commits fully before skip.

- [ ] **Step 5: Провести доменные конфликты через HTTP**

~~~go
case errors.Is(err, store.ErrAlreadySubmitted):
	writeErrorWithCode(w, http.StatusConflict, "Мем уже отправлен", "already_submitted")
case errors.Is(err, store.ErrRoundNotActive):
	writeErrorWithCode(w, http.StatusConflict, "Раунд уже завершён", "round_not_active")
~~~

- [ ] **Step 6: Проверить повторную отправку реальным API**

Отправить первую карту, повторить submit второй картой того же игрока и ожидать 409. Затем проверить, что mySubmission.meme.id равен первой карте и заявка игрока одна.

~~~go
first := state.MyHand[0].ID
second := state.MyHand[1].ID
doMultiplayerAPIRequest(t, client, http.MethodPost, matchURL+"/rounds/current/submit",
	player.Token, map[string]string{"memeId": first}, http.StatusOK, nil)
doMultiplayerAPIRequest(t, client, http.MethodPost, matchURL+"/rounds/current/submit",
	player.Token, map[string]string{"memeId": second}, http.StatusConflict, nil)
after := fetchMultiplayerState(t, client, matchURL, player.Token)
if after.CurrentRound.MySubmission.Meme.ID != first {
	t.Fatalf("submission changed to %q", after.CurrentRound.MySubmission.Meme.ID)
}
~~~

- [ ] **Step 7: Запустить packages**

~~~bash
cd backend
go test ./internal/store ./internal/game ./internal/httpapi -count=1
~~~

Expected: PASS.

- [ ] **Step 8: Commit**

~~~bash
git add backend/internal/store/store.go backend/internal/store/store_test.go backend/internal/store/integration_test.go backend/internal/game/engine.go backend/internal/game/engine_test.go backend/internal/httpapi/handlers_match.go backend/internal/httpapi/multiplayer_api_integration_test.go
git commit -m "fix: commit round submissions atomically"
~~~

---

### Task 3: Сериализовать выбор победителя и пропуск раунда

**Files:**
- Modify: backend/internal/store/store.go
- Modify: backend/internal/store/store_test.go
- Modify: backend/internal/store/integration_test.go
- Modify: backend/internal/store/vote_integration_test.go
- Modify: backend/internal/game/engine.go
- Modify: backend/internal/game/engine_test.go
- Modify: backend/internal/httpapi/handlers_match.go
- Modify: backend/internal/httpapi/player_auth_test.go

**Interfaces:**
- Produces: Store.CompleteRoundAsSkipped(ctx, matchID, roundID, actorPlayerID string) error.
- Produces: Store.CompleteRoundWithWinners(ctx, matchID, roundID string, winnerPlayerIDs []string, eventType string, payload any) error.
- Produces: Store.UpdateRoundStatusIfCurrent(ctx, roundID, from, to string) (bool, error).
- Changes: Store.AddVote locks and revalidates waiting_for_decision before insert; produces ErrAlreadyVoted for its exact unique constraint.
- Produces: game.ErrInvalidWinner for a leader selection outside the current round.
- Produces: Engine.SkipRound(ctx, roundID, actorPlayerID string) error.
- Preserves: POST /api/v1/matches/:code/rounds/current/skip and host-only check.
- Enforces: leader_only accepts exactly one winning submission; multiple winners remain possible only for a vote_only tie.

- [ ] **Step 1: Написать падающий store test атомарной отмены**

Ожидать transaction:

~~~sql
UPDATE rounds
SET status = 'completed', ended_at = now()
WHERE id = $1 AND match_id = $2
  AND status IN ('waiting_for_submissions', 'waiting_for_decision')
~~~

затем:

~~~sql
INSERT INTO game_events (match_id, round_id, player_id, event_type, payload)
VALUES ($1, $2, $3, 'round_skipped', NULL)
~~~

Проверить rollback и ErrRoundNotActive, если UPDATE изменил ноль строк. Отдельный transaction test для CompleteRoundWithWinners проверяет, что winner rows, score increments, event и completed status либо фиксируются вместе, либо полностью откатываются.

- [ ] **Step 2: Запустить test**

~~~bash
cd backend
go test ./internal/store -run TestCompleteRoundAsSkipped -count=1
~~~

Expected: FAIL because method is absent.

- [ ] **Step 3: Реализовать store transaction**

Использовать ErrRoundNotActive из Task 2 и добавить CompleteRoundAsSkipped. Проверять RowsAffected()==1, вставлять round_skipped в той же транзакции, затем commit.

~~~go
func (s *Store) CompleteRoundAsSkipped(ctx context.Context, matchID, roundID, actorPlayerID string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil { return err }
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, updateSkippedRoundSQL, roundID, matchID)
	if err != nil { return err }
	affected, err := result.RowsAffected()
	if err != nil { return err }
	if affected != 1 { return ErrRoundNotActive }
	if _, err := tx.ExecContext(ctx, insertSkippedEventSQL, matchID, roundID, actorPlayerID); err != nil {
		return err
	}
return tx.Commit()
}
~~~

- [ ] **Step 4: Атомарно завершать winner rounds и не воскрешать skipped round**

CompleteRoundWithWinners сначала условным UPDATE захватывает только waiting_for_decision. В той же transaction вставляет round_winners, увеличивает score каждого winner ровно один раз и пишет leader_pick либо vote_winner. Любая ошибка откатывает и status, и points.

~~~go
func (s *Store) CompleteRoundWithWinners(
	ctx context.Context,
	matchID, roundID string,
	winnerPlayerIDs []string,
	eventType string,
	payload any,
) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil { return err }
	defer tx.Rollback()
	claimed, err := completeActiveRound(ctx, tx, matchID, roundID, "waiting_for_decision")
	if err != nil { return err }
	if !claimed { return ErrRoundNotActive }
	for _, playerID := range winnerPlayerIDs {
		if err := insertWinnerAndIncrementScore(ctx, tx, roundID, playerID); err != nil { return err }
	}
	if err := insertGameEventTx(ctx, tx, matchID, roundID, "", eventType, payload); err != nil { return err }
	return tx.Commit()
}
~~~

LeaderPick and RecordVotes используют этот method вместо отдельных AddRoundWinners, IncrementPlayerScore, UpdateRoundStatus and InsertGameEvent. TryTransitionToDecision вызывает UpdateRoundStatusIfCurrent(waiting_for_submissions, waiting_for_decision); false означает, что concurrent skip уже завершил раунд, и не является ошибкой.

AddVote также выполняется в transaction после `SELECT ... FOR UPDATE` текущего round. Если skip уже захватил раунд, возвращается ErrRoundNotActive и vote не записывается. Exact unique violation `round_votes_round_id_voter_player_id_key` маппится в ErrAlreadyVoted; handler возвращает 409 `already_voted`. LeaderPick, vote and skip handlers map ErrRoundNotActive to 409 `round_not_active`, после чего frontend reconciliation загружает фактический следующий раунд.

В handleLeaderPick и Engine.LeaderPick требовать ровно один submission ID. Crafted request с двумя действительными IDs возвращает 400 `single_winner_required`; ID не из текущего раунда возвращает 400 `invalid_winner`; оба случая не начисляют очки. vote_only по-прежнему передаёт все IDs с максимальным числом голосов для честной ничьей.

- [ ] **Step 5: Заменить SkipWaiting на SkipRound**

~~~go
func (e *Engine) SkipRound(ctx context.Context, roundID, actorPlayerID string) error {
	r, err := e.Store.GetRoundByID(ctx, roundID)
	if err != nil || r == nil {
		return err
	}
	if err := e.Store.CompleteRoundAsSkipped(ctx, r.MatchID, r.ID, actorPlayerID); err != nil {
		return err
	}
	return e.advanceAfterRound(ctx, r.MatchID)
}
~~~

Удалить перевод частичных заявок в waiting_for_decision. advanceAfterRound должен сохранить ситуацию использованной, пополнить руки, повернуть ведущего и применить лимит.

- [ ] **Step 6: Передать actor из handler**

~~~go
if err := a.Engine.SkipRound(ctx, round.ID, player.ID); err != nil {
	if errors.Is(err, store.ErrRoundNotActive) {
		writeErrorWithCode(w, http.StatusConflict, "Раунд уже завершён", "round_not_active")
		return
	}
	writeError(w, http.StatusInternalServerError, "failed to skip round")
	return
}
~~~

После успеха вернуть актуальный state и broadcast.

- [ ] **Step 7: Покрыть все активные состояния и races**

Table-driven tests: ноль заявок, часть заявок, waiting_for_decision. Во всех случаях нет round_winners, score не меняется, есть round_skipped и начинается следующий раунд либо матч завершается по лимиту. Отдельный handler test отправляет два submission IDs in leader_only и ожидает 400 без winner/score changes.

~~~go
for _, tc := range []struct {
	name   string
	status string
	count  int
}{
	{name: "no submissions", status: "waiting_for_submissions", count: 0},
	{name: "partial submissions", status: "waiting_for_submissions", count: 1},
	{name: "decision", status: "waiting_for_decision", count: 3},
} {
	t.Run(tc.name, func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil { t.Fatal(err) }
		defer db.Close()
		expectRoundForSkip(mock, tc.status)
		expectCompleteRoundAsSkipped(mock)
		expectAdvanceWithoutWinner(mock, tc.count)
		engine := game.NewEngine(store.New(db), nil)
		if err := engine.SkipRound(context.Background(), "round-1", "host-1"); err != nil {
			t.Fatalf("SkipRound: %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil { t.Fatal(err) }
	})
}
~~~

PostgreSQL concurrency test одновременно запускает skip и winner finalization через barrier. Ровно один method возвращает nil; другой получает ErrRoundNotActive. После commit round completed ровно один раз, и состояние соответствует победившему действию: либо round_skipped без winners/points, либо winners/points без round_skipped. Второй race test доказывает, что vote, проигравший skip по row lock, не появляется в round_votes.

- [ ] **Step 8: Запустить rules/auth tests**

~~~bash
cd backend
TEST_DATABASE_URL='postgres://memes-admin:memes-admin@127.0.0.1:6404/memes?sslmode=disable' go test ./internal/store ./internal/game ./internal/httpapi -run 'Test(CompleteRoundAsSkipped|CompleteRoundWithWinners|RoundResolutionRace|SkipRound|.*Skip.*)' -count=1
~~~

Expected: PASS.

- [ ] **Step 9: Commit**

~~~bash
git add backend/internal/store/store.go backend/internal/store/store_test.go backend/internal/store/integration_test.go backend/internal/store/vote_integration_test.go backend/internal/game/engine.go backend/internal/game/engine_test.go backend/internal/httpapi/handlers_match.go backend/internal/httpapi/player_auth_test.go
git commit -m "fix: serialize round resolution and skip"
~~~

---

### Task 4: Помечать пропущенные раунды в state и history

**Files:**
- Modify: backend/internal/store/store.go
- Modify: backend/internal/store/store_test.go
- Modify: backend/internal/httpapi/state.go
- Modify: backend/internal/httpapi/state_test.go
- Modify: backend/internal/httpapi/handlers_match.go
- Modify: backend/internal/httpapi/multiplayer_api_integration_test.go

**Interfaces:**
- Produces: store.LastRoundResult.IsSkipped bool.
- Produces: store.CompletedRoundResult.IsSkipped bool.
- Produces JSON fields lastRound.isSkipped and rounds[].isSkipped.

- [ ] **Step 1: Написать падающие query/DTO tests**

Добавить к SQL ожидание:

~~~sql
EXISTS (
  SELECT 1 FROM game_events ge
  WHERE ge.round_id = r.id AND ge.event_type = 'round_skipped'
) AS is_skipped
~~~

Проверить обычный false и отменённый true.

- [ ] **Step 2: Запустить tests**

~~~bash
cd backend
go test ./internal/store ./internal/httpapi -run 'Test.*(CompletedRound|RoundHistory|LastRound|Skipped)' -count=1
~~~

Expected: FAIL until fields exist.

- [ ] **Step 3: Расширить store results**

~~~go
type LastRoundResult struct {
	RoundIndex    int
	SituationText string
	WinnerNames   []string
	IsSkipped     bool
}

type CompletedRoundResult struct {
	RoundIndex    int
	SituationID   string
	SituationText string
	IsSkipped     bool
	Submissions   []CompletedRoundSubmission
}
~~~

Добавить EXISTS в GetLastCompletedRoundResult и ListCompletedRoundResults.

- [ ] **Step 4: Расширить public DTO**

Добавить bool IsSkipped с JSON name isSkipped в MatchStateLastRound и roundHistoryItem. Заполнять его в buildMatchState и handleRoundHistory. Для пропущенного раунда WinnerNames сериализуется как пустой array `[]`, не `null`.

~~~go
type MatchStateLastRound struct {
	RoundIndex    int      `json:"roundIndex"`
	SituationText string   `json:"situationText"`
	WinnerNames   []string `json:"winnerNames"`
	IsSkipped     bool     `json:"isSkipped"`
}

winnerNames := lastRound.WinnerNames
if winnerNames == nil { winnerNames = []string{} }

item := roundHistoryItem{
	RoundIndex: round.RoundIndex,
	SituationID: round.SituationID,
	SituationText: round.SituationText,
	IsSkipped: round.IsSkipped,
	Submissions: make([]roundHistorySubmission, 0, len(round.Submissions)),
}
~~~

- [ ] **Step 5: Добавить real API scenario**

TestMultiplayerAPISkipRound использует две ситуации: один участник отправляет мем, host вызывает /skip, затем тест проверяет новый roundIndex, нулевые score, history item с isSkipped=true, сохранённую заявку и отсутствие winner.

~~~go
doMultiplayerAPIRequest(t, client, http.MethodPost, matchURL+"/rounds/current/skip",
	host.Token, nil, http.StatusOK, nil)
next := fetchMultiplayerState(t, client, matchURL, host.Token)
if next.CurrentRound == nil || next.CurrentRound.RoundIndex != 2 {
	t.Fatalf("next round = %#v", next.CurrentRound)
}
var history roundHistoryResponse
doMultiplayerAPIRequest(t, client, http.MethodGet, matchURL+"/rounds/history",
	"", nil, http.StatusOK, &history)
if !history.Rounds[0].IsSkipped {
	t.Fatal("skipped round is not marked")
}
~~~

- [ ] **Step 6: Запустить packages**

~~~bash
cd backend
go test ./internal/store ./internal/game ./internal/httpapi -count=1
~~~

Expected: PASS.

- [ ] **Step 7: Commit**

~~~bash
git add backend/internal/store/store.go backend/internal/store/store_test.go backend/internal/httpapi/state.go backend/internal/httpapi/state_test.go backend/internal/httpapi/handlers_match.go backend/internal/httpapi/multiplayer_api_integration_test.go
git commit -m "feat: expose skipped rounds in game history"
~~~

---

### Task 5: Ограничить перебор кодов и попытки входа

**Files:**
- Create: backend/internal/httpapi/room_rate_limit.go
- Create: backend/internal/httpapi/room_rate_limit_test.go
- Modify: backend/internal/httpapi/handlers_match.go
- Modify: backend/internal/httpapi/httpapi.go
- Modify: backend/internal/httpapi/ws.go
- Modify: backend/internal/httpapi/ws_test.go
- Modify: backend/internal/httpapi/suggestions.go
- Modify: backend/cmd/server/main.go

**Interfaces:**
- Produces: newFailureLimiter(limit int, window, blockFor time.Duration, now func() time.Time).
- Produces: newAttemptLimiter(limit int, window time.Duration, now func() time.Time).
- Produces: AppWithGame.SetTrustProxyHeaders(bool).
- Produces: HTTP 429 with Retry-After and code rate_limited.

- [ ] **Step 1: Написать deterministic limiter tests**

~~~go
now := time.Unix(1_700_000_000, 0)
clock := func() time.Time { return now }
limiter := newFailureLimiter(3, time.Minute, 15*time.Minute, clock)

for i := 0; i < 3; i++ {
	if blocked, _ := limiter.blocked("ip"); blocked {
		t.Fatal("blocked early")
	}
	limiter.recordFailure("ip")
}
if blocked, retry := limiter.blocked("ip"); !blocked || retry != 15*time.Minute {
	t.Fatalf("blocked=%v retry=%s", blocked, retry)
}
now = now.Add(15 * time.Minute)
if blocked, _ := limiter.blocked("ip"); blocked {
	t.Fatal("block did not expire")
}
~~~

Отдельно проверить 30 разрешённых и 31-ю отклонённую attemptLimiter, плюс независимость IP.

- [ ] **Step 2: Запустить tests**

~~~bash
cd backend
go test ./internal/httpapi -run 'Test(FailureLimiter|AttemptLimiter|ClientIP)' -count=1
~~~

Expected: FAIL to compile.

- [ ] **Step 3: Реализовать limiter**

Хранить buckets под mutex, чистить истёкшие buckets не реже каждой сотой операции, не писать raw IP в logs. Defaults:

~~~go
RoomProbeLimiter: newFailureLimiter(30, time.Minute, 15*time.Minute, time.Now),
JoinLimiter:      newAttemptLimiter(30, time.Minute, time.Now),
~~~

- [ ] **Step 4: Безопасно определять IP**

~~~go
func requestClientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if parsed := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); parsed != nil {
			return parsed.String()
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}
~~~

Не использовать X-Forwarded-For. Обновить suggestion limiter для a.TrustProxyHeaders.

- [ ] **Step 5: Подключить join limiter**

До работы с БД расходовать bucket IP. При отказе ставить Retry-After и возвращать:

~~~go
writeErrorWithCode(
	w,
	http.StatusTooManyRequests,
	"Слишком много попыток входа",
	"rate_limited",
)
~~~

Успешные и неуспешные joins одинаково расходуют bucket.

- [ ] **Step 6: Подключить failure limiter к unknown rooms**

Перед lookup отклонять blocked IP. После GetMatchByCode(...)=nil записывать failure для GET state, POST join и WebSocket до upgrade. Известный код не увеличивает bucket. Unknown WebSocket получает 404/429 и не входит в hub. Исправить getMatchState, чтобы отсутствующая комната не давала пустой 200.

~~~go
clientKey := hashSuggestionIP(requestClientIP(r, a.TrustProxyHeaders))
if blocked, retry := a.RoomProbeLimiter.blocked(clientKey); blocked {
	writeRateLimited(w, retry)
	return
}
m, err := a.Store.GetMatchByCode(ctx, code)
if err != nil {
	writeError(w, http.StatusInternalServerError, "failed to load match")
	return
}
if m == nil {
	a.RoomProbeLimiter.recordFailure(clientKey)
	writeError(w, http.StatusNotFound, "match not found")
	return
}
~~~

- [ ] **Step 7: Написать HTTP/WS tests**

При test limit=2 ожидать 404, 404, 429 для неизвестного кода; known room между failures не увеличивает bucket. Для join ожидать 429 на третьем request. Для WS ожидать handshake 404, затем 429.

~~~go
for i, want := range []int{http.StatusNotFound, http.StatusNotFound, http.StatusTooManyRequests} {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/matches/UNKNOWN", nil)
	req.RemoteAddr = "203.0.113.10:1234"
	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, req)
	if rec.Code != want {
		t.Fatalf("attempt %d status=%d want=%d", i+1, rec.Code, want)
	}
}
~~~

- [ ] **Step 8: Подключить trust flag**

~~~go
app.SetTrustProxyHeaders(os.Getenv("TRUST_PROXY_HEADERS") == "true")
~~~

Default false.

- [ ] **Step 9: Запустить tests and race**

~~~bash
cd backend
go test ./internal/httpapi -count=1
go test -race ./internal/httpapi -count=1
~~~

Expected: PASS.

- [ ] **Step 10: Commit**

~~~bash
git add backend/internal/httpapi/room_rate_limit.go backend/internal/httpapi/room_rate_limit_test.go backend/internal/httpapi/handlers_match.go backend/internal/httpapi/httpapi.go backend/internal/httpapi/ws.go backend/internal/httpapi/ws_test.go backend/internal/httpapi/suggestions.go backend/cmd/server/main.go
git commit -m "feat: rate limit public room discovery"
~~~

---

### Task 6: Закрыть permissive CORS и WebSocket Origin

**Files:**
- Create: backend/internal/httpapi/origin_policy.go
- Create: backend/internal/httpapi/origin_policy_test.go
- Modify: backend/internal/httpapi/httpapi.go
- Modify: backend/internal/httpapi/handlers_match.go
- Modify: backend/internal/httpapi/ws.go
- Modify: backend/internal/httpapi/ws_test.go
- Modify: backend/cmd/server/main.go

**Interfaces:**
- Produces: NewOriginPolicy(allowedOriginsCSV string) OriginPolicy.
- Produces: OriginPolicy.Allows(r *http.Request, trustProxyHeaders bool) bool.
- Produces: AppWithGame.SetAllowedOrigins(csv string) *AppWithGame.
- Preserves: requests without Origin for scripts and health checks.

- [ ] **Step 1: Написать падающие policy tests**

Table-driven cases:
- no Origin is allowed;
- Origin exactly equal to effective request scheme and Host is allowed;
- explicit http://127.0.0.1:5173 is allowed only when configured;
- https://evil.example is denied;
- malformed origin and origin with userinfo are denied;
- a suffix such as memes.example.com.evil.example is denied.

~~~go
for _, tc := range []struct {
	name, origin, host, allowlist string
	trust, want bool
}{
	{name: "same origin", origin: "https://memes.example", host: "memes.example", trust: true, want: true},
	{name: "explicit vite", origin: "http://127.0.0.1:5173", host: "127.0.0.1:8080", allowlist: "http://127.0.0.1:5173", want: true},
	{name: "foreign", origin: "https://evil.example", host: "memes.example", trust: true, want: false},
} {
	t.Run(tc.name, func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "http://"+tc.host+"/", nil)
		req.Host = tc.host
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("X-Forwarded-Proto", "https")
		if got := NewOriginPolicy(tc.allowlist).Allows(req, tc.trust); got != tc.want {
			t.Fatalf("Allows=%v want=%v", got, tc.want)
		}
	})
}
~~~

- [ ] **Step 2: Запустить tests**

~~~bash
cd backend
go test ./internal/httpapi -run 'TestOriginPolicy|TestCORS|TestWSRejectsForeignOrigin' -count=1
~~~

Expected: FAIL against reflected CORS and CheckOrigin=true.

- [ ] **Step 3: Реализовать normalized exact-match policy**

Парсить ALLOWED_ORIGINS один раз at startup. Нормализовать scheme and host, запрещать path/query/fragment/userinfo. Effective scheme берётся из TLS, либо из перезаписанного nginx заголовка X-Forwarded-Proto только при trustProxyHeaders=true. Allows возвращает true для empty Origin, exact effective origin или exact allowlist item; wildcard и совпадение только по suffix отсутствуют.

~~~go
func (p OriginPolicy) Allows(r *http.Request, trustProxyHeaders bool) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" { return true }
	normalized, ok := normalizeOrigin(origin)
	if !ok { return false }
	if normalized == effectiveRequestOrigin(r, trustProxyHeaders) { return true }
	_, ok = p.allowed[normalized]
	return ok
}
~~~

- [ ] **Step 4: Применить policy к CORS**

withCORS становится method or receives OriginPolicy. Для allowed Origin выставлять Access-Control-Allow-Origin равным проверенному origin, Vary: Origin и credentials. Disallowed preflight возвращает 403 без CORS headers; disallowed ordinary browser request тоже 403.

~~~go
func (a *AppWithGame) withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && !a.OriginPolicy.Allows(r, a.TrustProxyHeaders) {
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return
		}
		if origin != "" { setAllowedCORSHeaders(w, origin) }
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
~~~

- [ ] **Step 5: Применить ту же policy до WebSocket upgrade**

Заменить global upgrader с CheckOrigin=true на upgrader, чей CheckOrigin вызывает a.OriginPolicy.Allows(r). Foreign origin получает 403 and never reaches hub.

~~~go
upgrader := websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return a.OriginPolicy.Allows(r, a.TrustProxyHeaders)
	},
}
conn, err := upgrader.Upgrade(w, r, nil)
~~~

- [ ] **Step 6: Подключить environment**

В main.go:

~~~go
app.SetAllowedOrigins(os.Getenv("ALLOWED_ORIGINS"))
~~~

Default empty означает same-origin only. Для Vite/LAN явные origins перечисляются через comma.

- [ ] **Step 7: Запустить HTTP, admin-cookie and WS tests**

~~~bash
cd backend
go test ./internal/httpapi -count=1
go test -race ./internal/httpapi -count=1
~~~

Expected: PASS; admin login remains usable same-origin, explicit local origin works, foreign origin is denied.

- [ ] **Step 8: Commit**

~~~bash
git add backend/internal/httpapi/origin_policy.go backend/internal/httpapi/origin_policy_test.go backend/internal/httpapi/httpapi.go backend/internal/httpapi/handlers_match.go backend/internal/httpapi/ws.go backend/internal/httpapi/ws_test.go backend/cmd/server/main.go
git commit -m "fix: restrict browser and websocket origins"
~~~

---

### Task 7: Финальная backend-регрессия

**Files:**
- Modify only when final regression coverage is missing: backend/internal/httpapi/multiplayer_api_integration_test.go
- Verify only: backend/migrations/001_init.sql

**Interfaces:**
- Produces: доказательство совместной работы одного baseline и полного multiplayer API.

- [ ] **Step 1: Поднять PostgreSQL и проверить baseline на clean schema**

~~~bash
docker compose up -d db
cd backend
TEST_DATABASE_URL='postgres://memes-admin:memes-admin@127.0.0.1:6404/memes?sslmode=disable' go test ./internal/migrate -run TestBaselineSchema -count=1
~~~

Expected: 001_init.sql применяется один раз.

- [ ] **Step 2: Запустить полный suite with PostgreSQL**

~~~bash
cd backend
TEST_DATABASE_URL='postgres://memes-admin:memes-admin@127.0.0.1:6404/memes?sslmode=disable' go test ./... -count=1
~~~

Expected: PASS for reveal, skip, roster lock, winner modes and archive tests.

- [ ] **Step 3: Запустить vet and race**

~~~bash
cd backend
go vet ./...
go test -race ./... -count=1
~~~

Expected: PASS.

- [ ] **Step 4: Проверить единственную SQL migration**

~~~bash
find backend/migrations -maxdepth 1 -name '*.sql' -print
~~~

Expected: только backend/migrations/001_init.sql.

- [ ] **Step 5: Commit только при дополнительных test fixes**

~~~bash
git diff --exit-code -- backend/migrations/001_init.sql
git add backend/internal/httpapi/multiplayer_api_integration_test.go
git commit -m "test: cover MVP1 multiplayer backend flow"
~~~

Если файлы не изменились, commit не создавать.
