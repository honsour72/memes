# План реализации аутентификации игровых сессий

> **Для agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Цель:** заменить доверие к публичному `playerId` на безопасные токены игровых сессий и ввести отдельные права организатора во всех backend- и frontend-потоках.

**Архитектура:** при create/join backend выдаёт 32-байтовый случайный токен, хранит только SHA-256 и определяет действующего игрока по Bearer-токену. REST получает игрока из аутентифицированного контекста, WebSocket принимает токен только в первом subscribe-фрейме, а фронтенд хранит пару `{playerId, token}` по коду матча.

**Стек:** Go, `net/http`, `database/sql`, PostgreSQL, Gorilla WebSocket, React 18, TypeScript, Vitest, Testing Library.

**Спецификация:** `docs/superpowers/specs/2026-08-26-player-session-auth-design.md`

## Общие ограничения

- До первого production-релиза изменяется только `backend/migrations/001_init.sql`; новая миграция не создаётся.
- Существующая пользовательская база не удаляется и не очищается.
- Токен содержит ровно 32 случайных байта и кодируется через `base64.RawURLEncoding`.
- В PostgreSQL хранится только SHA-256 токена в `BYTEA`; исходный токен не логируется.
- `playerId` остаётся публичным идентификатором DTO и никогда не авторизует действие.
- `X-Player-ID` и `?playerId=` удаляются без fallback совместимости.
- HTTP использует `Authorization: Bearer <playerToken>`.
- WebSocket получает токен только через первый subscribe-фрейм размером не более 4 КиБ.
- Table view остаётся публичным и read-only.
- Каждое изменение поведения проходит цикл RED → GREEN → REFACTOR.
- Коммиты включают только файлы текущей задачи; остальные untracked-файлы не добавляются.

---

### Задача 1: криптографический токен и базовая схема

**Файлы:**
- Создать: `backend/internal/playersession/token.go`
- Создать: `backend/internal/playersession/token_test.go`
- Изменить: `backend/migrations/001_init.sql`
- Создать: `backend/internal/migrate/schema_integration_test.go`

**Интерфейсы:**
- Создаёт: `playersession.New() (raw string, hash []byte, err error)`
- Создаёт: `playersession.Hash(raw string) ([]byte, error)`
- Создаёт: `playersession.ErrInvalidToken`
- Схема создаёт: `matches.host_player_id`, `players.session_token_hash`

- [x] **Шаг 1: написать failing-тесты токена**

```go
func TestNewCreatesValidDistinctTokens(t *testing.T) {
	first, firstHash, err := New()
	if err != nil { t.Fatal(err) }
	second, _, err := New()
	if err != nil { t.Fatal(err) }
	decoded, err := base64.RawURLEncoding.DecodeString(first)
	if err != nil || len(decoded) != 32 { t.Fatalf("invalid token: %q", first) }
	if first == second { t.Fatal("tokens must be distinct") }
	want := sha256.Sum256(decoded)
	if !bytes.Equal(firstHash, want[:]) { t.Fatal("unexpected hash") }
}

func TestHashRejectsMalformedOrWrongLengthTokens(t *testing.T) {
	for _, raw := range []string{"", "not-base64!", base64.RawURLEncoding.EncodeToString(make([]byte, 31))} {
		if _, err := Hash(raw); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("Hash(%q): want ErrInvalidToken, got %v", raw, err)
		}
	}
}
```

- [x] **Шаг 2: убедиться, что тесты падают из-за отсутствующего пакета**

Выполнить: `cd backend && go test ./internal/playersession -run 'Test(New|Hash)' -v`

Ожидается: `FAIL` с ошибкой об отсутствующих `New`, `Hash` и `ErrInvalidToken`.

- [x] **Шаг 3: реализовать минимальный пакет токенов**

```go
package playersession

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
)

const tokenBytes = 32

var ErrInvalidToken = errors.New("invalid player session token")

func New() (string, []byte, error) {
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil { return "", nil, err }
	raw := base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256(b)
	return raw, sum[:], nil
}

func Hash(raw string) ([]byte, error) {
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || len(b) != tokenBytes { return nil, ErrInvalidToken }
	sum := sha256.Sum256(b)
	return sum[:], nil
}
```

- [x] **Шаг 4: проверить GREEN**

Выполнить: `cd backend && go test ./internal/playersession -v`

Ожидается: оба теста проходят.

- [x] **Шаг 5: изменить единственную базовую миграцию**

Добавить `host_player_id UUID` в `matches`, `session_token_hash BYTEA NOT NULL UNIQUE` в `players` и после `CREATE TABLE players`:

