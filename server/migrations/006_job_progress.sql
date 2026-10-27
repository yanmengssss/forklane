CREATE TABLE IF NOT EXISTS fl_job_progress (
 sequence bigserial PRIMARY KEY,
 job_id text NOT NULL REFERENCES fl_jobs(id),
 epoch bigint NOT NULL,
 type text NOT NULL,
 label text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS fl_job_progress_job_epoch ON fl_job_progress(job_id,epoch,sequence);
