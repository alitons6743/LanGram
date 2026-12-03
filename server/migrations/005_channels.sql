CREATE TABLE IF NOT EXISTS channels (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 name VARCHAR(80) NOT NULL,
 description VARCHAR(500) NOT NULL DEFAULT '',
 owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS channels_name_lower_idx ON channels(lower(name));
CREATE TABLE IF NOT EXISTS channel_members (
 channel_id UUID NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
 user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 role VARCHAR(16) NOT NULL DEFAULT 'subscriber' CHECK(role IN ('owner','admin','subscriber')),
 joined_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 PRIMARY KEY(channel_id,user_id)
);
CREATE INDEX IF NOT EXISTS channel_members_user_idx ON channel_members(user_id);
CREATE TABLE IF NOT EXISTS channel_posts (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 channel_id UUID NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
 author_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 body VARCHAR(4000) NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS channel_posts_recent_idx ON channel_posts(channel_id,created_at DESC);