```sql
ALTER TABLE matches
    ADD CONSTRAINT fk_matches_host_player
    FOREIGN KEY (host_player_id) REFERENCES players(id) ON DELETE SET NULL;
```

- [x] **Шаг 6: добавить интеграционную проверку baseline-схемы**

Тест в отдельной схеме применяет `migrations.FS`, затем проверяет:

```go
for _, check := range []struct{ table, column string }{
	{"matches", "host_player_id"},
	{"players", "session_token_hash"},
} {
	var exists bool
	err := db.QueryRow(`SELECT EXISTS (
		SELECT 1 FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = $1 AND column_name = $2
	)`, check.table, check.column).Scan(&exists)
	if err != nil || !exists { t.Fatalf("missing %s.%s: %v", check.table, check.column, err) }
}
```

Тест пропускается без `TEST_DATABASE_URL`, создаёт `player_auth_schema_test` и удаляет только эту схему через `t.Cleanup`.

- [x] **Шаг 7: проверить миграционный тест на доступной чистой схеме**

Выполнить: `cd backend && TEST_DATABASE_URL="$DATABASE_URL" go test ./internal/migrate -run TestBaselinePlayerSessionSchema -v`

Ожидается: `PASS`; при отсутствии переменной — явно зафиксированный `SKIP`, который закрывается в финальной Docker-проверке.

- [x] **Шаг 8: зафиксировать задачу**

```bash
git add backend/internal/playersession backend/migrations/001_init.sql backend/internal/migrate/schema_integration_test.go
git commit -m "feat: add secure player session tokens"
```

---

### Задача 2: атомарное создание организатора и session-aware store

**Файлы:**
- Изменить: `backend/internal/store/store.go`
- Изменить: `backend/internal/store/store_test.go`
- Изменить: `backend/internal/game/engine_test.go`
- Изменить: `backend/internal/httpapi/httpapi_test.go`

**Интерфейсы:**
- Изменяет: `store.Match` получает `HostPlayerID sql.NullString`
- Изменяет: `store.CreatePlayerParams` получает `SessionTokenHash []byte`
- Создаёт: `Store.CreateMatchWithHost(ctx, params, displayName, tokenHash) (*Match, *Player, error)`
- Создаёт: `Store.GetPlayerBySessionTokenHash(ctx, hash) (*Player, error)`
- Создаёт: `Store.DeactivatePlayerAndTransferHost(ctx, matchID, playerID) (newHostID string, err error)`
- Создаёт: `createMatchTx(ctx context.Context, tx *sql.Tx, params CreateMatchParams) (*Match, error)`
- Создаёт: `createPlayerTx(ctx context.Context, tx *sql.Tx, params CreatePlayerParams, joinOrder int) (*Player, error)`

- [x] **Шаг 1: написать failing-тест транзакции создания матча и host**

SQLMock ожидает `BEGIN`, INSERT матча, INSERT игрока с `session_token_hash`, UPDATE `host_player_id`, `COMMIT` и проверяет `HostPlayerID`/`JoinOrder == 1`. Отдельный тест возвращает ошибку на INSERT игрока и ожидает `ROLLBACK`.

```go
m, host, err := s.CreateMatchWithHost(ctx, params, "Alice", []byte("token-hash"))
if err != nil { t.Fatal(err) }
if !m.HostPlayerID.Valid || m.HostPlayerID.String != host.ID { t.Fatalf("host mismatch") }
if host.JoinOrder != 1 { t.Fatalf("join order: %d", host.JoinOrder) }
```

- [x] **Шаг 2: написать failing-тесты lookup и передачи host**

```go
player, err := s.GetPlayerBySessionTokenHash(ctx, []byte("hash"))
if err != nil || player.ID != "player-2" { t.Fatalf("lookup: %+v %v", player, err) }

newHost, err := s.DeactivatePlayerAndTransferHost(ctx, "match-1", "player-1")
if err != nil || newHost != "player-2" { t.Fatalf("transfer: %q %v", newHost, err) }
```

SQL передачи должен блокировать матч и игроков, деактивировать target, выбрать активного игрока с минимальным `join_order` и обновить host в одной транзакции.

- [x] **Шаг 3: подтвердить RED**

Выполнить: `cd backend && go test ./internal/store -run 'Test(CreateMatchWithHost|GetPlayerBySessionTokenHash|DeactivatePlayerAndTransferHost)' -v`

Ожидается: `FAIL` из-за отсутствующих методов и поля `HostPlayerID`.

- [x] **Шаг 4: обновить scans матчей и игроков**

