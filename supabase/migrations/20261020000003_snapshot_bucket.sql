-- The bucket the map snapshot is served from: the pipeline's snapshot stage uploads
-- snapshots/snapshot.json.gz (backend/internal/snapshot) and the web app downloads it from
-- the public URL. A public bucket is readable without policies, and the pipeline writes
-- with the service role key, which bypasses them, so no storage policy is needed.
-- Only on Supabase: elsewhere (Neon) the bucket is declared in neon/neon.ts.
DO $$
BEGIN
  IF to_regclass('storage.buckets') IS NOT NULL THEN
    INSERT INTO storage.buckets (id, name, public, allowed_mime_types)
    VALUES ('snapshots', 'snapshots', true, ARRAY['application/gzip'])
    ON CONFLICT (id) DO UPDATE SET public = EXCLUDED.public, allowed_mime_types = EXCLUDED.allowed_mime_types;
  END IF;
END $$;
