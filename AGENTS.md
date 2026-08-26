# AGENTS.md

This file provides guidance to Codex (Codex.ai/code) when working with code in this repository.

## Project

Meme party game. One player creates a match, shares a link (or scans a QR on TV), others join on their phones. Optional read-only "table view" on a TV shows memes, scores, and a lobby QR code without taking up a player slot. The player roster is locked when the match starts; existing authenticated players may reconnect, but new players cannot join in progress.

- **Backend**: Go (`net/http` + `gorilla/websocket`), PostgreSQL via `pgx` driver + `lib/pq` for array types, `golang.org/x/image/webp` for upload sniffing.
- **Frontend**: React 18 + TypeScript, Vite, React Router. No state library, no CSS framework. `qrcode.react` for QR rendering.
- **Admin UI**: `/admin` page for meme/situation/tag CRUD. Browser login uses `ADMIN_USERNAME`/`ADMIN_PASSWORD` with an HttpOnly session cookie; `ADMIN_TOKEN` remains available for trusted scripts/bots. Disabled when neither auth mode is configured.
- **Analytics**: `game_events` table (designed to mirror to ClickHouse later).

## Commands

Run backend commands from `backend/`, frontend from `frontend/`.

| Task | Command |
|---|---|
| Start Postgres locally | `docker compose up -d db` (no auto-init; backend runs migrations on startup) |
| Apply the baseline migration manually | `psql -d memes -f backend/migrations/001_init.sql` |
| Run backend | `cd backend && go run ./cmd/server` (listens on `$HOST_IP:$HTTP_PORT`, default `0.0.0.0:8080`) |
| Backend tests | `cd backend && go test ./...` |
| Single Go test | `cd backend && go test ./internal/game -run TestName` |
| Run frontend dev | `cd frontend && npm run dev` (Vite on `:5173`, binds `0.0.0.0` for phone-on-WiFi access) |
| Frontend build | `cd frontend && npm run build` |
| Frontend unit tests | `cd frontend && npm test` (Vitest + jsdom) |
| Frontend e2e (Playwright) | `cd frontend && npm run test:e2e` |

The backend loads `.env` from its CWD via `godotenv`, so always run it from `backend/`.

## Architecture

### Backend layers (`backend/internal/`)

- **`migrate/`** — applies `*.sql` files embedded from `backend/migrations/` (via `go:embed` in `migrations/embed.go`) on every server startup. Tracks applied filenames in `schema_migrations(filename PK, applied_at)`; each migration runs in its own transaction. `cmd/server/main.go` calls `migrate.Apply` between `db.Ping` and serving HTTP. `DISABLE_AUTO_MIGRATE=true` skips it for emergency recovery.
- **`store/`** — all SQL lives here. `Store` wraps `*sql.DB` and exposes typed methods (`CreateMatchWithHost`, `GetCurrentRound`, `AddSubmission`, `VoteCountsBySubmission`, etc). Create atomically inserts both match and host. Player session hashes are looked up with `GetPlayerBySessionTokenHash`; `DeactivatePlayerAndTransferHost` atomically deactivates a leaving player and transfers host to the earliest active player. Uses `pq.Array` for Postgres array columns (`allowed_tag_ids`, `current_hand_meme_ids`). Short invite codes generated via base32-encoded random bytes (`generateCode()`). `CreatePlayer` locks the match row and checks status, active capacity and the next `join_order` in one transaction, so concurrent joins cannot exceed `max_players` or add a player after start. `GetRandomMemesForHand` and `GetRandomSituationForMatch` honour `allowed_tag_ids` via `EXISTS` against the `meme_tags` / `situation_tags` junctions; empty list = no tag filter. List endpoints (`ListMemes`, `ListSituations`) batch-fetch tags in one round-trip per page.
- **`game/`** — pure game logic on top of `Store`. `Engine.StartMatch`, `SubmitMeme`, `LeaderPick`, `RecordVotes`, `advanceAfterRound`, `TryTransitionToDecision`. End-of-match detection (situation count, elapsed time, OR exhausted situation pool) happens in `advanceAfterRound`.
- **`storage/`** — `Storage` interface with `LocalDisk` implementation: writes files under `STORAGE_DIR` with random hex names and returns a public URL (`/static/uploads/memes/...`). Designed for an S3 implementation swap later.
- **`httpapi/`** — HTTP + WS layer.
  - `httpapi.go`: base `App` (store-only), CORS middleware, `/health`, `POST /api/matches`, `POST /api/matches/:code/join`.
  - `handlers_match.go`: `AppWithGame` embeds `App` + `Engine` + `Hub` + `Admin` + `Storage`. `Handler()` builds the `http.ServeMux` with routes. `WithAdmin(storage, token, username, password, sessionSecret)` enables admin routes when at least one auth mode is configured.
  - `state.go`: `buildMatchState` composes the full `MatchState` DTO. Submission meme details are **only** included once the round is `waiting_for_decision`, and author IDs/names stay hidden until the round has completed. Before decision only `submittedPlayerIds`/`submittedCount`/`hasSubmitted` are exposed. Personalized vote state stops offering another vote after the first one is recorded.
  - `player_auth.go`: parses `Authorization: Bearer <playerToken>`, hashes the raw token and verifies active-player membership in the requested match. Public UUIDs are never credentials.
  - `ws.go`: `MatchHub` is an in-memory `code -> set[client]` map with RW mutex. A connection is added only after its first frame is validated: `{"type":"subscribe","mode":"player","token":"..."}` or public read-only `{"type":"subscribe","mode":"table"}`. `BroadcastToMatch` calls its state builder once per unique authenticated `playerID`, so each player gets personalized state including `myHand`. **Keep-alive**: server pings every 25s (`wsPingInterval`), read deadline 60s, write deadline 10s. Pong handler extends the read deadline.
  - `admin.go`: `Admin` struct with `requireAdmin` middleware accepting either signed admin session cookie or Bearer `ADMIN_TOKEN`. Upload handler accepts multipart (`file`) or JSON (`imageUrl`). URL imports require public HTTPS destinations, revalidate redirects, reject non-public DNS answers, and dial the validated IP directly; every accepted image is validated and saved locally. Validates MIME via `http.DetectContentType` and dimensions via `image.DecodeConfig` (min 100×100, max 5 MB, jpeg/png/gif/webp). `DELETE` archives memes, situations and tags via `is_active=false`; records, tag links and stored images remain available for game history and restoration.
  - `placeholder.go`: generated SVG endpoint `/static/placeholder/<hexcolor>/<label>`. Replaces placehold.co URLs that may be geo-blocked.

