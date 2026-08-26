# Player Session Authentication Design

**Date:** 2026-08-26

**Status:** Approved in chat on 2026-08-26

## Goal

Replace the public `playerId` credential with an unguessable per-player session token and give the match creator a stable host role. Knowing an invite code must be sufficient only to read public match state and join as a new player; it must not allow a caller to impersonate an existing player, read another hand, or perform privileged match actions.

## Scope

This design covers:

- atomic creation of a match and its host player;
- issuance, storage, and verification of player session tokens;
- authorization of REST match actions;
- authenticated personalized state over REST and WebSocket;
- public read-only table-view subscriptions;
- automatic host transfer when the host leaves;
- browser persistence of a per-match player session;
- replacement of the current `playerId` query parameter and `X-Player-ID` header.

The following decisions remain separate: joining after a match has started, self-voting and submission anonymity, content deletion policy, external-image policy, visual redesign, and production topology.

## Terminology

- **Player ID:** public UUID used in state DTOs, scoreboards, submissions, and target-player routes. It is never accepted as proof of identity.
- **Player token:** 32 cryptographically random bytes encoded as unpadded base64url. The raw token is returned only when the player session is created.
- **Token hash:** SHA-256 digest of the raw player token stored in PostgreSQL. Logs, events, and API errors must never contain the raw token.
- **Host:** the player referenced by `matches.host_player_id`. The host manages the room; the rotating round leader still controls winner selection.
- **Table client:** an unauthenticated, read-only WebSocket subscriber that never receives a player hand.

## Data Model

The pre-release schema remains a single baseline migration, `backend/migrations/001_init.sql`.

`matches` gains:

```sql
host_player_id UUID
```

`players` gains:

```sql
session_token_hash BYTEA NOT NULL UNIQUE
```

Because `players.match_id` references `matches.id`, the `matches.host_player_id` foreign key is added after the `players` table is created:

```sql
ALTER TABLE matches
    ADD CONSTRAINT fk_matches_host_player
    FOREIGN KEY (host_player_id) REFERENCES players(id) ON DELETE SET NULL;
```

The store must not expose a method that accepts a raw token and interpolates it into SQL. It hashes the decoded token in Go and performs an equality lookup by `session_token_hash`.

## Match Creation

`POST /api/v1/matches` requires `displayName` in addition to match settings. The backend performs one database transaction:

1. generate the invite code;
2. generate the host player token and its hash;
3. insert the match with `host_player_id = NULL`;
4. insert the host player with `join_order = 1`;
5. update `matches.host_player_id` with the new player ID;
6. commit;
7. return the raw token once.

The response is:

```json
{
  "match": { "code": "ABC12345" },
  "player": { "id": "player-uuid", "displayName": "Alice" },
  "playerToken": "base64url-token"
}
```

The creator counts toward `maxPlayers`. After creation, the frontend stores the session and opens the lobby. The invite URL is still available in the lobby and table view.

## Joining

`POST /api/v1/matches/:code/join` remains public. On a successful new join, the backend generates a token, stores only its hash, and returns `match`, `player`, and `playerToken` using the same response shape as match creation.

Capacity checks and the insert must eventually be made atomic in the transactionality package. Whether a new player may join after the match starts is deliberately not decided by this authentication design.

## HTTP Authentication

Authenticated requests use:

```http
Authorization: Bearer <playerToken>
```

An authentication helper:

1. requires one syntactically valid Bearer value;
2. base64url-decodes it and requires exactly 32 bytes;
3. hashes it with SHA-256;
4. finds the player by hash;
5. verifies that the player belongs to the match resolved from the route code;
6. verifies that the player is active for gameplay actions;
7. attaches the verified player to request context.

Missing or invalid credentials return `401`. A valid player session from another match or a player without the required role returns `403`. Tokens are compared using the fixed-length hash stored by PostgreSQL.

Public `GET /api/v1/matches/:code` returns public match state without `myHand`. The same request with a valid Bearer token returns state personalized for the authenticated player. The `playerId` query parameter is removed and ignored rather than retained as a compatibility fallback.

## Authorization Matrix

| Operation | Required identity | Additional rule |
|---|---|---|
| Create match | Public | Creates and authenticates the host |
| Join match | Public | Creates a distinct player session |
| Read public state/history | Public | Never returns `myHand` |
| Read personalized state | Active player token | Player must belong to route match |
| Start match | Active host token | At least the configured number of players |
| Kick player | Active host token | Host cannot kick self; self uses leave |
| Skip round wait | Active host token | Applies to the current round only |
| Submit meme | Active player token | Caller is derived from token and is not round leader |
| Vote | Active player token | Caller is derived from token and is eligible to vote |
| Leader pick | Active player token | Caller is current round leader |
| Rate situation | Active player token | Situation and player must belong to the route match context |
| Leave | Active player token | Deactivates the authenticated caller only |

