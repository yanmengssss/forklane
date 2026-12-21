CREATE TABLE IF NOT EXISTS fl_timelines (
 project_id text NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
 revision_id text NOT NULL REFERENCES project_revisions(id) ON DELETE CASCADE,
 node_id text NOT NULL,
 owner_id text NOT NULL,
 version integer NOT NULL,
 content jsonb NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(project_id,revision_id,node_id,owner_id)
);