Every state-changing HTTP handler does: action → `broadcastState(code)` (goroutine) → return JSON to the caller. The HTTP response is fast while updates push to all subscribers.

### Frontend (`frontend/src/`)

- **`api/client.ts`** — fetch wrappers + `subscribeMatchState` WebSocket helper with exponential backoff (1s → 16s max), reset on successful open. Surfaces `ConnectionStatus` via callback so the UI can show a "reconnecting" toast. URL resolution: `VITE_API_BASE` → `VITE_HOST_IP:VITE_API_PORT` → `window.location.origin` (when not Vite dev) → `http://localhost:8080`. `getPublicOrigin()` is used for invite link URLs.
- **`api/admin.ts`** — admin API wrappers using `credentials: include` for the HttpOnly admin cookie; bearer token fallback still exists for scripts.
- **`api/types.ts`** — mirrors `MatchState` shape from backend.
- **`auth/playerSession.ts`** — persists `{playerId, token}` per normalized match code under `meme-game-sessions`, preferring localStorage and falling back to sessionStorage. It removes the insecure legacy `meme-game-player` key.
- **`hooks/useMatchState.ts`** — pairs an abortable REST fetch with a WS subscription (pass `{ useWs: true }` on play/lobby and `{ useWs: true, tableView: true }` for TV). Player requests use the stored token; table view is forced public. Exposes `connectionStatus`, `session`, and `unauthorized`.
- **`ui/pages/`** — routes match `App.tsx`: `/`, `/create`, `/join`, `/match/:code` (join-by-name), `/match/:code/lobby`, `/match/:code/play`, `/match/:code/table`, `/match/:code/results`, `/profile`, `/admin`.
- **`ui/components/InviteLink.tsx`** — copy button + toggleable 200px QR code (`qrcode.react`).
- **`ui/components/ConnectionIndicator.tsx`** — small fixed toast, visible only when WS is reconnecting.
- **`ui/theme/ThemeProvider.tsx`** — light/dark/system (per-device, localStorage).

### Gameplay state machine

1. `matches.status`: `waiting_for_players` → `in_progress` → `completed`. New players may join only in `waiting_for_players`; after start only an existing active token may reconnect. End conditions: `situation_limit` reached, `time_limit_seconds` elapsed since `game_started_at`, OR the situation pool is exhausted (no unused situation matching `allowed_tag_ids`).
2. `rounds.status`: `waiting_for_submissions` → `waiting_for_decision` → `completed`. Transition to `waiting_for_decision` triggers when non-leader submission count equals non-leader player count (`Engine.TryTransitionToDecision`).
3. Winner selection is driven by `matches.winner_mode`:
   - `leader_only` → only leader calls `leader-pick`.
   - `vote_only` → non-leaders vote; `handleVote` calls `Engine.RecordVotes` once all non-leaders have voted.
4. After a round completes, `advanceAfterRound` rotates leader by `join_order`, picks an unused random situation filtered by `allowed_tag_ids`, creates the next round, and redeals hands via `DealHandsForMatch` (which also honours `allowed_tag_ids`).

### Database notes