Target player IDs and submission IDs remain request data, but the acting player ID always comes from authenticated context.

## Host Transfer

The host role does not rotate with the round leader. When the active host leaves, the same transaction that deactivates the player selects the lowest-`join_order` active player and stores that player in `matches.host_player_id`.

If no active player remains, `host_player_id` becomes `NULL`. Existing match-completion behavior determines whether the match becomes completed or abandoned. A player cannot transfer host rights explicitly in MVP1.

## WebSocket Protocol

The WebSocket URL no longer contains `playerId` or a token:

```text
/api/v1/ws/match/:code
```

Before upgrade, the server verifies that the match exists. After upgrade, the client must send one JSON subscribe frame within five seconds and before being added to the hub.

Authenticated player subscription:

```json
{"type":"subscribe","mode":"player","token":"base64url-token"}
```

Public table subscription:

```json
{"type":"subscribe","mode":"table"}
```

The first frame is limited to 4 KiB. A malformed frame, invalid token, cross-match token, extra authentication frame, or timeout closes the connection with a policy-violation close code. A table client is stored in the hub with no player identity and receives only public state. A player client is stored with the server-verified player ID and receives personalized state.

Tokens must not be included in structured logs, close reasons, metrics labels, or error payloads.

## Frontend Session Storage

The frontend stores sessions under a new key, `meme-game-sessions`, as a map by normalized match code:

```ts
type StoredPlayerSession = {
  playerId: string;
  token: string;
};
```

`localStorage` is preferred so a browser restart can restore the player. `sessionStorage` remains the fallback when local storage is unavailable. Existing `meme-game-player` values are not treated as authenticated sessions and are removed during migration of local state.

The API client accepts a `StoredPlayerSession` or token for authenticated calls. UI code may use `playerId` for presentation, but the server derives the acting player from the Bearer token.

On WebSocket open, a player client sends the subscribe frame before accepting state. Table view sends the table subscribe frame. Reconnects reuse the stored token.

## Error and Recovery Behavior

- A `401` response clears the stored session for that match and returns the browser to the join page.
- A `403` role error keeps the player session but displays the server error.
- Failed match creation must leave neither a match nor a host player in the database.
- Failed joins must not return a token and must not broadcast state.
- Disconnecting a WebSocket never deactivates the player; explicit leave controls activity.
- Token rotation and multi-device sharing of one player session are out of scope for MVP1.

## Security Properties

After implementation:

- public player UUIDs cannot authorize actions;
- a token for one match cannot read or mutate another match;
- invite-code knowledge cannot reveal a hand;
- host-only actions are independent of rotating leader status;
- tokens do not appear in URLs or application logs;
- table view remains public and read-only;
- database storage does not contain reusable raw player tokens.

Storing the raw token in browser local storage leaves XSS as a credential-theft risk. MVP1 accepts this limited risk for a no-account party game; CSP, locally controlled image storage, and removal of browser bearer admin tokens are required before production deployment.

## Testing Strategy

Backend tests must cover:

- token generation produces valid, distinct 32-byte values;
- only the hash is stored and lookup authenticates the correct player;
- create-match rolls back if host creation fails;
- missing, malformed, unknown, inactive, and cross-match tokens are rejected;
- public state never includes `myHand`;
- authenticated state includes only the caller's hand;
- every mutation ignores spoofed public player IDs and uses authenticated context;
- host-only actions reject non-host players;
- leader-pick accepts the current leader even when that player is not host;
- host transfer selects the earliest active player;
- WS player and table subscribe modes receive the correct state;
- WS invalid-token, timeout, oversized-frame, and cross-match cases close without hub subscription.

Frontend tests must cover:

- create and join responses persist `{playerId, token}`;
- authenticated fetches use `Authorization: Bearer` and never `X-Player-ID`;
- personalized state no longer sends `playerId` in the URL;
- WS sends the appropriate subscribe frame on every connection and reconnect;
- a `401` clears only the affected match session;
- table view never reads or sends a player token;
- stale requests and subscriptions are cancelled when code or session changes.

An API-level multiplayer test will later exercise creator plus several joiners against a fresh PostgreSQL database. This authentication package supplies the secure sessions that test will use.

## Migration and Compatibility

The project is unreleased, so the implementation edits `001_init.sql` directly and intentionally breaks the insecure API contract. No compatibility route, `X-Player-ID` fallback, or data backfill is added.

The current local database will not pick up an edited applied migration. Verification must use a newly created test database. Destruction of the user's existing local database requires separate explicit approval.
