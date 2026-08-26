# Meme Game

A private meme-based party game for up to ~10 players. One player creates a
match, shares a link (or QR code on the TV), everyone joins from their phone,
and the game runs in real time over WebSockets. A dedicated **table view** is
designed for a TV or monitor and shows the current situation, submitted memes,
and scores without taking up a player slot.

- **Backend**: Go (`net/http` + `gorilla/websocket`), PostgreSQL
- **Frontend**: React + TypeScript (Vite)
- **Realtime**: WebSocket per match with personalized state per connected player
- **Admin UI** for uploading memes/situations and managing tags

---

## Quick start (local, with Docker)

You need: Docker, Go 1.21+, Node 18+.

```bash
# 1. Start Postgres
docker compose up -d db

# 2. Backend (applies migrations on startup, then listens on :8080)
cd backend
cp .env.example .env          # credentials match docker-compose defaults
go run ./cmd/server

# 3. Frontend (in another terminal)
cd frontend
cp .env.example .env          # optional; edit VITE_HOST_IP for phone-on-WiFi
npm install
npm run dev                   # open http://localhost:5173
```

**Playing with phones on the same WiFi**: set `VITE_HOST_IP` in
`frontend/.env` to your laptop's LAN IP (e.g. `192.168.1.100`), then open
`http://<LAN-IP>:5173` on the phones. The backend already binds
`0.0.0.0:8080` by default.

**Already have Postgres locally?** Skip `docker compose` and run migrations
yourself:

```bash
createdb -U postgres memes
psql -d memes -f backend/migrations/001_init.sql
```

For a full containerized smoke test, run:

```bash
docker compose up -d --build
```

That starts `db`, `backend`, and `frontend` together. The frontend is then on
`http://127.0.0.1:8081`, backend on `http://127.0.0.1:8080`.

---

## Local testing walkthrough

A multiplayer game can't be sanity-checked from one window. Here's the
minimum setup to verify a build end-to-end before pushing.

**Device count:**
- **2 minimum** — laptop (browser 1 = creator) + phone or second laptop (browser 2 = joiner). Enough to play a real round.
- **3 to cover everything** — add a third device (TV / second monitor / iPad) on `/match/<code>/table` to confirm the read-only table view works without taking a player slot.

**Setup (once):**
1. All devices on the same Wi-Fi.
2. Find your laptop's LAN IP: `ip route get 1 | awk '{print $7; exit}'` (Linux) or System Settings → Network on macOS.
3. In `frontend/.env` set `VITE_HOST_IP=<that IP>` (e.g. `192.168.1.42`). Save and restart `npm run dev`.
4. On the phone, open `http://<that IP>:5173/`. Bookmark it — you'll need it again.
5. Backend should be running on `:8080` and bind `0.0.0.0` (default in `.env.example`).

**Smoke-test script (≈ 3 minutes):**
1. **Create** — On laptop, `/` → "Create match", enter the organizer name "Laptop", choose 3 players, "By situations" = 3 (short game), `leader_only`, and create. The creator is already the host player and lands in the lobby.
2. **Invite** — Copy the invite link from the lobby or show its QR. Scan it on the phone. The phone should land on `/match/<code>` (name input), not on a "match not found" page. If it shows the laptop hostname, your `VITE_HOST_IP` isn't picked up — restart Vite.
3. **Join** — On phone, enter "Phone" and join. Both names should appear in the lobby on both devices within 1 second (WebSocket).
4. **Optional table view** — On the third device (or another tab), open `http://<IP>:5173/match/<code>/table`. While the match is in the lobby, the table view shows a QR for joining. The QR disappears after start because the player roster is then locked. The table view itself should not appear in the player list.
5. **Start** — Click "Start game" on the laptop. Both phones see a hand of 6 cards; one is the leader (no card to play, just waits).
6. **Round 1** — Non-leader picks a meme → submit. The submission count goes up. Leader sees anonymous submissions and picks a winner; authors are revealed only after the round. In voting mode, a player cannot vote for their own meme. Score updates everywhere.
7. **Round 2** — Verify the leader rotated. Repeat.
8. **Round 3** — Final round. After leader pick, match auto-completes and all clients land on the results page with final scores.

**Things to watch:**
- The browser console (F12) on each device — should be silent except WS open/close lines.
- The "Reconnecting…" toast — if it flashes briefly, that's normal on reload; if it sticks, your phone lost Wi-Fi.
- Backend log (`go run` output) — should print one line per HTTP request and no panics.

---

## Demo-day checklist (6 players, live game)

