CREATE TABLE IF NOT EXISTS device_tokens (
 id BIGSERIAL PRIMARY KEY, user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 token TEXT NOT NULL UNIQUE, platform TEXT NOT NULL DEFAULT 'android',
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS device_tokens_user_idx ON device_tokens(user_id);
CREATE TABLE IF NOT EXISTS chat_read_state (
 user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 chat_id UUID NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
 last_read_at TIMESTAMPTZ NOT NULL DEFAULT now(), PRIMARY KEY(user_id,chat_id)
);
