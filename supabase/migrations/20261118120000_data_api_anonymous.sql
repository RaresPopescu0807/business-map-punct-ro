-- Neon's Data API runs the web app's requests as the anonymous role. It can already call the
-- database functions; caen_codes is the one table the web app reads directly. Skipped on a
-- database without the role, such as Supabase, where anon reads it through RLS.
DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'anonymous') THEN
    GRANT SELECT ON public.caen_codes TO anonymous;
  END IF;
END $$;
