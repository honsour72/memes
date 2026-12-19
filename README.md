# Meme Game

A private meme-based party game for up to 10 players. One player creates a
match, shares a link or QR code, everyone joins from their own device, and the
game runs in real time over WebSockets. The read-only **shared table** works on
a TV, laptop, tablet or another phone and never occupies a player slot. The
same table is also available inside every player's game screen.

- **Backend**: Go (`net/http` + `gorilla/websocket`), PostgreSQL
- **Frontend**: React + TypeScript (Vite)
- **Realtime**: WebSocket per match with personalized state per connected player
- **Admin UI** for uploading memes/situations and managing tags

---

## Quick start with Docker Compose

The production-like local path needs Docker Compose 2.24.4 or newer:

```bash
cp .env.example .env
docker compose up -d --build --wait
curl --fail http://127.0.0.1:8081/health
```

Open `http://127.0.0.1:8081`. The backend applies the baseline and any pending
additive migrations from `backend/migrations/` on startup. PostgreSQL and the backend stay
on loopback; browsers use the frontend nginx as a same-origin proxy.

For phones on the same Wi-Fi, replace `192.168.1.42` with the computer's real
LAN address in `.env`:

```dotenv
FRONTEND_BIND=0.0.0.0
VITE_PUBLIC_ORIGIN=http://192.168.1.42:8081
ALLOWED_ORIGINS=http://192.168.1.42:8081
```

Rebuild the frontend because `VITE_PUBLIC_ORIGIN` is compiled into it, then
open `http://192.168.1.42:8081` on every device:

```bash
docker compose up -d --build --wait
```

Do not commit a real LAN address or `.env`. When the check is over, stop the
stack or restore `FRONTEND_BIND=127.0.0.1`.

Automated multiplayer coverage uses an isolated PostgreSQL database and five
independent browser contexts:

```bash
npm --prefix frontend run test:e2e
```

When Docker is unavailable, the runner falls back to local PostgreSQL, Go and
Vite processes in a temporary directory and removes them on exit.

### Manual development without the full stack

You need Go 1.25+, Node 20+ and PostgreSQL. Run the backend from `backend/`
because it loads `backend/.env`, and run Vite from `frontend/`:

```bash
docker compose up -d db

cd backend
cp .env.example .env
go run ./cmd/server

cd ../frontend
cp .env.example .env
npm install
npm run dev
```

For Vite over Wi-Fi, set `VITE_HOST_IP` and `VITE_PUBLIC_ORIGIN` in
`frontend/.env`, and add the exact `http://LAN-IP:5173` origin to backend
`ALLOWED_ORIGINS`.

**Already have Postgres locally?** Skip `docker compose` and run migrations
yourself:

```bash
createdb -U postgres memes
psql -d memes -f backend/migrations/001_init.sql
```

---

## Local testing walkthrough

A multiplayer game can't be sanity-checked from one window. Here's the
minimum setup to verify a build end-to-end before pushing.

**Device count:**
- **2 minimum** — one organizer and one player are enough for a real round.
- **3 for the shared-screen case** — open `/match/<code>/table` on a TV,
  laptop, tablet or another phone. It remains optional and takes no player slot.
- Remote and hybrid games use the same shared table; every player can switch
  between their private hand and that table without a dedicated TV.

**Setup (once):**
1. All devices on the same Wi-Fi.
2. Find your computer's LAN IP in System Settings → Network on macOS, with
   `ip route get 1` on Linux, or `ipconfig` on Windows.
3. Use the Compose LAN values above and open `http://<LAN-IP>:8081/` on phones.
4. Keep the backend port private; the frontend nginx proxies HTTP and WebSocket traffic.

**Smoke-test script (≈ 3 minutes):**
1. **Create** — On the first device, choose "Создать игру", enter the organizer
   name, set the actual player count and use the five-situation minimum for a short game.
2. **Invite** — Copy the invite link from the lobby or show its QR. Scan it on
   the phone. The phone should land on `/match/<code>` (name input), not on a
   "match not found" page. If the link contains `localhost`, verify
   `VITE_PUBLIC_ORIGIN` and rebuild the frontend.
3. **Join** — On phone, enter "Phone" and join. Both names should appear in the lobby on both devices within 1 second (WebSocket).
4. **Optional table view** — Open `http://<LAN-IP>:8081/match/<code>/table`
   on any extra screen. The lobby shows a join QR; the table must not appear in the player list.
5. **Start** — The organizer starts only after the configured roster is full.
   The rotating leader waits on the table; every other player starts on a private hand.
6. **Round 1** — After a player submits, their named meme appears immediately
   and their screen switches to "Общий стол". They may reopen "Моя рука" to
   inspect the remaining five cards, but cannot change the submitted meme.
   Decision controls appear only after every eligible player submits. The
   leader chooses in `leader_only`; in `vote_only`, non-leaders vote and cannot
   vote for their own submission.
7. **Round 2** — Verify the leader rotated. Repeat.
8. **Finish** — After the configured limit, all clients show final standings,
   named history for every round, skipped-round markers and a public "Новая игра" link.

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
- [ ] Postgres has enough content: for `P` players, hand size `H`, and `R`
      rounds, the selected pool needs at least `P × H + (P − 1) × (R − 1)`
      active memes. Verify:
      `SELECT count(*) FROM memes WHERE is_active;`
