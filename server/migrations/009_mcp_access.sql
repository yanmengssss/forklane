CREATE TABLE IF NOT EXISTS fl_mcp_credentials (
 id text PRIMARY KEY,
 owner_id text NOT NULL,
 name text NOT NULL,
 token_hash text NOT NULL UNIQUE,
 created_at timestamptz NOT NULL,
 expires_at timestamptz NOT NULL,
 revoked_at timestamptz
);
CREATE INDEX IF NOT EXISTS fl_mcp_credentials_owner ON fl_mcp_credentials(owner_id,created_at DESC);
