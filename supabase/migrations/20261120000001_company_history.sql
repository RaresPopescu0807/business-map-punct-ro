-- The popup's charts: a company's numbers in every year the map shows.
--
--   private.company_filters   gains an index on cui (~60 MB), so one company's years are
--                             found without reading the whole table; looking a company up by
--                             cui in businesses_at_location uses it too
--   company_history           the company's rows, oldest year first
--
-- No import is needed: the pipeline empties the table with TRUNCATE, which keeps the index.
-- On Neon, refresh the Data API's schema cache afterwards (Console > Data API > Refresh schema
-- cache): it ignores the NOTIFY at the end.

CREATE INDEX company_filters_cui ON private.company_filters (cui);

-- Debts are exact in the company's latest statement and in thousands of RON in other years,
-- as in businesses_at_location.
CREATE FUNCTION public.company_history(p_cui BIGINT)
RETURNS TABLE (
    an SMALLINT,
    cifra_afaceri BIGINT,
    rezultat_net BIGINT,
    numar_salariati INTEGER,
    datorii BIGINT,
    anaf_flags SMALLINT
)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = ''
AS $$
    SELECT f.an, f.cifra_afaceri, f.rezultat_net, f.numar_salariati,
           CASE WHEN f.an = c.an_financiar THEN COALESCE(c.datorii, 0) ELSE f.datorii * 1000::BIGINT END,
           f.anaf_flags
    FROM private.company_filters f
    LEFT JOIN public.companies c ON c.cui = f.cui
    WHERE f.cui = p_cui::INTEGER
    ORDER BY f.an;
$$;

-- Supabase's API roles; skipped on a database without them, such as Neon.
DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'anon') THEN
    GRANT EXECUTE ON FUNCTION public.company_history(BIGINT) TO anon, authenticated, service_role;
  END IF;
END $$;

-- PostgREST reads the functions it serves from its schema cache.
NOTIFY pgrst, 'reload schema';
