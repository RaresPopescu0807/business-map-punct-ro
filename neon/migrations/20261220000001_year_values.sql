-- Everything the web app shows of a year is the year's:
--
--   businesses_at_location        also the year's anaf_flags (the state at 31 December of a past
--                                 year), and each company's point in the year (lat, lon; 0 when
--                                 not placed); a company p_cui that is not on the year's map finds
--                                 nothing instead of its latest year
--   companies_in_year             the year's turnover and place of the companies the search bar
--                                 found in the companies project
--   private.company_place_years   each place's companies in each year, which the pipeline fills;
--                                 it replaces company_places.companies, the latest year's
--   search_places, locate_place   take the year, p_an, and leave out the places without companies
--                                 in it
--
-- On Neon, refresh the Data API's schema cache afterwards (the Production workflow does): it
-- ignores the NOTIFY at the end. Replaces the definitions of 20261218000001_companies_project.sql
-- and 20261120000002_place_filter.sql.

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
    capitaluri_negative BOOLEAN,
    anaf_flags SMALLINT,
    lat DOUBLE PRECISION,
    lon DOUBLE PRECISION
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
            RETURN;
        END IF;
        IF v_lat = 0 THEN
            -- Not placed on the map in the year: only the company itself.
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
               f.datorii * 1000::BIGINT, (f.anaf_flags & 2048) <> 0,
               f.anaf_flags, f.lat / 1e6::DOUBLE PRECISION, f.lon / 1e6::DOUBLE PRECISION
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

-- The turnover and the place in p_an (the latest year when NULL) of the companies p_cuis that
-- are on the year's map. uat is '' when the geocoder did not find the locality, and settlement
-- '' when the register names none.
CREATE FUNCTION public.companies_in_year(p_cuis BIGINT[], p_an SMALLINT DEFAULT NULL)
RETURNS TABLE (cui BIGINT, cifra_afaceri BIGINT, judet TEXT, uat TEXT, uat_kind SMALLINT, settlement TEXT)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = ''
AS $$
    SELECT f.cui::BIGINT, f.cifra_afaceri, p.judet, p.uat, p.uat_kind, p.settlement
    FROM private.company_filters f
    JOIN private.company_places p ON p.id = f.place_id
    -- At most the 50 companies of a search.
    WHERE f.cui = ANY ((p_cuis[1:50])::INTEGER[])
      AND f.an = COALESCE(p_an, (SELECT max(an) FROM private.company_filter_years));
$$;

CREATE TABLE private.company_place_years (
    place_id INTEGER NOT NULL,
    an SMALLINT NOT NULL,
    companies INTEGER NOT NULL,
    PRIMARY KEY (an, place_id)
);
ALTER TABLE private.company_place_years ENABLE ROW LEVEL SECURITY;
-- Until the next import, from the filter copy.
INSERT INTO private.company_place_years (place_id, an, companies)
SELECT place_id, an, count(*) FROM private.company_filters GROUP BY place_id, an;

DROP FUNCTION public.search_places(TEXT, INTEGER);
DROP FUNCTION public.locate_place(TEXT, DOUBLE PRECISION, DOUBLE PRECISION);
ALTER TABLE private.company_places DROP COLUMN companies;

-- The UATs and the settlements in them with companies in p_an (the latest year when NULL)
-- whose name has a word starting with the query, those named just so first, then the ones
-- with the most companies in the year. A UAT's namesake settlement is the UAT itself.
-- settlement is '' for a UAT; lon and lat (degrees) are where the map writes the name, 0 when
-- unknown.
CREATE FUNCTION public.search_places(p_query TEXT, p_limit INTEGER DEFAULT 10, p_an SMALLINT DEFAULT NULL)
RETURNS TABLE (judet TEXT, uat TEXT, uat_kind SMALLINT, settlement TEXT, companies BIGINT,
               lon DOUBLE PRECISION, lat DOUBLE PRECISION)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = ''