Все SELECT/RETURNING матча используют единый порядок с `host_player_id`:

```sql
SELECT id, code, status, game_started_at, host_player_id,
       max_players, card_hand_size, situation_limit, time_limit_seconds,
       winner_mode, allowed_tag_ids, meme_tag_ids, situation_tag_ids,
       situation_tag_mode, created_at
FROM matches
```

Hash не добавляется в публичную структуру `Player`; lookup выбирает обычные поля игрока по `session_token_hash = $1`.

- [x] **Шаг 5: реализовать атомарное создание**

```go
func (s *Store) CreateMatchWithHost(ctx context.Context, p CreateMatchParams, displayName string, tokenHash []byte) (*Match, *Player, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil { return nil, nil, err }
	defer func() { _ = tx.Rollback() }()

	m, err := createMatchTx(ctx, tx, p)
	if err != nil { return nil, nil, err }
	host, err := createPlayerTx(ctx, tx, CreatePlayerParams{
		MatchID: m.ID, DisplayName: displayName, SessionTokenHash: tokenHash,
	}, 1)
	if err != nil { return nil, nil, err }
	if _, err = tx.ExecContext(ctx, `UPDATE matches SET host_player_id = $1 WHERE id = $2`, host.ID, m.ID); err != nil {
		return nil, nil, err
	}
	if err = tx.Commit(); err != nil { return nil, nil, err }
	m.HostPlayerID = sql.NullString{String: host.ID, Valid: true}
	return m, host, nil
}
```

- [x] **Шаг 6: реализовать lookup и передачу host**

`DeactivatePlayerAndTransferHost` использует `SELECT host_player_id FROM matches WHERE id = $1 FOR UPDATE`, обновляет `players.is_active`, выбирает `ORDER BY join_order LIMIT 1 FOR UPDATE` и меняет host только если вышел текущий host.

- [x] **Шаг 7: проверить GREEN и весь store**

Выполнить: `cd backend && go test ./internal/store -v`

Ожидается: новые и существующие store-тесты проходят после обновления общих row fixtures на `host_player_id`. Затем `go test ./...` проходит после механического обновления тех же match fixtures в `game` и `httpapi`.

- [x] **Шаг 8: зафиксировать задачу**

```bash
git add backend/internal/store/store.go backend/internal/store/store_test.go backend/internal/game/engine_test.go backend/internal/httpapi/httpapi_test.go
git commit -m "feat: persist player sessions and match host"
```

---

### Задача 3: secure create/join API

**Файлы:**
- Изменить: `backend/internal/httpapi/httpapi.go`
- Изменить: `backend/internal/httpapi/httpapi_test.go`

**Интерфейсы:**
- `createMatchRequest` получает обязательный `DisplayName string`
- `joinMatchResponse` получает `PlayerToken string json:"playerToken"`
- `POST /api/v1/matches` возвращает тот же session-response, что и join

- [x] **Шаг 1: написать failing-тест create с host-сессией**

```go
body := `{"displayName":"Alice","maxPlayers":4,"cardHandSize":6,"limitType":"situations","situationLimit":10,"winnerMode":"leader_only","situationTagMode":"any"}`
// SQLMock ожидает транзакцию CreateMatchWithHost.
// Ответ должен содержать match.code, player.id и непустой playerToken.
if resp.PlayerToken == "" || resp.Player.DisplayName != "Alice" {
	t.Fatalf("unexpected session response: %+v", resp)
}
```

Добавить отдельный тест `displayName` из пробелов → `400`.

- [x] **Шаг 2: написать failing-тест join, который сохраняет hash, но возвращает raw token**

SQLMock проверяет, что INSERT игрока получает `[]byte` длиной 32, а JSON содержит raw `playerToken`, декодируемый в 32 байта.

Отдельный тест вызывает неуспешный join через полный router и проверяет, что `broadcastState` не запускается. Для этого `handleJoinMatch` возвращает `true` только после успешной записи JSON, а router вызывает broadcast только при `true`.

- [x] **Шаг 3: подтвердить RED**

Выполнить: `cd backend && go test ./internal/httpapi -run 'Test(CreateMatch_WithHostSession|CreateMatch_EmptyDisplayName|JoinMatch_ReturnsPlayerSession)' -v`

Ожидается: `FAIL`, потому что API ещё возвращает только матч или игрока без токена.

- [x] **Шаг 4: реализовать общий session-response**

```go
type playerSessionResponse struct {
	Match       matchResponse  `json:"match"`
	Player      playerResponse `json:"player"`
	PlayerToken string         `json:"playerToken"`
}
```

