-- Filters read the compact copy (20261020000005_compact_filters.sql) and take 1-4s, so
-- filter_companies no longer needs the 60s of 20261020000004_filter_export_timeout.sql;
-- 10s leaves room for a copy read from disk, and limits how long a caller with the public
-- key can keep a query running. export_companies keeps 60s: a city takes about 25s.
ALTER FUNCTION public.filter_companies(TEXT, TEXT, SMALLINT, TEXT, TEXT, TEXT, TEXT[], BOOLEAN, BIGINT, BIGINT, INTEGER, INTEGER, BOOLEAN, BOOLEAN)
    SET statement_timeout = '10s';

-- PostgREST reads function settings from its schema cache.
NOTIFY pgrst, 'reload schema';
