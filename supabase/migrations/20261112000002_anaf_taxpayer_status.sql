-- ANAF's taxpayer status of each company:
--   anaf_flags         1 found, 2 VAT, 4 inactive, 8 struck off, 16 suspended, 32 winding up,
--                      64 e-Factura, 128 VAT on collection, 256 placed at the fiscal domicile;
--                      60 = not operating normally; 0 without ANAF
--   anaf_verificat_la  the day ANAF was asked
--   domiciliu_fiscal   only when it is not the registered seat
-- Only the pipeline fills them, when it reloads the table: an UPDATE of every row would not
-- fit the free tier's 500 MB.
--
-- The filter functions gain p_vat_only, p_active_only and p_caen_revision (the revision
-- p_caen_section is in), with defaults that return what they returned before.
-- businesses_at_location returns the code's name in each CAEN revision instead of caen_name.
-- Replaces the definitions of 20261102000001_drop_has_financials.sql.

-- Rebuilding the filter copy reads the whole companies table.
SET statement_timeout = '15min';

-- A constant default does not rewrite the table.
ALTER TABLE public.companies
    ADD COLUMN anaf_flags SMALLINT NOT NULL DEFAULT 0,
    ADD COLUMN anaf_verificat_la DATE,
    ADD COLUMN domiciliu_fiscal TEXT;

-- The copy is dropped before it is built again, so that the two never take space at once.
DROP MATERIALIZED VIEW private.company_filters;
DROP VIEW private.company_filter_rows;

CREATE VIEW private.company_filter_rows AS
SELECT c.cifra_afaceri,
       c.cui,
       c.longitude AS lon,
       c.latitude AS lat,
       p.id AS place_id,
       c.numar_salariati,
       CASE WHEN c.caen_code ~ '^[0-9]{4}$' THEN c.caen_code::SMALLINT END AS caen,
       c.sector,
       sign(c.rezultat_net)::SMALLINT AS net_sign,
       c.anaf_flags,
       rev2.section_code::"char" AS caen_section_rev2,
       rev3.section_code::"char" AS caen_section_rev3,
       c.forma_juridica
FROM public.companies c
LEFT JOIN private.company_places p ON p.judet = c.judet AND p.localitate = c.localitate
LEFT JOIN public.caen_codes rev2 ON rev2.code = c.caen_code AND rev2.version = 2
LEFT JOIN public.caen_codes rev3 ON rev3.code = c.caen_code AND rev3.version = 3;

CREATE MATERIALIZED VIEW private.company_filters AS SELECT * FROM private.company_filter_rows;

ALTER TYPE private.company_filter
    ADD ATTRIBUTE caen_revision SMALLINT,
    ADD ATTRIBUTE vat_only BOOLEAN,
    ADD ATTRIBUTE active_only BOOLEAN;

DROP FUNCTION private.parse_company_filter(TEXT, TEXT, SMALLINT, TEXT, TEXT, TEXT, TEXT[], BIGINT, BIGINT, INTEGER, INTEGER, BOOLEAN, BOOLEAN);
CREATE FUNCTION private.parse_company_filter(
    p_judet TEXT, p_localitate TEXT, p_sector SMALLINT,
    p_caen_code TEXT, p_caen_division TEXT, p_caen_section TEXT, p_caen_revision SMALLINT,
    p_forma_juridica TEXT[],
    p_min_turnover BIGINT, p_max_turnover BIGINT, p_min_employees INTEGER, p_max_employees INTEGER,
    p_profit_only BOOLEAN, p_loss_only BOOLEAN, p_vat_only BOOLEAN, p_active_only BOOLEAN
)
RETURNS private.company_filter
LANGUAGE plpgsql
STABLE
SET search_path = ''
AS $$
DECLARE
    q private.company_filter;
