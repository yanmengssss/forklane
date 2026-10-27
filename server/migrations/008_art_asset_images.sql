CREATE TABLE IF NOT EXISTS fl_art_asset_images (
  image_job_id text PRIMARY KEY REFERENCES fl_jobs(id) ON DELETE CASCADE,
  project_id text NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  revision_id text NOT NULL,
  asset_id text NOT NULL,
  kind text NOT NULL CHECK (kind IN ('character','location','prop','unclassified')),
  name text NOT NULL,
  prompt text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS fl_art_asset_images_lookup ON fl_art_asset_images(project_id,revision_id,asset_id,created_at);
INSERT INTO fl_art_asset_images(image_job_id,project_id,revision_id,asset_id,kind,name,prompt,created_at)
SELECT image.id,image.project_id,image.input_revision_id,image.input->>'assetId',
  CASE
    WHEN EXISTS (SELECT 1 FROM jsonb_array_elements(CASE WHEN jsonb_typeof(parent.result->'deliverable'->'characterSheets')='array' THEN parent.result->'deliverable'->'characterSheets' ELSE '[]'::jsonb END) AS sheet WHERE sheet->>'id'=image.input->>'assetId') THEN 'character'
    WHEN EXISTS (SELECT 1 FROM jsonb_array_elements(CASE WHEN jsonb_typeof(parent.result->'deliverable'->'locationSheets')='array' THEN parent.result->'deliverable'->'locationSheets' ELSE '[]'::jsonb END) AS sheet WHERE sheet->>'id'=image.input->>'assetId') THEN 'location'
    WHEN EXISTS (SELECT 1 FROM jsonb_array_elements(CASE WHEN jsonb_typeof(parent.result->'deliverable'->'propSheets')='array' THEN parent.result->'deliverable'->'propSheets' ELSE '[]'::jsonb END) AS sheet WHERE sheet->>'id'=image.input->>'assetId') THEN 'prop'
    ELSE 'unclassified' END,
  image.input->>'assetId',COALESCE(image.input->>'prompt',''),image.created_at
FROM fl_jobs image JOIN fl_jobs parent ON parent.id=image.input->>'sourceJobId'
WHERE image.kind='image' AND COALESCE(image.input->>'shotId','')=''
  AND COALESCE(image.input->>'assetId','')<>'' AND parent.kind='chat'
  AND parent.result->>'roleSkill'='art-direction'
ON CONFLICT(image_job_id) DO NOTHING;
