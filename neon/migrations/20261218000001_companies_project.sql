-- The companies move to their own Neon project, "Business Map Companies" (companies/), so that
-- each project has room under the Free plan's 1 GB. This one keeps the per-year copy the map
-- and the filters read; the other the companies' register details, for the search bar and
-- the popup.
--
--   public.companies          dropped, with search_companies and its helpers, which the
--                             companies project now has (companies/migrations)
--   businesses_at_location    reads only the filter copy: the year's numbers, legal form and
--                             CAEN code of the companies at a point. The web app adds their
--                             register details from the companies project's company_details
--   company_history           debts in thousands of RON in every year; the web app puts in the
--                             latest statement's exact debts from company_details
--
-- On Neon, refresh the Data API's schema cache afterwards (the Production workflow does): it
-- ignores the NOTIFY at the end. Replaces the definitions of 20261120000002_place_filter.sql
-- and 20261120000001_company_history.sql.

DROP FUNCTION public.businesses_at_location(BIGINT, DOUBLE PRECISION, DOUBLE PRECISION, TEXT, TEXT, SMALLINT, TEXT, TEXT, TEXT, SMALLINT, TEXT[], BIGINT, BIGINT, INTEGER, INTEGER, BOOLEAN, BOOLEAN, BOOLEAN, BOOLEAN, INTEGER, SMALLINT, BOOLEAN, BOOLEAN, BOOLEAN, TEXT);
CREATE FUNCTION public.businesses_at_location(
    p_cui BIGINT DEFAULT 0,
    p_lat DOUBLE PRECISION DEFAULT 0,
    p_lon DOUBLE PRECISION DEFAULT 0,
    p_judet TEXT DEFAULT NULL,
    p_localitate TEXT DEFAULT NULL,
    p_sector SMALLINT DEFAULT NULL,
    p_caen_code TEXT DEFAULT NULL,
    p_caen_division TEXT DEFAULT NULL,
    p_caen_section TEXT DEFAULT NULL,
    p_caen_revision SMALLINT DEFAULT 2,
    p_forma_juridica TEXT[] DEFAULT NULL,
    p_min_turnover BIGINT DEFAULT NULL,
    p_max_turnover BIGINT DEFAULT NULL,
    p_min_employees INTEGER DEFAULT NULL,
    p_max_employees INTEGER DEFAULT NULL,
    p_profit_only BOOLEAN DEFAULT false,
    p_loss_only BOOLEAN DEFAULT false,
    p_vat_only BOOLEAN DEFAULT false,
    p_active_only BOOLEAN DEFAULT false,
    p_limit INTEGER DEFAULT 250,
    p_an SMALLINT DEFAULT NULL,
    p_foreign_capital BOOLEAN DEFAULT false,
    p_negative_equity BOOLEAN DEFAULT false,
    p_non_vat_only BOOLEAN DEFAULT false,
    p_settlement TEXT DEFAULT NULL
)
RETURNS TABLE (
    cui BIGINT,
    forma_juridica TEXT,
    caen_code TEXT,
    caen_name_rev2 TEXT,
    caen_name_rev3 TEXT,
    cifra_afaceri BIGINT,
    profit_net BIGINT,
    pierdere_neta BIGINT,
    numar_salariati INTEGER,
    an_financiar SMALLINT,
    dist_meters DOUBLE PRECISION,
    datorii BIGINT,
    capitaluri_negative BOOLEAN
)
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = ''
AS $$
DECLARE
    v_filter private.company_filter := private.parse_company_filter(p_an, p_judet, p_localitate, p_sector,
        p_caen_code, p_caen_division, p_caen_section, p_caen_revision, p_forma_juridica,
        p_min_turnover, p_max_turnover, p_min_employees, p_max_employees, p_profit_only, p_loss_only,
        p_vat_only, p_active_only, p_foreign_capital, p_negative_equity, p_non_vat_only, p_settlement);
    v_lat INTEGER;
    v_lon INTEGER;
    v_limit INTEGER := LEAST(GREATEST(COALESCE(p_limit, 250), 1), 250);
BEGIN
    IF p_cui > 0 THEN
        SELECT f.lat, f.lon INTO v_lat, v_lon FROM private.company_filters f
        WHERE f.an = v_filter.an AND f.cui = p_cui::INTEGER;
        IF NOT FOUND THEN
            SELECT max(f.an) INTO v_filter.an FROM private.company_filters f WHERE f.cui = p_cui::INTEGER;
            IF v_filter.an IS NULL THEN
                RETURN;
            END IF;
            v_lat := 0;
        END IF;
        IF v_lat = 0 THEN
            -- Not placed on the map, or not in the year: only the company itself.
            v_lat := NULL;
        END IF;
    ELSIF p_lat <> 0 THEN
        v_lat := round(p_lat * 1000000)::INTEGER;
        v_lon := round(p_lon * 1000000)::INTEGER;
    ELSE
        RETURN;
    END IF;

    RETURN QUERY EXECUTE format($query$
        SELECT f.cui::BIGINT, f.forma_juridica,
               CASE WHEN f.caen > 0 THEN lpad(f.caen::TEXT, 4, '0') ELSE '' END,
               COALESCE(rev2.name_ro, ''), COALESCE(rev3.name_ro, ''), f.cifra_afaceri,
               GREATEST(f.rezultat_net, 0)::BIGINT, GREATEST(-f.rezultat_net, 0)::BIGINT,
               f.numar_salariati, f.an, 0.0::DOUBLE PRECISION,
               f.datorii * 1000::BIGINT, (f.anaf_flags & 2048) <> 0
        FROM private.company_filters f
        LEFT JOIN public.caen_codes rev2 ON f.caen > 0 AND rev2.code = lpad(f.caen::TEXT, 4, '0') AND rev2.version = 2
        LEFT JOIN public.caen_codes rev3 ON f.caen > 0 AND rev3.code = lpad(f.caen::TEXT, 4, '0') AND rev3.version = 3
        WHERE %s %s
        ORDER BY f.cifra_afaceri DESC, f.numar_salariati DESC, f.cui
        LIMIT %s$query$,
        CASE WHEN v_lat IS NULL
             THEN format('f.cui = %s', p_cui::INTEGER)
             ELSE format('f.lat <> 0 AND f.lat BETWEEN %1$s - 8 AND %1$s + 8 AND f.lon BETWEEN %2$s - 8 AND %2$s + 8', v_lat, v_lon)
        END,
        private.company_filter_where(v_filter),
        v_limit)
    USING v_filter;
END;
$$;

CREATE OR REPLACE FUNCTION public.company_history(p_cui BIGINT)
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
    SELECT f.an, f.cifra_afaceri, f.rezultat_net, f.numar_salariati, f.datorii * 1000::BIGINT, f.anaf_flags
    FROM private.company_filters f
    WHERE f.cui = p_cui::INTEGER
    ORDER BY f.an;
$$;

DROP FUNCTION public.search_companies(TEXT, INT);
DROP FUNCTION private.name_word_pattern(TEXT);
DROP FUNCTION private.is_legal_form(TEXT);
DROP TABLE public.companies;

-- PostgREST reads the functions it serves from its schema cache.
NOTIFY pgrst, 'reload schema';