BEGIN
    p_judet := NULLIF(p_judet, '');
    p_localitate := NULLIF(p_localitate, '');
    IF p_judet IS NOT NULL OR p_localitate IS NOT NULL THEN
        SELECT COALESCE(array_agg(id), '{}') INTO q.places
        FROM private.company_places
        WHERE (p_judet IS NULL OR judet = p_judet) AND (p_localitate IS NULL OR localitate = p_localitate);
    END IF;
    IF p_sector BETWEEN 1 AND 6 THEN
        q.sector := p_sector;
    END IF;
    -- A class takes precedence over a division, and a division over a section. A code
    -- that is not a number matches nothing. Section letters differ by revision.
    IF NULLIF(p_caen_code, '') IS NOT NULL THEN
        q.caen := CASE WHEN p_caen_code ~ '^[0-9]{1,4}$' THEN p_caen_code::SMALLINT ELSE -1 END;
    ELSIF NULLIF(p_caen_division, '') IS NOT NULL THEN
        q.caen_division := CASE WHEN p_caen_division ~ '^[0-9]{1,2}$' THEN p_caen_division::SMALLINT ELSE -1 END;
    ELSIF NULLIF(p_caen_section, '') IS NOT NULL THEN
        q.caen_section := p_caen_section::"char";
        q.caen_revision := CASE WHEN p_caen_revision = 3 THEN 3 ELSE 2 END;
    END IF;
    IF cardinality(p_forma_juridica) > 0 THEN
        q.forme_juridice := p_forma_juridica;
    END IF;
    IF p_min_turnover > 0 THEN q.min_turnover := p_min_turnover; END IF;
    IF p_max_turnover > 0 THEN q.max_turnover := p_max_turnover; END IF;
    IF p_min_employees > 0 THEN q.min_employees := p_min_employees; END IF;
    IF p_max_employees >= 0 THEN q.max_employees := p_max_employees; END IF;
    q.profit_only := COALESCE(p_profit_only, false);
    q.loss_only := COALESCE(p_loss_only, false);
    q.vat_only := COALESCE(p_vat_only, false);
    q.active_only := COALESCE(p_active_only, false);
    RETURN q;
END;
$$;

-- The conditions of a filter on company_filter_rows or company_filters as f, each preceded
-- by AND, for a query that receives the filter as $1. A company ANAF has no answer about
-- counts as active.
CREATE OR REPLACE FUNCTION private.company_filter_where(q private.company_filter)
RETURNS TEXT
LANGUAGE plpgsql
IMMUTABLE
SET search_path = ''
AS $$
DECLARE
    v_where TEXT := '';
BEGIN
    IF q.places IS NOT NULL THEN v_where := v_where || ' AND f.place_id = ANY(($1).places)'; END IF;
    IF q.sector IS NOT NULL THEN v_where := v_where || ' AND f.sector = ($1).sector'; END IF;
    IF q.caen IS NOT NULL THEN v_where := v_where || ' AND f.caen = ($1).caen'; END IF;
    IF q.caen_division IS NOT NULL THEN v_where := v_where || ' AND f.caen / 100 = ($1).caen_division'; END IF;
    IF q.caen_section IS NOT NULL THEN
        v_where := v_where || format(' AND f.caen_section_rev%s = ($1).caen_section', q.caen_revision);
    END IF;
    IF q.forme_juridice IS NOT NULL THEN v_where := v_where || ' AND f.forma_juridica = ANY(($1).forme_juridice)'; END IF;
    IF q.min_turnover IS NOT NULL THEN v_where := v_where || ' AND f.cifra_afaceri >= ($1).min_turnover'; END IF;
    IF q.max_turnover IS NOT NULL THEN v_where := v_where || ' AND f.cifra_afaceri <= ($1).max_turnover'; END IF;
    IF q.min_employees IS NOT NULL THEN v_where := v_where || ' AND f.numar_salariati >= ($1).min_employees'; END IF;
    IF q.max_employees IS NOT NULL THEN v_where := v_where || ' AND f.numar_salariati <= ($1).max_employees'; END IF;
    IF q.profit_only THEN v_where := v_where || ' AND f.net_sign > 0'; END IF;
    IF q.loss_only THEN v_where := v_where || ' AND f.net_sign < 0'; END IF;
    IF q.vat_only THEN v_where := v_where || ' AND (f.anaf_flags & 2) <> 0'; END IF;
    IF q.active_only THEN v_where := v_where || ' AND (f.anaf_flags & 60) = 0'; END IF;
    RETURN v_where;
