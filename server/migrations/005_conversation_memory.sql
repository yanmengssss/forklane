CREATE TABLE IF NOT EXISTS fl_conversation_memory (
 job_id text PRIMARY KEY REFERENCES fl_jobs(id),
 conversation_id text NOT NULL REFERENCES fl_conversations(id),
 project_id text NOT NULL REFERENCES projects(id),
 owner_id text NOT NULL,
 covered_through text NOT NULL REFERENCES fl_messages(id),
 document jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS fl_conversation_memory_latest ON fl_conversation_memory(conversation_id,created_at DESC);
CREATE INDEX IF NOT EXISTS fl_jobs_conversation_history ON fl_jobs(conversation_id,created_at,id) WHERE kind='chat' AND visible;
CREATE INDEX IF NOT EXISTS fl_messages_conversation_history ON fl_messages(conversation_id,created_at,id) WHERE visible;