Create и join вызывают `playersession.New()`, передают hash в store и добавляют raw token только в успешный ответ. Ошибки не должны логировать raw token. `handleJoinMatch` возвращает признак успеха, чтобы failed join не создавал broadcast.

- [x] **Шаг 5: проверить GREEN и regression create/join**

Выполнить: `cd backend && go test ./internal/httpapi -run 'Test(CreateMatch|JoinMatch)' -v`

Ожидается: все create/join-тесты проходят после обновления старых expectations на транзакцию и `displayName`.

- [x] **Шаг 6: зафиксировать задачу**

```bash
git add backend/internal/httpapi/httpapi.go backend/internal/httpapi/httpapi_test.go
git commit -m "feat: issue player sessions on create and join"
```

---

### Задача 4: Bearer-аутентификация и REST-права

**Файлы:**
- Создать: `backend/internal/httpapi/player_auth.go`
- Создать: `backend/internal/httpapi/player_auth_test.go`
- Изменить: `backend/internal/httpapi/handlers_match.go`
- Изменить: `backend/internal/httpapi/state.go`
- Изменить: `backend/internal/httpapi/httpapi.go`
- Изменить: `backend/internal/httpapi/httpapi_test.go`

**Интерфейсы:**
- Создаёт: `bearerToken(r *http.Request) (string, error)`
- Создаёт: `AppWithGame.authenticateToken(ctx, code, rawToken, requireActive) (*store.Match, *store.Player, *authError)`
- Создаёт: `AppWithGame.requirePlayer(w, r, code) (*store.Match, *store.Player, bool)`
- Добавляет в state: `match.hostPlayerId`

- [x] **Шаг 1: написать failing unit-тесты Bearer parser**

```go
tests := []struct{ header string; ok bool }{
	{"Bearer valid-token", true},
	{"", false},
	{"Basic abc", false},
	{"Bearer one two", false},
	{"bearer lowercase", true}, // auth scheme is case-insensitive
}
```

- [x] **Шаг 2: написать failing handler-тесты на подмену личности**

Проверить следующие свойства:

```go
// Публичный UUID больше не credential.
req.Header.Set("X-Player-ID", "victim-player")
// Без Authorization submit должен вернуть 401.

// ?playerId=victim-player без Authorization возвращает публичное состояние без myHand.

// Bearer-токен из match-B на маршруте match-A возвращает 403.
```

Добавить table-driven тест для start, submit, vote, leave, kick, skip, leader-pick и rate: acting player берётся из token lookup, а не из header/body.

Добавить отдельные случаи для неизвестного и неактивного token. Неизвестный возвращает `401`, неактивный — `403`; оба ответа не содержат raw token.

- [x] **Шаг 3: написать failing-тесты ролей host и leader**

- обычный игрок не запускает матч, не исключает и не пропускает ожидание (`403`);
- host может выполнить эти действия;
- текущий leader может вызвать leader-pick без роли host;
- host без роли текущего leader получает `403` на leader-pick.

- [x] **Шаг 4: подтвердить RED**

Выполнить: `cd backend && go test ./internal/httpapi -run 'Test(BearerToken|PlayerImpersonation|CrossMatchToken|HostAuthorization|LeaderAuthorization)' -v`

Ожидается: `FAIL` из-за отсутствующего Bearer-контракта.

- [x] **Шаг 5: реализовать аутентификационный helper**

```go
type authError struct {
	Status  int
	Message string
}

func unauthorized(message string) *authError { return &authError{Status: http.StatusUnauthorized, Message: message} }
func forbidden(message string) *authError { return &authError{Status: http.StatusForbidden, Message: message} }
func notFoundAuthError() *authError { return &authError{Status: http.StatusNotFound, Message: "match not found"} }
func internalAuthError(error) *authError { return &authError{Status: http.StatusInternalServerError, Message: "authentication failed"} }
```

```go
func (a *AppWithGame) authenticateToken(ctx context.Context, code, raw string, requireActive bool) (*store.Match, *store.Player, *authError) {
	hash, err := playersession.Hash(raw)
	if err != nil { return nil, nil, unauthorized("invalid player token") }
	m, err := a.Store.GetMatchByCode(ctx, code)
	if err != nil { return nil, nil, internalAuthError(err) }
	if m == nil { return nil, nil, notFoundAuthError() }
	p, err := a.Store.GetPlayerBySessionTokenHash(ctx, hash)
	if err != nil { return nil, nil, internalAuthError(err) }
	if p == nil { return nil, nil, unauthorized("invalid player token") }
	if p.MatchID != m.ID { return nil, nil, forbidden("player token belongs to another match") }
	if requireActive && !p.IsActive { return nil, nil, forbidden("player is inactive") }
	return m, p, nil
}
```