END;
$$;

-- The matching locations, sorted by longitude then latitude and stored as differences
-- from the previous one, as in the snapshot: lon, lat (micro-degrees) and n (matching
-- companies there). companies, turnover and employees are the totals.
DROP FUNCTION public.filter_companies(TEXT, TEXT, SMALLINT, TEXT, TEXT, TEXT, TEXT[], BIGINT, BIGINT, INTEGER, INTEGER, BOOLEAN, BOOLEAN);
CREATE FUNCTION public.filter_companies(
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
    p_active_only BOOLEAN DEFAULT false
)
RETURNS JSON
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = ''
SET statement_timeout = '10s'
AS $$
DECLARE
    v_filter private.company_filter := private.parse_company_filter(p_judet, p_localitate, p_sector,
        p_caen_code, p_caen_division, p_caen_section, p_caen_revision, p_forma_juridica,
        p_min_turnover, p_max_turnover, p_min_employees, p_max_employees, p_profit_only, p_loss_only,
        p_vat_only, p_active_only);
    v_result JSON;
BEGIN
    EXECUTE format($query$
        WITH matches AS (
            SELECT f.lon, f.lat, count(*) AS n, sum(f.cifra_afaceri) AS turnover, sum(f.numar_salariati) AS employees
            FROM private.company_filters f
            WHERE f.lat <> 0 AND f.lon <> 0 %s
            GROUP BY f.lon, f.lat
        ), steps AS (
            SELECT matches.*,
                   lon - lag(lon, 1, 0) OVER location AS lon_step,
                   lat - lag(lat, 1, 0) OVER location AS lat_step
            FROM matches
            WINDOW location AS (ORDER BY lon, lat)
        )
        SELECT json_build_object(
            'companies', COALESCE(sum(n), 0),
            'turnover', COALESCE(sum(turnover), 0),
            'employees', COALESCE(sum(employees), 0),
            'lon', COALESCE(array_agg(lon_step ORDER BY lon, lat), '{}'),
            'lat', COALESCE(array_agg(lat_step ORDER BY lon, lat), '{}'),
            'n', COALESCE(array_agg(n ORDER BY lon, lat), '{}'))
        FROM steps$query$, private.company_filter_where(v_filter))
    INTO v_result
    USING v_filter;
    RETURN v_result;
END;
$$;

-- The companies at a point, largest turnover first: the point of p_cui, or else
-- p_lat/p_lon. Only those matching the filter, and at most p_limit. Missing text, such as
-- the name of a code in a revision that lacks it, is ''.
DROP FUNCTION public.businesses_at_location(BIGINT, DOUBLE PRECISION, DOUBLE PRECISION, TEXT, TEXT, SMALLINT, TEXT, TEXT, TEXT, TEXT[], BIGINT, BIGINT, INTEGER, INTEGER, BOOLEAN, BOOLEAN, INTEGER);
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
    p_limit INTEGER DEFAULT 250
)
RETURNS TABLE (
    cui BIGINT,
    denumire TEXT,
    forma_juridica TEXT,
    nr_reg_com TEXT,
    data_inmatriculare TEXT,
    caen_code TEXT,
    caen_name_rev2 TEXT,
    caen_name_rev3 TEXT,
    adresa_completa TEXT,
    judet TEXT,
    localitate TEXT,
    cifra_afaceri BIGINT,
    profit_net BIGINT,
    pierdere_neta BIGINT,
    numar_salariati INTEGER,
    an_financiar SMALLINT,
    anaf_flags SMALLINT,
    anaf_verificat_la TEXT,
    domiciliu_fiscal TEXT,
    dist_meters DOUBLE PRECISION
)
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = ''
AS $$
DECLARE
    v_filter private.company_filter := private.parse_company_filter(p_judet, p_localitate, p_sector,
        p_caen_code, p_caen_division, p_caen_section, p_caen_revision, p_forma_juridica,
        p_min_turnover, p_max_turnover, p_min_employees, p_max_employees, p_profit_only, p_loss_only,
        p_vat_only, p_active_only);
    v_lat INTEGER;
    v_lon INTEGER;
    v_limit INTEGER := LEAST(GREATEST(COALESCE(p_limit, 250), 1), 250);
