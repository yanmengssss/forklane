ALTER TABLE fl_messages ADD COLUMN IF NOT EXISTS visible boolean NOT NULL DEFAULT true;
ALTER TABLE fl_jobs ADD COLUMN IF NOT EXISTS visible boolean NOT NULL DEFAULT true;

CREATE TABLE IF NOT EXISTS fl_message_checkpoints (
 message_id text PRIMARY KEY REFERENCES fl_messages(id),
 conversation_id text NOT NULL REFERENCES fl_conversations(id),
 project_id text NOT NULL REFERENCES projects(id),
 revision_id text NOT NULL REFERENCES project_revisions(id),
 positions jsonb NOT NULL,
 layout_version bigint NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS fl_message_checkpoints_conversation ON fl_message_checkpoints(conversation_id, created_at);
