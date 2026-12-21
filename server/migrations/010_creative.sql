CREATE TABLE IF NOT EXISTS fl_creative_deliverables (
 id text PRIMARY KEY,
 project_id text NOT NULL REFERENCES projects(id),
 owner_id text NOT NULL,
 revision_id text NOT NULL REFERENCES project_revisions(id),
 kind text NOT NULL CHECK(kind IN ('story-planning','screenplay','art-direction','storyboarding')),
 content jsonb NOT NULL CHECK(jsonb_typeof(content)='object'),
 source text NOT NULL DEFAULT 'external',
 request_key text NOT NULL,
 fingerprint text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(owner_id, project_id, request_key)
);
CREATE INDEX IF NOT EXISTS fl_creative_project ON fl_creative_deliverables(project_id,created_at DESC);

ALTER TABLE project_revisions ADD COLUMN IF NOT EXISTS media_parent_id text;
UPDATE project_revisions SET media_parent_id=parent_id WHERE media_parent_id IS NULL AND parent_id IS NOT NULL;
-- Older restoration records did not retain the media target, so do not inherit their abandoned branch.
UPDATE project_revisions r SET media_parent_id=NULL WHERE EXISTS (
 SELECT 1 FROM project_events e WHERE e.project_id=r.project_id AND e.revision_id=r.id AND e.type='project.restored'
);
CREATE OR REPLACE FUNCTION fl_default_media_parent() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.media_parent_id IS NULL THEN NEW.media_parent_id := NEW.parent_id; END IF;
 RETURN NEW;
END $$;
DROP TRIGGER IF EXISTS fl_revision_media_parent ON project_revisions;
CREATE TRIGGER fl_revision_media_parent BEFORE INSERT ON project_revisions FOR EACH ROW EXECUTE FUNCTION fl_default_media_parent();