BEGIN
    IF p_cui > 0 THEN
        SELECT c.latitude, c.longitude INTO v_lat, v_lon FROM public.companies c WHERE c.cui = p_cui::INTEGER;
        IF NOT FOUND THEN
            RETURN;
        END IF;
        IF v_lat = 0 THEN
            -- Not placed on the map: only the company itself.
            v_lat := NULL;
        END IF;
    ELSIF p_lat <> 0 THEN
        v_lat := round(p_lat * 1000000)::INTEGER;
        v_lon := round(p_lon * 1000000)::INTEGER;
    ELSE
        RETURN;
    END IF;

    RETURN QUERY EXECUTE format($query$
        SELECT c.cui::BIGINT, c.denumire, c.forma_juridica, COALESCE(c.nr_reg_com, ''),
               COALESCE(c.data_inmatriculare::TEXT, ''), COALESCE(c.caen_code, ''),
               COALESCE(rev2.name_ro, ''), COALESCE(rev3.name_ro, ''),
               COALESCE(c.adresa_completa, ''), c.judet, c.localitate, c.cifra_afaceri,
               GREATEST(c.rezultat_net, 0)::BIGINT, GREATEST(-c.rezultat_net, 0)::BIGINT,
               c.numar_salariati, c.an_financiar,
               c.anaf_flags, COALESCE(c.anaf_verificat_la::TEXT, ''), COALESCE(c.domiciliu_fiscal, ''),
               0.0::DOUBLE PRECISION
        FROM private.company_filter_rows f
        JOIN public.companies c ON c.cui = f.cui
        LEFT JOIN public.caen_codes rev2 ON rev2.code = c.caen_code AND rev2.version = 2
        LEFT JOIN public.caen_codes rev3 ON rev3.code = c.caen_code AND rev3.version = 3
        WHERE %s %s
        ORDER BY c.cifra_afaceri DESC, c.numar_salariati DESC, c.cui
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

-- Supabase's API roles; skipped on a database without them, such as Neon.
DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'anon') THEN
    GRANT EXECUTE ON FUNCTION public.filter_companies(TEXT, TEXT, SMALLINT, TEXT, TEXT, TEXT, SMALLINT, TEXT[], BIGINT, BIGINT, INTEGER, INTEGER, BOOLEAN, BOOLEAN, BOOLEAN, BOOLEAN)
        TO anon, authenticated, service_role;
    GRANT EXECUTE ON FUNCTION public.businesses_at_location(BIGINT, DOUBLE PRECISION, DOUBLE PRECISION, TEXT, TEXT, SMALLINT, TEXT, TEXT, TEXT, SMALLINT, TEXT[], BIGINT, BIGINT, INTEGER, INTEGER, BOOLEAN, BOOLEAN, BOOLEAN, BOOLEAN, INTEGER)
        TO anon, authenticated, service_role;
  END IF;
END $$;

-- PostgREST reads the functions it serves from its schema cache.
NOTIFY pgrst, 'reload schema';
