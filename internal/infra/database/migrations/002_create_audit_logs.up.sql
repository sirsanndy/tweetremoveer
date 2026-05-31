-- uuid-ossp is needed for uuid_generate_v4() default.
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

CREATE TABLE IF NOT EXISTS audit_logs (
    id            UUID        PRIMARY KEY DEFAULT uuid_generate_v4(),
    tweet_id      TEXT        NOT NULL,
    created_date  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    action        TEXT        NOT NULL,
    error_code    TEXT,
    error_message TEXT
);

-- Index on tweet_id to look up audit history for a specific tweet.
CREATE INDEX IF NOT EXISTS idx_audit_logs_tweet_id     ON audit_logs (tweet_id);

-- Index on created_date for time-range audit queries.
CREATE INDEX IF NOT EXISTS idx_audit_logs_created_date ON audit_logs (created_date);
