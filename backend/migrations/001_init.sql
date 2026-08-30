-- Full schema for the meme-game application.
--
-- This migration creates the schema and the system-level explicit tag
-- taxonomy. Memes and situations are managed through the admin panel.

CREATE TYPE match_status AS ENUM ('waiting_for_players', 'in_progress', 'completed', 'abandoned');
CREATE TYPE winner_selection_mode AS ENUM ('leader_only', 'vote_only');
CREATE TYPE tag_applies_to AS ENUM ('meme', 'situation', 'both');
CREATE TYPE round_status AS ENUM ('waiting_for_leader', 'waiting_for_submissions', 'waiting_for_decision', 'completed');
CREATE TYPE suggestion_status AS ENUM ('pending', 'approved', 'rejected');
CREATE TYPE suggestion_kind AS ENUM ('meme', 'situation');
CREATE TYPE situation_tag_mode AS ENUM ('only_selected', 'selected_plus_all', 'any');

CREATE TABLE users (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email           TEXT UNIQUE,
    password_hash   TEXT,
    display_name    TEXT NOT NULL,
    oauth_provider  TEXT,
    oauth_subject   TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX idx_users_oauth ON users(oauth_provider, oauth_subject)
WHERE oauth_provider IS NOT NULL;

CREATE TABLE tags (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug             TEXT NOT NULL UNIQUE,
    label            TEXT NOT NULL,
    applies_to       tag_applies_to NOT NULL DEFAULT 'both',
    is_filterable    BOOLEAN NOT NULL DEFAULT TRUE,
    is_safe_default  BOOLEAN NOT NULL DEFAULT FALSE,
    requires_explicit_selection BOOLEAN NOT NULL DEFAULT FALSE,
    is_active        BOOLEAN NOT NULL DEFAULT TRUE,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (NOT (is_safe_default AND requires_explicit_selection)),
    CHECK (is_filterable OR NOT (is_safe_default OR requires_explicit_selection))
);

INSERT INTO tags (
    slug,
    label,
    applies_to,
    is_filterable,
    is_safe_default,
    requires_explicit_selection
) VALUES
    ('cnb-tech', 'CNB Tech', 'both', TRUE, FALSE, TRUE),
    ('nsfw', 'NSFW', 'both', TRUE, FALSE, TRUE);

CREATE TABLE memes (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title       TEXT,
    image_url   TEXT NOT NULL,
    image_sha256 TEXT UNIQUE,
    language    TEXT,
    is_active   BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE situations (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    text        TEXT NOT NULL,
    language    TEXT,
    is_active   BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE meme_tags (
    meme_id  UUID NOT NULL REFERENCES memes(id) ON DELETE CASCADE,
    tag_id   UUID NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    PRIMARY KEY (meme_id, tag_id)
);

CREATE INDEX idx_meme_tags_tag ON meme_tags(tag_id);

CREATE TABLE situation_tags (
    situation_id  UUID NOT NULL REFERENCES situations(id) ON DELETE CASCADE,
    tag_id        UUID NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    PRIMARY KEY (situation_id, tag_id)
);

CREATE INDEX idx_situation_tags_tag ON situation_tags(tag_id);

CREATE TABLE matches (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code                 TEXT NOT NULL UNIQUE,
    creator_user_id      UUID REFERENCES users(id) ON DELETE SET NULL,
    status               match_status NOT NULL DEFAULT 'waiting_for_players',
    game_started_at      TIMESTAMPTZ,
    host_player_id       UUID,
    max_players          INT NOT NULL,
    card_hand_size       INT NOT NULL DEFAULT 6,
    situation_limit      INT,
    time_limit_seconds   INT,
    winner_mode          winner_selection_mode NOT NULL DEFAULT 'leader_only',
    allowed_tag_ids      UUID[] NOT NULL DEFAULT '{}',
    meme_tag_ids         UUID[] NOT NULL DEFAULT '{}',
    situation_tag_ids    UUID[] NOT NULL DEFAULT '{}',
    situation_tag_mode   situation_tag_mode NOT NULL DEFAULT 'only_selected',
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE players (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    match_id               UUID NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    user_id                UUID REFERENCES users(id) ON DELETE SET NULL,
    display_name           TEXT NOT NULL,
    session_token_hash     BYTEA NOT NULL UNIQUE,
    join_order             INT NOT NULL,
    is_active              BOOLEAN NOT NULL DEFAULT TRUE,
    score                  INT NOT NULL DEFAULT 0,
    current_hand_meme_ids  UUID[] NOT NULL DEFAULT '{}',
    created_at             TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX idx_players_match_join_order ON players(match_id, join_order);

ALTER TABLE matches
    ADD CONSTRAINT fk_matches_host_player
    FOREIGN KEY (host_player_id) REFERENCES players(id) ON DELETE SET NULL;

CREATE TABLE rounds (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    match_id              UUID NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    round_index           INT NOT NULL,
    leader_player_id      UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    situation_id          UUID NOT NULL REFERENCES situations(id) ON DELETE RESTRICT,
    status                round_status NOT NULL DEFAULT 'waiting_for_leader',
    started_at            TIMESTAMPTZ,
    ended_at              TIMESTAMPTZ,
    winner_mode_override  winner_selection_mode,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX idx_rounds_match_index ON rounds(match_id, round_index);

CREATE TABLE round_submissions (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    round_id      UUID NOT NULL REFERENCES rounds(id) ON DELETE CASCADE,
    player_id     UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    meme_id       UUID NOT NULL REFERENCES memes(id) ON DELETE RESTRICT,
    submitted_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (round_id, player_id)
);

CREATE TABLE round_votes (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    round_id          UUID NOT NULL REFERENCES rounds(id) ON DELETE CASCADE,
    voter_player_id   UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    submission_id     UUID NOT NULL REFERENCES round_submissions(id) ON DELETE CASCADE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (round_id, voter_player_id)
);

CREATE TABLE round_winners (
    round_id    UUID NOT NULL REFERENCES rounds(id) ON DELETE CASCADE,
    player_id   UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (round_id, player_id)
);

CREATE TABLE favorites_memes (
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    meme_id     UUID NOT NULL REFERENCES memes(id) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, meme_id)
);

CREATE TABLE favorites_situations (
    user_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    situation_id  UUID NOT NULL REFERENCES situations(id) ON DELETE CASCADE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, situation_id)
);

CREATE TABLE suggestions (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    kind               suggestion_kind NOT NULL DEFAULT 'meme',
    title              TEXT,
    image_url          TEXT,
    text               TEXT,
    language           TEXT,
    notes              TEXT,
    tag_ids            UUID[] NOT NULL DEFAULT '{}',
    submitter_ip_hash  TEXT NOT NULL,
    status             suggestion_status NOT NULL DEFAULT 'pending',
    meme_id            UUID REFERENCES memes(id) ON DELETE SET NULL,
    situation_id       UUID REFERENCES situations(id) ON DELETE SET NULL,
    moderation_note    TEXT,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    reviewed_at        TIMESTAMPTZ,
    CHECK (
        (kind = 'meme' AND title IS NOT NULL AND image_url IS NOT NULL)
        OR
        (kind = 'situation' AND text IS NOT NULL)
    )
);

CREATE INDEX idx_suggestions_status_created ON suggestions(status, created_at DESC);
CREATE INDEX idx_suggestions_kind_status_created ON suggestions(kind, status, created_at DESC);

CREATE TABLE situation_ratings (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    situation_id  UUID NOT NULL REFERENCES situations(id) ON DELETE CASCADE,
    match_id      UUID NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    player_id     UUID REFERENCES players(id) ON DELETE SET NULL,
    rating        INT NOT NULL CHECK (rating BETWEEN 1 AND 5),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (situation_id, match_id, player_id)
);

CREATE INDEX idx_situation_ratings_situation ON situation_ratings(situation_id);

CREATE TABLE game_events (
    id          BIGSERIAL PRIMARY KEY,
    match_id    UUID REFERENCES matches(id) ON DELETE CASCADE,
    round_id    UUID REFERENCES rounds(id) ON DELETE CASCADE,
    player_id   UUID REFERENCES players(id) ON DELETE CASCADE,
    event_type  TEXT NOT NULL,
    payload     JSONB,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
