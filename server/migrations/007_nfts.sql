CREATE TABLE IF NOT EXISTS nfts (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 creator_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 name VARCHAR(100) NOT NULL,
 description VARCHAR(1000) NOT NULL DEFAULT '',
 image_url TEXT NOT NULL,
 metadata_uri TEXT NOT NULL DEFAULT '',
 chain VARCHAR(32) NOT NULL DEFAULT 'polygon',
 contract_address VARCHAR(128) NOT NULL DEFAULT '',
 token_id VARCHAR(128) NOT NULL DEFAULT '',
 tx_hash VARCHAR(128) NOT NULL DEFAULT '',
 status VARCHAR(20) NOT NULL DEFAULT 'draft' CHECK(status IN ('draft','pending_mint','minted','imported')),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS nfts_owner_created_idx ON nfts(owner_id,created_at DESC);
CREATE INDEX IF NOT EXISTS nfts_status_idx ON nfts(status);
