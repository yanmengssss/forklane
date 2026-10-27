CREATE TABLE IF NOT EXISTS fl_asset_selections (
  project_id text NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  revision_id text NOT NULL,
  asset_id text NOT NULL,
  image_job_id text NOT NULL REFERENCES fl_jobs(id),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY(project_id, revision_id, asset_id)
);
