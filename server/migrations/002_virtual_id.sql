ALTER TABLE users ADD COLUMN IF NOT EXISTS virtual_id VARCHAR(24) UNIQUE;
ALTER TABLE users ADD COLUMN IF NOT EXISTS telegram_chat_id BIGINT;

CREATE TABLE IF NOT EXISTS registration_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    virtual_id VARCHAR(24) NOT NULL UNIQUE,
    telegram_chat_id BIGINT NOT NULL,
    verification_code_hash TEXT,
    display_name VARCHAR(64),
    password_hash TEXT,
    expires_at TIMESTAMPTZ NOT NULL,
    verified_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS registration_sessions_chat_idx
    ON registration_sessions(telegram_chat_id);
