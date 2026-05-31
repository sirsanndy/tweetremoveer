-- Enable trigram extension for efficient substring search on tweet_text.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE IF NOT EXISTS tweets (
    tweet_id      TEXT        PRIMARY KEY,
    tweet_text    TEXT        NOT NULL,
    create_date   TIMESTAMPTZ NOT NULL,
    deleted_flag  BOOLEAN     NOT NULL DEFAULT FALSE,
    lang          TEXT,
    fav_count     INT         NOT NULL DEFAULT 0,
    retweet_count INT         NOT NULL DEFAULT 0
);

-- Index on create_date for date and year-range queries.
CREATE INDEX IF NOT EXISTS idx_tweets_create_date  ON tweets (create_date);

-- Index on deleted_flag to speed up the "WHERE deleted_flag = false" filter.
CREATE INDEX IF NOT EXISTS idx_tweets_deleted_flag ON tweets (deleted_flag);

-- GIN trigram index on tweet_text for fast ILIKE substring search.
CREATE INDEX IF NOT EXISTS idx_tweets_text_trgm
    ON tweets USING GIN (tweet_text gin_trgm_ops);