Run this **the day before** the demo. Anything failing here will fail during
the real game under more pressure.

### A. Infrastructure
- [ ] Server is reachable over HTTPS (or at least HTTP on a domain the
      phones can resolve). Verify: `curl https://memes.example.com/health`
      returns `{"status":"ok","database":"ok"}`.
- [ ] `ADMIN_USERNAME`, `ADMIN_PASSWORD`, and `ADMIN_SESSION_SECRET` are set in
      the backend `.env`. Optionally set `ADMIN_TOKEN` for trusted scripts/bots.
- [ ] Postgres has enough content: at least `card_hand_size * (max_players - 1) + 20`
      active memes (so the deck doesn't run dry). Verify:
      `SELECT count(*) FROM memes WHERE is_active;`
- [ ] At least `situation_limit + 5` active situations for the planned game
      length. Verify: `SELECT count(*) FROM situations WHERE is_active;`

### B. Upload memes (via /admin)
- [ ] Open `https://memes.example.com/admin`, sign in with admin login/password.
- [ ] In the **Tags** tab, create the tags you want (e.g. `ru`, `dark`, `office`). Mark a couple as `safe-default` so casual matches still get content.
- [ ] Upload 30-50 memes covering your audience's taste, tagging each.
- [ ] Upload 25-30 situations, tagging each.
- [ ] **Spot check 3 random memes** by clicking them in the admin grid —
      the image should load in < 1 second.

### C. Full game dry-run (3 browsers on laptop)
- [ ] Window 1 (normal): `/` → Create match → 6 players, `leader_only` mode,
      3 situations (short game).
- [ ] Open the invite link in 2 incognito windows, join with different names.
- [ ] Open `/match/<code>/table` on the TV (or a 4th window).
- [ ] Start the game. Go through 3 full rounds:
  - Non-leader: pick a meme, submit.
  - Leader: pick the winner.
  - Verify the winner banner appears on both mobile UI and table view.
  - Verify the leader rotates.
- [ ] Game ends automatically → results page shows final scores.

### D. Connectivity stress
- [ ] Devtools → Network → Throttling = **Offline** for 10 seconds → back online.
      The mobile UI shows "Reconnecting…" and resumes cleanly when back online.
- [ ] Reload a phone mid-game → the same player reconnects with the same hand
      (the browser restores its player token from localStorage).
- [ ] Shut down the backend (`systemctl stop memes-backend`) and start it
      again while a game is in progress. After a reconnect (up to 16s
      backoff), state is restored from DB; players continue.

### E. Content safety for 6 real players
- [ ] Test both winner modes: `leader_only` and `vote_only`.
- [ ] Open on **your own phone** (not emulator) at 5G/4G, with screen off for
      30 seconds, then back on — the UI should still be responsive.
- [ ] QR code at `/match/<code>/table` actually scans from 1-2 meters away.

If all boxes are checked, you're good for demo day.

---

## Directory layout

```
backend/
  cmd/server/main.go           # entry point, graceful shutdown, DB pool
  internal/
    game/engine.go             # game rules: start, submit, vote, pick, advance
    httpapi/
      httpapi.go                # create/join, /health, CORS
      handlers_match.go         # gameplay routes + mux wiring
      state.go                  # MatchState DTO builder
      ws.go                     # WebSocket hub, ping/pong keep-alive
      admin.go                  # /api/v1/admin/* routes (cookie login + token fallback)
      placeholder.go            # generated SVG placeholders
    storage/storage.go          # Storage interface + LocalDisk implementation
    store/store.go              # all SQL lives here
  migrations/
    001_init.sql                  # schema + tag taxonomy
frontend/
  src/
    api/client.ts               # HTTP + WebSocket client, URL resolution
    api/admin.ts                # admin API wrappers
    hooks/useMatchState.ts      # REST + WS subscription hook
    ui/pages/
      HomePage, CreateMatchPage, JoinByCodePage, JoinMatchPage,
      LobbyPage, PlayPage, TableViewPage, ResultsPage, ProfilePage,
      AdminPage
    ui/components/
      InviteLink (QR-code), PlayerBadge, AFKWarningModal,
      ConnectionIndicator
deploy/
  backup.sh                     # on-demand pg_dump + uploads archive
  nginx.conf.example            # reverse-proxy sample (TLS, /api/v1, /static)
  README.md                     # step-by-step VPS deploy
docker-compose.yml              # full stack: db, backend, frontend, backup
```

---

## Environment variables

### Backend `backend/.env`

| Variable | Description | Default |
|----------|-------------|---------|
| `DATABASE_URL` | Full Postgres URL (overrides all `DB_*` if set) | *(empty)* |
| `DB_HOST` | Postgres host | `localhost` |
| `DB_PORT` | Postgres port | `5432` |
| `DB_NAME` | Database name | `memes` |
| `DB_USER` | Postgres user | *(empty)* |
| `DB_PASSWORD` | Postgres password | *(empty)* |
| `DB_SSLMODE` | `disable`, `require`, `verify-full` | `disable` |
| `HOST_IP` | Bind interface (0.0.0.0 for LAN, 127.0.0.1 behind nginx) | `0.0.0.0` |
| `HTTP_PORT` | HTTP port | `8080` |
| `ADMIN_USERNAME` | Browser admin login | *(empty)* |
| `ADMIN_PASSWORD` | Browser admin password | *(empty)* |
| `ADMIN_SESSION_SECRET` | Secret for signed HttpOnly admin session cookies | *(empty)* |
| `ADMIN_TOKEN` | Optional bearer token for trusted scripts/bot callbacks | *(empty)* |
| `TELEGRAM_BOT_TOKEN` | Optional bot token for suggestion notifications | *(empty)* |
| `TELEGRAM_CHAT_ID` | Optional chat id for suggestion notifications | *(empty)* |
| `STORAGE_DIR` | Directory for uploaded memes | `static/uploads/memes` |
| `DISABLE_AUTO_MIGRATE` | Set to `true` to skip applying embedded migrations on startup (recovery only) | *(empty)* |

### Frontend `frontend/.env`

| Variable | Description | Default |
|----------|-------------|---------|
| `VITE_API_BASE` | Full API URL (highest priority) | *(empty)* |
| `VITE_HOST_IP` | LAN IP for dev on phone-WiFi | *(empty)* |
| `VITE_API_PORT` | API port paired with `VITE_HOST_IP` | *(empty)* |

Resolution order in the browser: `VITE_API_BASE` → `VITE_HOST_IP:VITE_API_PORT`
→ same hostname with backend port `8080` when running the Vite dev server on
`:5173` → `window.location.origin` for Docker/prod nginx proxying →
`http://localhost:8080`.

---

## Admin UI

Navigate to `/admin` in your browser and sign in with `ADMIN_USERNAME` /
`ADMIN_PASSWORD`. The browser receives an HttpOnly session cookie. `ADMIN_TOKEN`
is still accepted as a bearer token for trusted scripts and future bot callbacks.

Three tabs:

- **Memes** — gallery grid, upload from file/URL, archive/restore, edit one
  meme's tags, or add/remove tags for several selected memes at once.
- **Situations** — row editor for text, language, active state and tags, plus
  adding new situations.
- **Tags** — create, archive/restore, and hide tags from the public game setup picker.
  The tag namespace is shared between memes and situations.
  Two flags drive behaviour beyond admin browsing:
  - `is_filterable` — tag appears in the public CreateMatch picker. Internal
    grouping tags (`doge`, `spongebob`, `ru`/`en`) should keep this off.
  - `is_safe_default` — tag is pre-selected when a player creates a match
    without touching the tag list. NSFW/edgy tags must be off.
  The `appliesTo` field (`meme`/`situation`/`both`) just hides irrelevant
  chips in the per-entity admin views.
- **Suggestions** — public meme suggestions queued from `/suggest`, with
  approve/reject actions. If `TELEGRAM_BOT_TOKEN` and `TELEGRAM_CHAT_ID`
  are set, new suggestions are also forwarded to Telegram.

### Image requirements for meme uploads

| Property | Value |
|---------|-------|
| Formats | JPEG, PNG, GIF, WebP |
| Max file size | 5 MB |
| Min dimensions | 100×100 px |
| Recommended aspect | 4:3 or square; hand view crops with `object-fit: cover` |
| Server-side resize/compress | None (kept simple) |

Anything outside these rules is rejected with a 400. Files are stored under
`STORAGE_DIR` with a random 32-hex name and `.<ext>`; the database stores the
public URL (`/static/uploads/memes/...`) only.

URL imports accept only public HTTPS destinations. The backend rejects
loopback, private, link-local, metadata and other non-public addresses on the
initial request and every redirect, then validates and stores the downloaded
image locally. External image URLs are never served directly to players.

---

## API reference

All endpoints return JSON.

### Public

| Method | Path | Purpose |
|--------|------|---------|
| `GET`  | `/health` | Liveness probe |
| `POST` | `/api/v1/matches` | `{displayName, maxPlayers, ...}` → `{match, player, playerToken}`; creator becomes host |
| `GET`  | `/api/v1/matches/:code` | Public `MatchState`, or personalized when sent with player Bearer token |
| `POST` | `/api/v1/matches/:code/join` | Lobby only: `{displayName}` → `{match, player, playerToken}` |
| `POST` | `/api/v1/matches/:code/start` | Host Bearer token; transitions to `in_progress` |
| `POST` | `/api/v1/matches/:code/rounds/current/submit` | Player Bearer token, body `{memeId}` |
| `POST` | `/api/v1/matches/:code/rounds/current/vote` | Player Bearer token, body `{submissionId}` |
| `POST` | `/api/v1/matches/:code/rounds/current/leader-pick` | Current leader Bearer token, body `{submissionIds[]}` |
| `POST` | `/api/v1/matches/:code/rounds/current/skip` | Host Bearer token |
| `POST` | `/api/v1/matches/:code/leave` | Player Bearer token; leaving host transfers to earliest active player |
| `POST` | `/api/v1/matches/:code/players/:playerId/kick` | Host Bearer token |
| `GET`  | `/api/v1/tags?appliesTo=meme&filterable=all` | Public tag list (CreateMatchPage uses `?appliesTo=meme` + default filterable-only) |
| `GET`  | `/api/v1/ws/match/:code` | WebSocket; first frame selects authenticated player or public table mode |
| `GET`  | `/static/placeholder/:color/:label` | Generated SVG image |
| `GET`  | `/static/uploads/memes/*` | Uploaded meme files |

### Admin

Browser flow: `POST /api/v1/admin/login` sets an HttpOnly session cookie.
Trusted scripts and bot callbacks may also use `Authorization: Bearer <ADMIN_TOKEN>`.

| Method | Path | Purpose |
|--------|------|---------|
| `POST` | `/api/v1/admin/login` | Browser login |
| `POST` | `/api/v1/admin/logout` | Clear browser session |
| `GET`/`POST`/`PATCH`/`DELETE` | `/api/v1/admin/memes[/:id]` | List / create / edit tags+active / soft-delete |
| `PATCH` | `/api/v1/admin/memes/bulk-tags` | Add/remove tags for multiple memes |
| `GET`/`POST`/`PATCH`/`DELETE` | `/api/v1/admin/situations[/:id]` | List / create / edit text+tags+active / soft-delete |
| `GET`/`POST`/`PATCH`/`DELETE` | `/api/v1/admin/tags[/:id]` | List / create / edit flags+active / soft-delete |

If neither browser credentials nor `ADMIN_TOKEN` are configured, every admin
route returns 404.

### Player authentication and roles

Players still have no account or password. Create/join returns a public player
UUID plus a random 32-byte base64url `playerToken`. The UUID is display/state
identity only and is never accepted as a credential. The browser stores the
session `{playerId, token}` per match in localStorage; the database stores only
the SHA-256 token hash.

Personalized REST requests and every state-changing player request use:

```http
Authorization: Bearer <playerToken>
```

The WebSocket URL contains no credential. Its first text frame must be one of:

```json
{"type":"subscribe","mode":"player","token":"<playerToken>"}
{"type":"subscribe","mode":"table"}
```

The server validates that the token belongs to an active player in that match
before exposing `myHand` or accepting an action. The host can start, kick, and
skip waiting; the rotating round leader chooses the winner. Table mode is
public and read-only. Never put player tokens in URLs or logs.

---

## Tests

```bash
# Backend
cd backend && go test ./...

# Frontend
cd frontend && npm test -- --run

# Frontend Playwright (optional, requires browsers installed)
cd frontend && npm run test:e2e
```

---

## Production deploy

See `deploy/README.md` for a step-by-step guide covering:
- one-command `docker compose` deploy/update path
- Postgres and uploads backups
- nginx reverse proxy with TLS and WebSocket upgrade
- Rolling updates

---

## Known limitations (and why we chose to ignore them)

- **Player tokens are device sessions, not user accounts.** They prevent UUID
  impersonation and enforce match/role boundaries, but localStorage tokens can
  still be stolen by an XSS bug. Keep the frontend CSP strict and do not add
  untrusted scripts.
- **No server-side image resize.** Upload requirements cover it; a CDN or
  imagemagick pipeline is trivial to add later if needed.
- **No S3 storage backend yet.** The `storage.Storage` interface is ready; a
  second implementation is a straightforward future PR.
- **No rate limiting.** A single-tenant party game doesn't need it; nginx in
  front can add basic limits if you're worried.
