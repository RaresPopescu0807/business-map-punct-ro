-- Supabase cancels queries of the anon role (the web app's public key) after 3s, and the
-- filter and export can take longer on the free tier. PostgREST applies a function's own
-- statement_timeout when it is called, so only these two functions get more time; 60s
-- is what the Go API allowed a request before they moved here.
ALTER FUNCTION public.filter_companies(TEXT, TEXT, SMALLINT, TEXT, TEXT, TEXT, TEXT[], BOOLEAN, BIGINT, BIGINT, INTEGER, INTEGER, BOOLEAN, BOOLEAN)
    SET statement_timeout = '60s';
ALTER FUNCTION public.export_companies(TEXT, TEXT, SMALLINT, TEXT, TEXT, TEXT, TEXT[], BOOLEAN, BIGINT, BIGINT, INTEGER, INTEGER, BOOLEAN, BOOLEAN)
    SET statement_timeout = '60s';

-- PostgREST reads function settings from its schema cache.
NOTIFY pgrst, 'reload schema';
