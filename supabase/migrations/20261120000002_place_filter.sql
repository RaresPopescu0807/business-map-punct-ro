-- The place filter matches the commune, town or city (UAT) and the village or sector the
-- geocoder found a company in, by name with or without diacritics, instead of the register's
-- locality text exactly; and the web app can look places up by name and by a name on the map:
--
--   private.company_places         the place of the geocoder: judet (the register's county),
--                                  uat, uat_kind, settlement, the centres where the map writes
--                                  their names, and the companies of the latest year. It
--                                  replaces localitate, which the register writes many ways
--   filter_companies,              p_localitate is the UAT; p_settlement, new, the village or
--   businesses_at_location         sector in it
--   search_places                  the UATs and settlements whose name has the query
--   locate_place                   the place of a name on the map, from where it is written
--
-- Run `pipeline import` afterwards: until then the places have no UAT, so only the county
-- filter works. On Neon, refresh the Data API's schema cache afterwards (Console > Data API >
-- Refresh schema cache): it ignores the NOTIFY at the end. Replaces the definitions of
-- 20261119000003_net_result_debts_non_vat.sql.

-- A name compared without case, diacritics or punctuation: 'Cluj-Napoca' -> 'cluj napoca'.
CREATE FUNCTION private.name_key(p_name TEXT)
RETURNS TEXT
LANGUAGE sql
IMMUTABLE
PARALLEL SAFE
SET search_path = ''
AS $$
    -- The diacritics are replaced before lower(), which leaves them as they are in the C locale.
    SELECT btrim(regexp_replace(lower(translate(p_name, 'ĂÂÎȘŞȚŢăâîșşțţÁÉÍÓÖŐÚÜŰáéíóöőúüű', 'AAISSTTaaissttAEIOOOUUUaeiooouuu')),
                                '[^a-z0-9]+', ' ', 'g'))
$$;

ALTER TABLE private.company_places
    DROP COLUMN localitate,
    ADD COLUMN uat TEXT NOT NULL DEFAULT '',
    ADD COLUMN uat_kind SMALLINT NOT NULL DEFAULT 0,
    ADD COLUMN settlement TEXT NOT NULL DEFAULT '',
    ADD COLUMN uat_lon INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN uat_lat INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN lon INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN lat INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN companies INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN uat_key TEXT GENERATED ALWAYS AS (private.name_key(uat)) STORED,
    ADD COLUMN settlement_key TEXT GENERATED ALWAYS AS (private.name_key(settlement)) STORED;

DROP FUNCTION private.parse_company_filter(SMALLINT, TEXT, TEXT, SMALLINT, TEXT, TEXT, TEXT, SMALLINT, TEXT[], BIGINT, BIGINT, INTEGER, INTEGER, BOOLEAN, BOOLEAN, BOOLEAN, BOOLEAN, BOOLEAN, BOOLEAN, BOOLEAN);
CREATE FUNCTION private.parse_company_filter(
    p_an SMALLINT,
    p_judet TEXT, p_localitate TEXT, p_sector SMALLINT,
    p_caen_code TEXT, p_caen_division TEXT, p_caen_section TEXT, p_caen_revision SMALLINT,
    p_forma_juridica TEXT[],
    p_min_turnover BIGINT, p_max_turnover BIGINT, p_min_employees INTEGER, p_max_employees INTEGER,
    p_profit_only BOOLEAN, p_loss_only BOOLEAN, p_vat_only BOOLEAN, p_active_only BOOLEAN,
    p_foreign_capital BOOLEAN, p_negative_equity BOOLEAN, p_non_vat_only BOOLEAN,
    p_settlement TEXT
)
RETURNS private.company_filter
LANGUAGE plpgsql
STABLE
SET search_path = ''
AS $$
DECLARE
    q private.company_filter;
BEGIN
    q.an := COALESCE(p_an, (SELECT max(an) FROM private.company_filter_years));
    p_judet := NULLIF(p_judet, '');
    p_localitate := NULLIF(private.name_key(p_localitate), '');
    p_settlement := NULLIF(private.name_key(p_settlement), '');
    IF p_judet IS NOT NULL OR p_localitate IS NOT NULL OR p_settlement IS NOT NULL THEN
        SELECT COALESCE(array_agg(id), '{}') INTO q.places
        FROM private.company_places
        WHERE (p_judet IS NULL OR judet = p_judet)
          AND (p_localitate IS NULL OR uat_key = p_localitate)
          AND (p_settlement IS NULL OR settlement_key = p_settlement);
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
    q.foreign_capital := COALESCE(p_foreign_capital, false);
    q.negative_equity := COALESCE(p_negative_equity, false);
    q.non_vat_only := COALESCE(p_non_vat_only, false);
    RETURN q;
