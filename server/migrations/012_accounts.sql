CREATE TABLE fl_accounts (
    user_id text PRIMARY KEY,
    email text NOT NULL UNIQUE CHECK (email = lower(btrim(email)) AND email <> ''),
    name text NOT NULL,
    password_hash text NOT NULL,
    password_version bigint NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE fl_sessions (
    token_hash bytea PRIMARY KEY,
    user_id text NOT NULL REFERENCES fl_accounts(user_id) ON DELETE CASCADE,
    password_version bigint NOT NULL,
    expires_at timestamptz NOT NULL
);
CREATE INDEX fl_sessions_expiry ON fl_sessions(expires_at);
CREATE INDEX fl_sessions_user ON fl_sessions(user_id);
