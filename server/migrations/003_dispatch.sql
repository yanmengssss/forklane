ALTER TABLE fl_jobs DROP CONSTRAINT IF EXISTS fl_jobs_status_check;
ALTER TABLE fl_jobs ADD CONSTRAINT fl_jobs_status_check CHECK(status IN ('queued','dispatching','running','succeeded','failed','cancelled'));
ALTER TABLE fl_jobs ADD COLUMN IF NOT EXISTS next_run_at timestamptz NOT NULL DEFAULT now();
CREATE INDEX IF NOT EXISTS fl_jobs_ready ON fl_jobs(next_run_at,created_at) WHERE status='queued';
CREATE INDEX IF NOT EXISTS fl_jobs_expired ON fl_jobs(lease_until) WHERE status IN ('dispatching','running');

CREATE TABLE IF NOT EXISTS fl_job_outbox (
 job_id text NOT NULL REFERENCES fl_jobs(id),
 epoch bigint NOT NULL,
 attempts int NOT NULL DEFAULT 0,
 next_attempt_at timestamptz NOT NULL DEFAULT now(),
 locked_until timestamptz,
 sent_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(job_id,epoch)
);
CREATE INDEX IF NOT EXISTS fl_job_outbox_pending ON fl_job_outbox(next_attempt_at,created_at) WHERE sent_at IS NULL;

CREATE TABLE IF NOT EXISTS fl_job_slot_releases (
 job_id text NOT NULL REFERENCES fl_jobs(id),
 epoch bigint NOT NULL,
 owner_id text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(job_id,epoch)
);