- All IDs are UUIDs generated by PostgreSQL `gen_random_uuid()`; the baseline does not require an extension. Match invite codes (`matches.code`) are short base32 strings.
- `players.session_token_hash` stores only SHA-256 hashes of random 32-byte player tokens. `matches.host_player_id` identifies the organizer independently of the rotating round leader.
- `players.current_hand_meme_ids` is a `UUID[]`; `SetPlayerHand` / `RemoveMemeFromHandAndDrawOne` mutate it. Draw happens **after** submission so the hand always has `card_hand_size` cards during the round.
- `round_winners` supports ties (composite PK on `round_id`, `player_id`).
- `round_submissions` has `UNIQUE(round_id, player_id)` — one meme per player per round.
- Historical content references use `ON DELETE RESTRICT` for `rounds.situation_id` and `round_submissions.meme_id`; admin deletion must archive instead of removing rows.
- `round_votes` has `UNIQUE(round_id, voter_player_id)` — one vote per voter per round. `Store.AddVote` accepts only another player's submission from the same round.
- Situations are not repeated within a match: `GetRandomSituationForMatch` excludes IDs in the `rounds` table for that match.
- Seed placeholder memes are historical fallback rows; migration `008_deactivate_placeholder_memes.sql` deactivates `/static/placeholder/%` memes so new games use imported/uploaded real images.
- Tag taxonomy: single flat `tags` table with `applies_to enum('meme'|'situation'|'both')`, `is_filterable` (gates the public CreateMatch picker), `is_safe_default` (auto-selected when the picker is left empty), and `is_active` (archives a tag without removing content links). Memes/situations link via `meme_tags`/`situation_tags` junctions.

### Environment variables

Backend (`backend/.env`): `DATABASE_URL` *(optional, overrides `DB_*` if set)*, `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER`, `DB_PASSWORD`, `DB_SSLMODE`, `HOST_IP`, `HTTP_PORT`, `ADMIN_USERNAME`, `ADMIN_PASSWORD`, `ADMIN_SESSION_SECRET`, `ADMIN_TOKEN` *(optional bot/script bearer token)*, `STORAGE_DIR` *(default `static/uploads/memes`)*.

Frontend (`frontend/.env`): `VITE_API_BASE` *(overrides host+port)*, `VITE_HOST_IP`, `VITE_API_PORT`. For phone-on-same-WiFi testing, set `VITE_HOST_IP` to the machine's LAN IP.

### API surface

```
POST   /api/v1/matches                             body includes displayName; returns match, player, playerToken
GET    /api/v1/matches/:code                       public state; Bearer token enables personalized state/myHand
POST   /api/v1/matches/:code/join                  lobby only; body: {displayName}; returns match, player, playerToken
POST   /api/v1/matches/:code/start                 host Bearer token
POST   /api/v1/matches/:code/rounds/current/submit player Bearer token, body {memeId}
POST   /api/v1/matches/:code/rounds/current/vote   player Bearer token, body {submissionId}
POST   /api/v1/matches/:code/rounds/current/leader-pick current leader Bearer token, body {submissionIds: []}
POST   /api/v1/matches/:code/rounds/current/skip   host Bearer token
POST   /api/v1/matches/:code/leave                 player Bearer token; host transfers if needed
POST   /api/v1/matches/:code/players/:id/kick      host Bearer token
GET    /api/v1/tags?appliesTo=meme&filterable=all  public (CreateMatchPage uses ?appliesTo=meme)
GET    /api/v1/ws/match/:code                      first-frame player/table subscription; 25s server pings
GET    /static/placeholder/:color/:label           generated SVG placeholder
GET    /static/uploads/memes/*                     uploaded meme files
GET    /health

# Admin: browser login cookie or Bearer <ADMIN_TOKEN>
POST /api/admin/login
POST /api/admin/logout
GET/POST/PATCH/DELETE /api/admin/memes[/:id]
PATCH /api/admin/memes/bulk-tags
GET/POST/PATCH/DELETE /api/admin/situations[/:id]
GET/POST/PATCH/DELETE /api/admin/tags[/:id]   (PATCH updates label/flags)
```

Auth model: players have no account login. Create/join returns a public `playerId` plus a random 32-byte base64url `playerToken`; only the token is a credential, and only its SHA-256 hash is stored in PostgreSQL. REST actions send `Authorization: Bearer <playerToken>`. WebSocket credentials are sent only in the first subscribe frame, never in the URL. The server verifies match membership, active status, host permissions, and current-leader permissions. A stored active token may reconnect after start, while a new join is rejected once the roster is locked. Table mode is public read-only. The admin UI remains separate and uses the admin cookie/token flow above.

### Deploy

`deploy/README.md` has a step-by-step VPS deploy with systemd + nginx + Postgres-in-Docker. `deploy/nginx.conf.example` is the reverse-proxy snippet (TLS, WebSocket upgrade, static files). `backend/Dockerfile` and `frontend/Dockerfile` exist as an alternative container-based deploy.