`requirePlayer` записывает проверенный `player.ID` в logging context и сам отправляет согласованный JSON error.

- [x] **Шаг 6: заменить identity во всех REST handlers**

Применить таблицу:

| Handler | Проверка после `requirePlayer` |
|---|---|
| `handleStartMatch` | `m.HostPlayerID == player.ID` |
| `handleSubmitMeme` | игрок не текущий leader |
| `handleVote` | игрок не текущий leader |
| `handleLeaveMatch` | target всегда `player.ID` |
| `handleKickPlayer` | caller host, target не caller |
| `handleSkipRoundWait` | caller host |
| `handleLeaderPick` | caller текущий leader |
| `handleRateSituation` | rating записывается от `player.ID` |

Удалить чтение `X-Player-ID`. В CORS allow-headers оставить `Authorization`, удалить `X-Player-ID`.

- [x] **Шаг 7: сделать state публичным или персонализированным по Bearer**

`handleGetMatchState` не читает query `playerId`. При пустом Authorization передаёт в `getMatchState` пустой player ID; при непустом заголовке строго аутентифицирует токен. В `MatchStateMatch` и TypeScript DTO передаётся `HostPlayerID`.

- [x] **Шаг 8: подключить атомарную передачу host при leave**

`deactivatePlayer` вызывает `DeactivatePlayerAndTransferHost` вместо отдельного `SetPlayerActive`. `canManagePlayers` сравнивает caller с `m.HostPlayerID`, а не с первым игроком или лидером раунда.

- [x] **Шаг 9: проверить GREEN и отсутствие старого credential в REST**

Выполнить:

```bash
cd backend
go test ./internal/httpapi -v
go test ./internal/game ./internal/store
rg -n 'X-Player-ID|Query\(\)\.Get\("playerId"\)' internal
```

Ожидается: тесты проходят; `rg` не находит старый контракт в REST production Go-коде. Единственное временное совпадение `playerId` остаётся в `ws.go` и удаляется следующей задачей.

- [x] **Шаг 10: зафиксировать задачу**

```bash
git add backend/internal/httpapi backend/internal/store/store.go backend/internal/store/store_test.go
git commit -m "feat: authorize match actions with player tokens"
```

---

### Задача 5: аутентифицированный WebSocket subscribe

**Файлы:**
- Изменить: `backend/internal/httpapi/ws.go`
- Создать: `backend/internal/httpapi/ws_test.go`

**Интерфейсы:**
- Создаёт: `wsSubscribeRequest{Type, Mode, Token string}`
- Создаёт: `AppWithGame.resolveWSSubscription(ctx, code, request) (playerID string, authErr *authError)`
- Создаёт: `closePolicyViolation(conn *websocket.Conn)` с generic close reason без token
- URL: `/api/v1/ws/match/:code` без identity query

- [x] **Шаг 1: написать failing-тест parser/resolve**

```go
tableReq := wsSubscribeRequest{Type: "subscribe", Mode: "table"}
playerID, authErr := app.resolveWSSubscription(ctx, "ABC", tableReq)
if authErr != nil || playerID != "" { t.Fatalf("table: %q %v", playerID, authErr) }

playerReq := wsSubscribeRequest{Type: "subscribe", Mode: "player", Token: rawToken}
playerID, authErr = app.resolveWSSubscription(ctx, "ABC", playerReq)
if authErr != nil || playerID != "player-1" { t.Fatalf("player: %q %v", playerID, authErr) }
```

Добавить malformed mode, отсутствующий token и cross-match token.

- [x] **Шаг 2: написать failing WebSocket integration-тесты**

Через `httptest.NewServer` и `websocket.DefaultDialer` проверить:

- до subscribe состояние не приходит;
- table subscribe получает state без `myHand`;
- player subscribe получает только свою руку;
- invalid token закрывается с `websocket.ClosePolicyViolation`;
- frame больше 4 КиБ закрывается до `Hub.Subscribe`;
- отсутствие первого frame пять секунд закрывает соединение;
- query `?playerId=victim` не персонализирует соединение.
- второй subscribe-фрейм после успешной подписки закрывает соединение с `ClosePolicyViolation`.

- [x] **Шаг 3: подтвердить RED**

Выполнить: `cd backend && go test ./internal/httpapi -run 'TestWS(Resolve|Subscribe|Rejects)' -v`

Ожидается: `FAIL`, потому что текущий handler подписывает клиента до проверки и читает `playerId` из URL.

