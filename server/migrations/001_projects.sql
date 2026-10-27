CREATE TABLE IF NOT EXISTS projects (
 id text PRIMARY KEY, owner_id text NOT NULL, title text NOT NULL, theme text NOT NULL DEFAULT '', style text NOT NULL DEFAULT '', mode text NOT NULL DEFAULT '',
 head_revision_id text NOT NULL, event_cursor bigint NOT NULL DEFAULT 0, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(), deleted_at timestamptz
);
CREATE INDEX IF NOT EXISTS projects_owner ON projects(owner_id,updated_at DESC);
CREATE TABLE IF NOT EXISTS project_revisions (
 id text PRIMARY KEY, project_id text NOT NULL REFERENCES projects(id), parent_id text, schema_version integer NOT NULL DEFAULT 1,
 story_document jsonb NOT NULL, metadata jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS revisions_project ON project_revisions(project_id);
CREATE TABLE IF NOT EXISTS canvas_layouts (project_id text PRIMARY KEY REFERENCES projects(id), layout_version bigint NOT NULL DEFAULT 1, positions jsonb NOT NULL DEFAULT '{}');
CREATE TABLE IF NOT EXISTS project_events (project_id text NOT NULL REFERENCES projects(id), sequence bigint NOT NULL, type text NOT NULL, revision_id text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(project_id,sequence));
CREATE TABLE IF NOT EXISTS idempotency_records (owner_id text NOT NULL, scope text NOT NULL, request_key text NOT NULL, request_hash text NOT NULL, response jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(owner_id,scope,request_key));
