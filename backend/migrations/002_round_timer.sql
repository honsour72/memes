-- Additive migration: production games and their results are preserved.
ALTER TABLE matches
    ADD COLUMN round_time_limit_seconds INTEGER NOT NULL DEFAULT 60
    CHECK (round_time_limit_seconds = 0 OR round_time_limit_seconds BETWEEN 15 AND 600);