END;
$$;

DROP FUNCTION public.filter_companies(TEXT, TEXT, SMALLINT, TEXT, TEXT, TEXT, SMALLINT, TEXT[], BIGINT, BIGINT, INTEGER, INTEGER, BOOLEAN, BOOLEAN, BOOLEAN, BOOLEAN, SMALLINT, BOOLEAN, BOOLEAN, BOOLEAN);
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
    p_active_only BOOLEAN DEFAULT false,
    p_an SMALLINT DEFAULT NULL,
    p_foreign_capital BOOLEAN DEFAULT false,
    p_negative_equity BOOLEAN DEFAULT false,
    p_non_vat_only BOOLEAN DEFAULT false,
    p_settlement TEXT DEFAULT NULL
)
RETURNS JSON
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = ''
SET statement_timeout = '10s'
AS $$
DECLARE
    v_filter private.company_filter := private.parse_company_filter(p_an, p_judet, p_localitate, p_sector,
        p_caen_code, p_caen_division, p_caen_section, p_caen_revision, p_forma_juridica,
        p_min_turnover, p_max_turnover, p_min_employees, p_max_employees, p_profit_only, p_loss_only,
        p_vat_only, p_active_only, p_foreign_capital, p_negative_equity, p_non_vat_only, p_settlement);
    v_result JSON;
BEGIN
    EXECUTE format($query$
        WITH matches AS (
            SELECT f.lon, f.lat, count(*) AS n, sum(f.cifra_afaceri) AS turnover, sum(f.numar_salariati) AS employees,
                   sum(f.rezultat_net) AS net_result, sum(f.datorii) AS debts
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
            'net_result', COALESCE(sum(net_result), 0),
            'debts', COALESCE(sum(debts), 0) * 1000,
            'lon', COALESCE(array_agg(lon_step ORDER BY lon, lat), '{}'),
            'lat', COALESCE(array_agg(lat_step ORDER BY lon, lat), '{}'),
            'n', COALESCE(array_agg(n ORDER BY lon, lat), '{}'))
        FROM steps$query$, private.company_filter_where(v_filter))
    INTO v_result
    USING v_filter;
    RETURN v_result;
END;
$$;

DROP FUNCTION public.businesses_at_location(BIGINT, DOUBLE PRECISION, DOUBLE PRECISION, TEXT, TEXT, SMALLINT, TEXT, TEXT, TEXT, SMALLINT, TEXT[], BIGINT, BIGINT, INTEGER, INTEGER, BOOLEAN, BOOLEAN, BOOLEAN, BOOLEAN, INTEGER, SMALLINT, BOOLEAN, BOOLEAN, BOOLEAN);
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
    dist_meters DOUBLE PRECISION,
    datorii BIGINT,
    capitaluri_negative BOOLEAN,
    active_imobilizate BIGINT,
    active_circulante BIGINT,
    capitaluri_proprii BIGINT,
    venituri_totale BIGINT,
    cheltuieli_totale BIGINT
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
            SELECT c.an_financiar INTO v_filter.an FROM public.companies c WHERE c.cui = p_cui::INTEGER;
            IF NOT FOUND THEN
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
        SELECT c.cui::BIGINT, c.denumire, c.forma_juridica, COALESCE(c.nr_reg_com, ''),
               COALESCE(c.data_inmatriculare::TEXT, ''), COALESCE(c.caen_code, ''),
               COALESCE(rev2.name_ro, ''), COALESCE(rev3.name_ro, ''),
               COALESCE(c.adresa_completa, ''), c.judet, c.localitate, f.cifra_afaceri,
               GREATEST(f.rezultat_net, 0)::BIGINT, GREATEST(-f.rezultat_net, 0)::BIGINT,
               f.numar_salariati, f.an,
               c.anaf_flags, COALESCE(c.anaf_verificat_la::TEXT, ''), COALESCE(c.domiciliu_fiscal, ''),
               0.0::DOUBLE PRECISION,
               CASE WHEN f.an = c.an_financiar THEN COALESCE(c.datorii, 0) ELSE f.datorii * 1000::BIGINT END,
               (f.anaf_flags & 2048) <> 0,
               b.active_imobilizate, b.active_circulante, b.capitaluri_proprii, b.venituri_totale, b.cheltuieli_totale
        FROM private.company_filters f
        JOIN public.companies c ON c.cui = f.cui
        LEFT JOIN public.caen_codes rev2 ON rev2.code = c.caen_code AND rev2.version = 2
        LEFT JOIN public.caen_codes rev3 ON rev3.code = c.caen_code AND rev3.version = 3
        -- The balance sheet is only stored for the company's latest statement.
        LEFT JOIN LATERAL (SELECT c.active_imobilizate, c.active_circulante, c.capitaluri_proprii,
                                  c.venituri_totale, c.cheltuieli_totale
                           WHERE f.an = c.an_financiar) b ON true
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