- [x] **Шаг 4: реализовать handshake до Hub.Subscribe**

```go
conn.SetReadLimit(4 << 10)
_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
messageType, payload, err := conn.ReadMessage()
if err != nil || messageType != websocket.TextMessage {
	closePolicyViolation(conn)
	return
}
var sub wsSubscribeRequest
if err := json.Unmarshal(payload, &sub); err != nil {
	closePolicyViolation(conn)
	return
}
playerID, authErr := a.resolveWSSubscription(r.Context(), code, sub)
if authErr != nil {
	closePolicyViolation(conn)
	return
}
```

```go
func closePolicyViolation(conn *websocket.Conn) {
	_ = conn.WriteControl(
		websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "invalid subscription"),
		time.Now().Add(wsWriteTimeout),
	)
}
```

Только после этого сбросить read deadline на `wsReadTimeout`, установить pong-handler и вызвать `Hub.Subscribe(code, playerID)`. Read loop декодирует последующие text frames и закрывает соединение с `ClosePolicyViolation`, если получает повторный `type=subscribe`.

- [x] **Шаг 5: проверить GREEN, race и утечки hub**

Выполнить:

```bash
cd backend
go test ./internal/httpapi -run 'TestWS' -v
go test -race ./internal/httpapi -run 'TestWS'
```

Ожидается: все WS-тесты проходят, race detector не сообщает гонок.

- [x] **Шаг 6: зафиксировать задачу**

```bash
git add backend/internal/httpapi/ws.go backend/internal/httpapi/ws_test.go
git commit -m "feat: authenticate websocket subscriptions"
```

---

### Задача 6: frontend session storage и API-клиент

**Файлы:**
- Создать: `frontend/src/auth/playerSession.ts`
- Создать: `frontend/src/auth/playerSession.test.ts`
- Изменить: `frontend/src/api/types.ts`
- Изменить: `frontend/src/api/client.ts`
- Изменить: `frontend/src/api/client.test.ts`
- Изменить: `frontend/src/hooks/useMatchState.ts`
- Изменить: `frontend/src/hooks/useMatchState.test.ts`

**Интерфейсы:**
- Создаёт: `StoredPlayerSession { playerId: string; token: string }`
- Создаёт: `getStoredPlayerSession`, `setStoredPlayerSession`, `clearStoredPlayerSession`
- Создаёт: `ApiError` с полями `status` и `code`
- Изменяет: игровые API-функции принимают token, не player ID
- Изменяет: `getMatchState(code, token?, signal?)` принимает `AbortSignal`
- Изменяет: `subscribeMatchState(code, subscription, onState, onStatus)`

- [x] **Шаг 1: написать failing storage-тесты**

```ts
setStoredPlayerSession("abc", { playerId: "p1", token: "secret" });
expect(getStoredPlayerSession("ABC")).toEqual({ playerId: "p1", token: "secret" });
expect(localStorage.getItem("meme-game-sessions")).toContain("secret");

localStorage.setItem("meme-game-player", JSON.stringify({ ABC: "legacy-id" }));
expect(getStoredPlayerSession("ABC")).toBeNull();
expect(localStorage.getItem("meme-game-player")).toBeNull();
```

- [x] **Шаг 2: подтвердить storage RED и реализовать модуль**

Выполнить: `cd frontend && npm test -- --run src/auth/playerSession.test.ts`

После ожидаемого `FAIL` реализовать нормализацию кода через `trim().toUpperCase()`, предпочтение `localStorage`, fallback `sessionStorage` и удаление legacy-ключа.

- [x] **Шаг 3: написать failing API-тесты Bearer и create/join response**

```ts
await api.submitMeme("ABC", "secret-token", "meme-1");
expect(fetch).toHaveBeenCalledWith(
  expect.stringContaining("/api/v1/matches/ABC/rounds/current/submit"),
  expect.objectContaining({ headers: expect.objectContaining({ Authorization: "Bearer secret-token" }) }),
);
expect(JSON.stringify((fetch as any).mock.calls)).not.toContain("X-Player-ID");

await api.getMatchState("ABC", "secret-token");
expect((fetch as any).mock.calls[0][0]).not.toContain("playerId=");
```

- [x] **Шаг 4: написать failing WS-клиент тест**

После `mockWebSocket.open()` ожидать:

```ts
expect(mockWebSocket.send).toHaveBeenCalledWith(JSON.stringify({
  type: "subscribe", mode: "player", token: "secret-token",
}));
```

Для `{ mode: "table" }` токен отсутствует. Повторное соединение отправляет frame заново.