- [ ] At least `situation_limit + 5` active situations for the planned game
      length. Verify: `SELECT count(*) FROM situations WHERE is_active;`

### B. Upload memes (via /admin)
- [ ] Open `https://memes.example.com/admin`, sign in with admin login/password.
- [ ] In the **Tags** tab, create the tags you want (e.g. `ru`, `dark`, `office`). Mark a couple as `safe-default` so casual matches still get content.
- [ ] For drafts choose hidden when uploading memes. Tag the content and activate
      only the reviewed rows.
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
      LobbyPage, PlayPage, TableViewPage, ResultsPage,
      AdminPage
    ui/components/
      InviteLink (QR-code), MemeCarousel, SharedTable, GameDrawer,
      ConnectionIndicator, GameResults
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
| `TRUST_PROXY_HEADERS` | Trust proxy-set client IP/scheme; enable only behind the bundled/hardened nginx | `false` |
| `ALLOWED_ORIGINS` | Comma-separated exact extra browser origins for Vite/LAN | *(empty)* |
| `DISABLE_AUTO_MIGRATE` | Set to `true` to skip applying embedded migrations on startup (recovery only) | *(empty)* |

### Frontend `frontend/.env`

| Variable | Description | Default |
|----------|-------------|---------|
| `VITE_API_BASE` | Full API URL (highest priority) | *(empty)* |
| `VITE_HOST_IP` | LAN IP for dev on phone-WiFi | *(empty)* |
| `VITE_API_PORT` | API port paired with `VITE_HOST_IP` | *(empty)* |
| `VITE_PUBLIC_ORIGIN` | Exact frontend origin embedded into invite links and QR codes | *(empty)* |

Resolution order in the browser: `VITE_API_BASE` → `VITE_HOST_IP:VITE_API_PORT`
→ same hostname with backend port `8080` when running the Vite dev server on
`:5173` → `window.location.origin` for Docker/prod nginx proxying →
`http://localhost:8080`.

---

## Admin UI

Navigate to `/admin` in your browser and sign in with `ADMIN_USERNAME` /
`ADMIN_PASSWORD`. The browser receives an HttpOnly session cookie. `ADMIN_TOKEN`
is still accepted as a bearer token for trusted scripts and future bot callbacks.

[Admin specification](docs/admin-2026-12-20.md) (Russian). Filters and pagination
use the query string so links work after sign-in and on reload.

- **Overview** (`/admin`) — game totals, active content and moderation queue.
- **Games** (`/admin/games`) — completed games over 7 days, 30 days or all
  time (default), live lobbies and ongoing matches, results by code, top memes
  by wins and situations by frequency or average rating (at least 3 ratings).
- **Memes** (`/admin/memes`) — opens active memes. Hide and reactivate
  without losing history. File, batch and HTTPS uploads default to active
  in this UI. Choose hidden when uploading drafts. Scripts omitting
  `isActive` still create hidden entries.
- **Situations** (`/admin/situations`) — edit text and tags, bulk import TXT,
  activate or hide. New situations default to active in the admin UI.
  The selected status and tags apply to every non-empty line.
- **Tags** (`/admin/tags`) — create, archive/restore, and hide tags from the public game setup picker.
  The tag namespace is shared between memes and situations.
  Three flags drive behaviour beyond admin browsing:
  - `is_filterable` — tag appears in the public CreateMatch picker. Internal
    grouping tags (`doge`, `spongebob`, `ru`/`en`) should keep this off.
  - `is_safe_default` — tag is pre-selected when a player creates a match
    without touching the tag list. NSFW/edgy tags must be off.
  - `requires_explicit_selection` — content carrying this tag is excluded
    unless the player explicitly selected that tag. If content carries several
    such tags, every one must be selected. Examples: `cnb-tech`, `nsfw`.
    Explicit-only and safe-default tags must remain visible in the public picker.
  The `appliesTo` field (`meme`/`situation`/`both`) just hides irrelevant
  chips in the per-entity admin views.
- **Suggestions** (`/admin/suggestions`) — public meme and situation suggestions queued from `/suggest`, with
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

Click a meme, situation or tag card or table row to edit it. Only completed
games open results. Checkboxes and action buttons work independently.
Admin API clients that omit `isActive` create hidden memes and situations.
Hidden content stays out of the game pool.

The trusted `scripts/import-pictures.sh` workflow is the exception for a
pre-reviewed collection: after Admin API validation it activates every newly
created record. It never reactivates an existing record that an administrator
has archived.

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
| `GET` | `/api/v1/admin/games` | Admin statistics and paged games. Filters `period=7/30/all`, `q`, `status`, `limit`, `offset` |
| `POST` | `/api/v1/admin/login` | Browser login |
| `POST` | `/api/v1/admin/logout` | Clear browser session |
| `GET`/`POST`/`PATCH`/`DELETE` | `/api/v1/admin/memes[/:id]` | List, create, edit tags and visibility. Legacy DELETE only hides |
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
- **Rate limiting is single-node and in memory.** It protects room discovery,
  create/join and suggestions on one server; a future multi-instance deploy
  will need a shared limiter.