-- The UATs and the settlements in them whose name has a word starting with the query,
-- those named just so first, then the ones with the most companies. A UAT's namesake
-- settlement is the UAT itself. settlement is '' for a UAT; companies are the latest year's;
-- lon and lat (degrees) are where the map writes the name, 0 when unknown.
CREATE FUNCTION public.search_places(p_query TEXT, p_limit INTEGER DEFAULT 10)
RETURNS TABLE (judet TEXT, uat TEXT, uat_kind SMALLINT, settlement TEXT, companies BIGINT,
               lon DOUBLE PRECISION, lat DOUBLE PRECISION)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = ''
AS $$
    WITH query AS (
        SELECT private.name_key(p_query) AS key
    ), places AS (
        SELECT p.judet, p.uat, p.uat_kind, '' AS settlement, p.uat_key AS key, p.companies, p.uat_lon AS lon, p.uat_lat AS lat
        FROM private.company_places p
        WHERE p.uat <> ''
        UNION ALL
        SELECT p.judet, p.uat, p.uat_kind, p.settlement, p.settlement_key, p.companies, p.lon, p.lat
        FROM private.company_places p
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

-- The place whose name the map writes at p_lon/p_lat: the settlement or UAT of that name
-- nearest to it within 5 km, or, as the map may write another spelling (or the English
-- name), whatever place is written within 1 km of it. A UAT's namesake settlement is
-- written where the UAT is, and is returned rather than the UAT when its companies name it;
-- settlement is '' otherwise. Nothing when no company is in such a place.
CREATE FUNCTION public.locate_place(p_name TEXT, p_lon DOUBLE PRECISION, p_lat DOUBLE PRECISION)
RETURNS TABLE (judet TEXT, uat TEXT, uat_kind SMALLINT, settlement TEXT)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = ''
AS $$
    WITH point AS (
        SELECT round(p_lon * 1000000)::INTEGER AS lon, round(p_lat * 1000000)::INTEGER AS lat,
               cos(radians(p_lat)) AS lon_scale, private.name_key(p_name) AS key
    ), written AS (
        SELECT p.judet, p.uat, p.uat_kind, p.settlement, p.settlement_key AS key, p.lon, p.lat, p.companies
        FROM private.company_places p
        WHERE p.settlement <> '' AND p.lon <> 0
        UNION ALL
        SELECT p.judet, p.uat, p.uat_kind, '', p.uat_key, p.uat_lon, p.uat_lat, p.companies
        FROM private.company_places p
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

-- Supabase's API roles; skipped on a database without them, such as Neon.
DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'anon') THEN
    GRANT EXECUTE ON FUNCTION public.filter_companies(TEXT, TEXT, SMALLINT, TEXT, TEXT, TEXT, SMALLINT, TEXT[], BIGINT, BIGINT, INTEGER, INTEGER, BOOLEAN, BOOLEAN, BOOLEAN, BOOLEAN, SMALLINT, BOOLEAN, BOOLEAN, BOOLEAN, TEXT)
        TO anon, authenticated, service_role;
    GRANT EXECUTE ON FUNCTION public.businesses_at_location(BIGINT, DOUBLE PRECISION, DOUBLE PRECISION, TEXT, TEXT, SMALLINT, TEXT, TEXT, TEXT, SMALLINT, TEXT[], BIGINT, BIGINT, INTEGER, INTEGER, BOOLEAN, BOOLEAN, BOOLEAN, BOOLEAN, INTEGER, SMALLINT, BOOLEAN, BOOLEAN, BOOLEAN, TEXT)
        TO anon, authenticated, service_role;
    GRANT EXECUTE ON FUNCTION public.search_places(TEXT, INTEGER) TO anon, authenticated, service_role;
    GRANT EXECUTE ON FUNCTION public.locate_place(TEXT, DOUBLE PRECISION, DOUBLE PRECISION) TO anon, authenticated, service_role;
  END IF;
END $$;

-- PostgREST reads the functions it serves from its schema cache.
NOTIFY pgrst, 'reload schema';