Тестовый helper определяет управляемый fake:

```ts
class MockWebSocket {
  static instances: MockWebSocket[] = [];
  send = vi.fn();
  close = vi.fn();
  onopen: (() => void) | null = null;
  onmessage: ((event: { data: string }) => void) | null = null;
  onclose: (() => void) | null = null;
  constructor(public url: string) { MockWebSocket.instances.push(this); }
  open() { this.onopen?.(); }
}
```

- [x] **Шаг 5: реализовать единый request helper и новый WS contract**

```ts
export class ApiError extends Error {
  constructor(message: string, public status: number, public code?: string) { super(message); }
}

function playerHeaders(token: string, json = false): HeadersInit {
  return {
    ...(json ? { "Content-Type": "application/json" } : {}),
    Authorization: `Bearer ${token}`,
  };
}

export type MatchSubscription =
  | { mode: "player"; token: string }
  | { mode: "table" };
```

На `ws.onopen` сначала отправлять subscribe frame, затем выставлять status `open`.

- [x] **Шаг 6: переписать `useMatchState` на session и отмену устаревших запросов**

Hook читает `StoredPlayerSession`, передаёт token в REST/WS, использует `AbortController` и возвращает:

```ts
return {
  state, loading, error, refresh,
  session,
  playerId: session?.playerId ?? null,
  unauthorized,
  connectionStatus,
};
```

При `ApiError.status === 401` очищает только текущий code и выставляет `unauthorized=true`. Effect зависит от `code`, `session?.token` и `useWs`, а cleanup отменяет fetch и WS.

- [x] **Шаг 7: проверить GREEN frontend core**

Выполнить:

```bash
cd frontend
npm test -- --run src/auth/playerSession.test.ts src/api/client.test.ts src/hooks/useMatchState.test.ts
```

Ожидается: storage, API, WS и hook-тесты проходят без warnings об update после unmount.

- [x] **Шаг 8: зафиксировать задачу**

```bash
git add frontend/src/auth frontend/src/api frontend/src/hooks/useMatchState.ts frontend/src/hooks/useMatchState.test.ts
git commit -m "feat: use secure player sessions in frontend client"
```

---

### Задача 7: подключить player session ко всем страницам

**Файлы:**
- Изменить: `frontend/src/ui/pages/CreateMatchPage.tsx`
- Создать: `frontend/src/ui/pages/CreateMatchPage.test.tsx`
- Изменить: `frontend/src/ui/pages/JoinMatchPage.tsx`
- Создать: `frontend/src/ui/pages/JoinMatchPage.test.tsx`
- Изменить: `frontend/src/ui/pages/LobbyPage.tsx`
- Создать: `frontend/src/ui/pages/LobbyPage.test.tsx`
- Изменить: `frontend/src/ui/pages/PlayPage.tsx`
- Изменить: `frontend/src/ui/pages/ResultsPage.tsx`
- Изменить: `frontend/src/ui/pages/TableViewPage.tsx`

**Интерфейсы:**
- Create сохраняет session-response и переходит в `/match/:code/lobby`
- Join сохраняет session-response
- Игровые страницы передают `session.token`
- Lobby определяет права через `state.match.hostPlayerId`
- Table view подписывается только с `{mode: "table"}`

- [x] **Шаг 1: написать failing-тест страницы создания**

Через Testing Library и `MemoryRouter` заполнить имя организатора, отправить форму, вернуть mock response с `playerToken` и проверить:

```ts
expect(api.createMatch).toHaveBeenCalledWith(expect.objectContaining({ displayName: "Alice" }));
expect(getStoredPlayerSession("ABC12345")).toEqual({ playerId: "host-1", token: "host-token" });
expect(screen.getByTestId("location")).toHaveTextContent("/match/ABC12345/lobby");
```

- [x] **Шаг 2: написать failing-тесты join и lobby roles**

- join сохраняет `{playerId, token}`;
- восстановление вызывает `getMatchState(code, token)`, а не с player ID;
- `hostPlayerId === playerId` показывает Start/Kick;
- обычный игрок не видит host controls;
- start/kick/leave получают `session.token`.

- [x] **Шаг 3: подтвердить RED**

Выполнить: `cd frontend && npm test -- --run src/ui/pages/CreateMatchPage.test.tsx src/ui/pages/JoinMatchPage.test.tsx src/ui/pages/LobbyPage.test.tsx`

Ожидается: `FAIL`, потому что страницы ещё хранят только `playerId`.

- [x] **Шаг 4: изменить create/join flow**

В CreateMatch добавить обязательное имя организатора и включить `displayName` в body. После ответа:

```ts
setStoredPlayerSession(data.match.code, {
  playerId: data.player.id,
  token: data.playerToken,
});
navigate(`/match/${data.match.code}/lobby`, { replace: true });
```

Join выполняет тот же storage-вызов с кодом маршрута.

- [x] **Шаг 5: заменить вызовы всех игровых страниц**

Lobby, Play и Results используют `session.token` для start, submit, vote, leader-pick, skip, leave, kick и rate. UI сравнивает публичный `session.playerId` с `hostPlayerId`/`leaderPlayerId`, но не передаёт его как caller credential.

При `unauthorized=true` Lobby, Play и Results переходят в `/match/:code`. TableView вызывает hook с `{ useWs: true, tableView: true }` и никогда не читает session.

- [x] **Шаг 6: проверить GREEN страниц и TypeScript**

Выполнить:

```bash
cd frontend
npm test -- --run src/ui/pages/CreateMatchPage.test.tsx src/ui/pages/JoinMatchPage.test.tsx src/ui/pages/LobbyPage.test.tsx
npm test -- --run
npm run build
```

Ожидается: unit-тесты и production build проходят.

- [x] **Шаг 7: зафиксировать задачу**

```bash
git add frontend/src/ui/pages frontend/src/api/types.ts
git commit -m "feat: connect game pages to player sessions"
```

---

### Задача 8: сквозная проверка контракта и документация

**Файлы:**
- Изменить: `README.md`
- Изменить: `AGENTS.md`
- Изменить: `backend/internal/httpapi/httpapi_test.go`
- Изменить: `frontend/tests/e2e/create-match.spec.ts`

**Интерфейсы:**
- Документация описывает Bearer/WS subscribe contract и host permissions
- E2E create flow вводит имя организатора и попадает в lobby

- [x] **Шаг 1: обновить E2E create smoke test под новый контракт**

Тест вводит имя `Host`, создаёт матч, проверяет URL `/match/<code>/lobby`, наличие организатора и invite link. Network interception дополнительно проверяет отсутствие `X-Player-ID`.

- [x] **Шаг 2: обновить документацию без legacy-контракта**

README и AGENTS описывают:

```text
Authorization: Bearer <playerToken>
WS first frame: {"type":"subscribe","mode":"player","token":"..."}
Table first frame: {"type":"subscribe","mode":"table"}
```

Удалить утверждения, что UUID из join сам по себе идентифицирует игрока.

- [x] **Шаг 3: статически доказать удаление небезопасного контракта**

Выполнить:

```bash
rg -n 'X-Player-ID|[?&]playerId=|Query\(\)\.Get\("playerId"\)' backend frontend/src README.md AGENTS.md
```

Ожидается: нет совпадений, кроме отрицательных assertions в тестах и исторического design-документа.

- [x] **Шаг 4: поднять только PostgreSQL и проверить baseline migration**

```bash
docker compose up -d db
cd backend
TEST_DATABASE_URL='postgres://memes:memes@localhost:5432/memes?sslmode=disable' go test ./internal/migrate -run TestBaselinePlayerSessionSchema -v
```

Тест создаёт и удаляет только `player_auth_schema_test`; существующие таблицы пользователя не трогает.

- [x] **Шаг 5: выполнить полный backend verification gate**

```bash
cd backend
gofmt -w internal/playersession internal/store internal/httpapi internal/migrate/schema_integration_test.go
go test ./...
go test -race ./...
go vet ./...
```

Ожидается: все команды завершаются с кодом `0`.

- [x] **Шаг 6: выполнить полный frontend verification gate**

```bash
cd frontend
npm ci
npm test -- --run
npm run build
npm run test:e2e -- create-match.spec.ts
```

Ожидается: unit tests, TypeScript/Vite build и create-match E2E завершаются с кодом `0`.

- [x] **Шаг 7: проверить diff и зафиксировать пакет**

```bash
git diff --check
git status --short
git add README.md AGENTS.md frontend/tests/e2e/create-match.spec.ts backend/internal/httpapi/httpapi_test.go
git commit -m "test: verify secure multiplayer sessions"
```

В итоговом отчёте отдельно указать результаты backend unit/race/vet, frontend unit/build/E2E и интеграционной миграции. Нельзя утверждать готовность пакета по частичному набору проверок.

Дополнительно проверить, что production-код не передаёт token в structured logging:

```bash
rg -n 'slog\..*(token|playerToken)|"token"\s*,' backend/internal backend/cmd
```

Ожидаются только определения входного WS JSON-поля и отрицательные тесты; вызовов `slog` с token нет.