AS $$
    WITH query AS (
        SELECT private.name_key(p_query) AS key
    ), year_places AS (
        SELECT p.*, y.companies
        FROM private.company_places p
        JOIN private.company_place_years y ON y.place_id = p.id
        WHERE y.an = COALESCE(p_an, (SELECT max(an) FROM private.company_filter_years))
    ), places AS (
        SELECT p.judet, p.uat, p.uat_kind, '' AS settlement, p.uat_key AS key, p.companies, p.uat_lon AS lon, p.uat_lat AS lat
        FROM year_places p
        WHERE p.uat <> ''
        UNION ALL
        SELECT p.judet, p.uat, p.uat_kind, p.settlement, p.settlement_key, p.companies, p.lon, p.lat
        FROM year_places p
        WHERE p.settlement <> '' AND p.settlement_key <> p.uat_key
    )
    SELECT places.judet, places.uat, places.uat_kind, places.settlement, sum(places.companies)::BIGINT,
           max(places.lon) / 1e6, max(places.lat) / 1e6
    FROM places, query
    WHERE query.key <> '' AND ' ' || places.key LIKE '% ' || query.key || '%'
    GROUP BY places.judet, places.uat, places.uat_kind, places.settlement, places.key, query.key
    ORDER BY places.key = query.key DESC, sum(places.companies) DESC, places.uat, places.settlement
    LIMIT LEAST(GREATEST(COALESCE(p_limit, 10), 1), 50)
$$;

-- The place whose name the map writes at p_lon/p_lat, among those with companies in p_an (the
-- latest year when NULL): the settlement or UAT of that name nearest to it within 5 km, or, as
-- the map may write another spelling (or the English name), whatever place is written within
-- 1 km of it. A UAT's namesake settlement is written where the UAT is, and is returned rather
-- than the UAT when its companies name it; settlement is '' otherwise. Nothing when no company
-- is in such a place in the year.
CREATE FUNCTION public.locate_place(p_name TEXT, p_lon DOUBLE PRECISION, p_lat DOUBLE PRECISION, p_an SMALLINT DEFAULT NULL)
RETURNS TABLE (judet TEXT, uat TEXT, uat_kind SMALLINT, settlement TEXT)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = ''
AS $$
    WITH point AS (
        SELECT round(p_lon * 1000000)::INTEGER AS lon, round(p_lat * 1000000)::INTEGER AS lat,
               cos(radians(p_lat)) AS lon_scale, private.name_key(p_name) AS key
    ), year_places AS (
        SELECT p.*, y.companies
        FROM private.company_places p
        JOIN private.company_place_years y ON y.place_id = p.id
        WHERE y.an = COALESCE(p_an, (SELECT max(an) FROM private.company_filter_years))
    ), written AS (
        SELECT p.judet, p.uat, p.uat_kind, p.settlement, p.settlement_key AS key, p.lon, p.lat, p.companies
        FROM year_places p
        WHERE p.settlement <> '' AND p.lon <> 0
        UNION ALL
        SELECT p.judet, p.uat, p.uat_kind, '', p.uat_key, p.uat_lon, p.uat_lat, p.companies
        FROM year_places p
        WHERE p.uat <> '' AND p.uat_lon <> 0
    ), near AS (
        -- A micro-degree of latitude is 0.111 m.
        SELECT written.*, written.key = point.key AS same_name,
               0.111 * sqrt(((written.lon - point.lon) * point.lon_scale) ^ 2 + (written.lat - point.lat) ^ 2) AS meters
        FROM written, point
        WHERE written.lat BETWEEN point.lat - 50000 AND point.lat + 50000
          AND written.lon BETWEEN point.lon - 70000 AND point.lon + 70000
    )
    SELECT near.judet, near.uat, near.uat_kind, near.settlement
    FROM near
    WHERE (near.same_name AND near.meters < 5000) OR near.meters < 1000
    GROUP BY near.judet, near.uat, near.uat_kind, near.settlement, near.same_name, near.meters
    ORDER BY near.same_name DESC, near.meters, near.settlement <> '' DESC, sum(near.companies) DESC
    LIMIT 1
$$;

-- PostgREST reads the functions it serves from its schema cache.
NOTIFY pgrst, 'reload schema';
