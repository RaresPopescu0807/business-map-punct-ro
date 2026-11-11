-- The map no longer offers a CSV export, so export_companies
-- (20261020000002_filter_export_functions.sql, 20261020000005_compact_filters.sql) goes:
-- it was the slowest call the public key could make, at up to 60s for a city.
DROP FUNCTION IF EXISTS public.export_companies(TEXT, TEXT, SMALLINT, TEXT, TEXT, TEXT, TEXT[], BOOLEAN, BIGINT, BIGINT, INTEGER, INTEGER, BOOLEAN, BOOLEAN);

-- PostgREST reads the functions it serves from its schema cache.
NOTIFY pgrst, 'reload schema';
