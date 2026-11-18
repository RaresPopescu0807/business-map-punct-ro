-- ============================================================================
-- 20260928000001_core_schema.sql (Consolidated Baseline Schema)
-- ============================================================================

-- Extensions
CREATE EXTENSION IF NOT EXISTS postgis;
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- 1. Nomenclature: CAEN classification
CREATE TABLE IF NOT EXISTS public.caen_codes (
    code VARCHAR(10) PRIMARY KEY,
    section_code VARCHAR(2) NOT NULL,
    section_name TEXT NOT NULL,
    division_code VARCHAR(2) NOT NULL,
    division_name TEXT NOT NULL,
    group_code VARCHAR(3) NOT NULL,
    group_name TEXT NOT NULL,
    name_ro TEXT NOT NULL,
    version SMALLINT DEFAULT 2 NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_caen_codes_section ON public.caen_codes(section_code);
CREATE INDEX IF NOT EXISTS idx_caen_codes_division ON public.caen_codes(division_code);

-- 2. Companies table (Core active business register - Optimal Byte Alignment)
CREATE TABLE IF NOT EXISTS public.companies (
    -- 8-byte aligned columns
    cifra_afaceri BIGINT NOT NULL DEFAULT 0,
    rezultat_net BIGINT NOT NULL DEFAULT 0,

    -- 4-byte aligned columns
    cui INTEGER NOT NULL PRIMARY KEY,
    numar_salariati INTEGER NOT NULL DEFAULT 0,
    latitude INTEGER NOT NULL DEFAULT 0,
    longitude INTEGER NOT NULL DEFAULT 0,
    data_inmatriculare DATE,

    -- 2-byte aligned columns
    sector SMALLINT,
    an_financiar SMALLINT NOT NULL DEFAULT 0,

    -- 1-byte aligned columns
    has_financials BOOLEAN NOT NULL DEFAULT false,

    -- Text / varlena columns
    denumire TEXT NOT NULL,
    forma_juridica TEXT NOT NULL,
    caen_code TEXT,
    nr_reg_com TEXT,
    judet TEXT NOT NULL,
    localitate TEXT NOT NULL,
    adresa_completa TEXT,
    strada TEXT,
    numar_strada TEXT,
    bloc TEXT,
    scara TEXT,
    etaj TEXT,
    apartament TEXT,
    cod_postal TEXT
);

-- Core indexes for spatial queries, filtering, and text search
CREATE INDEX IF NOT EXISTS idx_companies_lat_lon ON public.companies (latitude, longitude) WHERE (latitude <> 0);
CREATE INDEX IF NOT EXISTS idx_companies_caen ON public.companies (caen_code);
CREATE INDEX IF NOT EXISTS idx_companies_judet ON public.companies (judet);
CREATE INDEX IF NOT EXISTS idx_companies_forma_juridica ON public.companies (forma_juridica);
CREATE INDEX IF NOT EXISTS idx_companies_salariati ON public.companies (numar_salariati);
CREATE INDEX IF NOT EXISTS idx_companies_cifra_afaceri ON public.companies (cifra_afaceri);
CREATE INDEX IF NOT EXISTS idx_companies_address ON public.companies (localitate, strada, numar_strada);
CREATE INDEX IF NOT EXISTS idx_companies_denumire_trgm ON public.companies USING gin (denumire gin_trgm_ops);

-- 3. Multi-year financial history table
CREATE TABLE IF NOT EXISTS public.company_financials_history (
    id BIGSERIAL PRIMARY KEY,
    cui BIGINT NOT NULL,
    an SMALLINT NOT NULL,
    caen_code VARCHAR(10),
    cifra_afaceri BIGINT DEFAULT 0 NOT NULL,
    venituri_totale BIGINT DEFAULT 0 NOT NULL,
    cheltuieli_totale BIGINT DEFAULT 0 NOT NULL,
    profit_net BIGINT DEFAULT 0 NOT NULL,
    pierdere_neta BIGINT DEFAULT 0 NOT NULL,
    numar_salariati INTEGER DEFAULT 0 NOT NULL,
    active_imobilizate BIGINT DEFAULT 0 NOT NULL,
    active_circulante BIGINT DEFAULT 0 NOT NULL,
    stocuri BIGINT DEFAULT 0 NOT NULL,
    creante BIGINT DEFAULT 0 NOT NULL,
    datorii BIGINT DEFAULT 0 NOT NULL,
    capitaluri BIGINT DEFAULT 0 NOT NULL,
    created_at TIMESTAMPTZ DEFAULT clock_timestamp() NOT NULL,
    CONSTRAINT uq_company_financials_cui_an UNIQUE (cui, an)
);

-- 4. RPC Functions

-- Multi-business accurate location RPC (sorted strictly by revenue)
CREATE OR REPLACE FUNCTION public.businesses_at_location(
    p_cui BIGINT DEFAULT 0,
    p_lat DOUBLE PRECISION DEFAULT 0,
    p_lon DOUBLE PRECISION DEFAULT 0
)
RETURNS TABLE (
    cui BIGINT,
    denumire TEXT,
    forma_juridica TEXT,
    nr_reg_com TEXT,
    data_inmatriculare TEXT,
    caen_code TEXT,
    caen_name TEXT,
    adresa_completa TEXT,
    judet TEXT,
    localitate TEXT,
    has_financials BOOLEAN,
    cifra_afaceri BIGINT,
    profit_net BIGINT,
    pierdere_neta BIGINT,
    numar_salariati INTEGER,
    an_financiar SMALLINT,
    dist_meters DOUBLE PRECISION
)
LANGUAGE plpgsql
SECURITY DEFINER
STABLE
AS $$
DECLARE
    v_lat INTEGER;
    v_lon INTEGER;
BEGIN
    -- Case 1: p_cui is provided
    IF p_cui IS NOT NULL AND p_cui > 0 THEN
        SELECT c.latitude, c.longitude
        INTO v_lat, v_lon
        FROM public.companies c
        WHERE c.cui = p_cui::INTEGER;

        IF FOUND AND v_lat IS NOT NULL AND v_lat != 0 THEN
            RETURN QUERY
            SELECT 
                c.cui::BIGINT,
                c.denumire,
                c.forma_juridica,
                COALESCE(c.nr_reg_com, ''),
                COALESCE(c.data_inmatriculare::text, ''),
                COALESCE(c.caen_code, ''),
                COALESCE(cn.name_ro, ''),
                COALESCE(c.adresa_completa, ''),
                c.judet,
                c.localitate,
                c.has_financials,
                c.cifra_afaceri,
                GREATEST(c.rezultat_net, 0)::BIGINT AS profit_net,
                GREATEST(-c.rezultat_net, 0)::BIGINT AS pierdere_neta,
                c.numar_salariati,
                c.an_financiar,
                0.0::DOUBLE PRECISION AS dist_meters
            FROM public.companies c
            LEFT JOIN public.caen_codes cn ON c.caen_code = cn.code
            WHERE c.latitude BETWEEN (v_lat - 8) AND (v_lat + 8)
              AND c.longitude BETWEEN (v_lon - 8) AND (v_lon + 8)
            ORDER BY c.cifra_afaceri DESC, c.numar_salariati DESC, c.cui ASC
            LIMIT 250;
            RETURN;
        END IF;

        -- Fallback: company exists but coordinates are 0
        RETURN QUERY
        SELECT 
            c.cui::BIGINT,
            c.denumire,
            c.forma_juridica,
            COALESCE(c.nr_reg_com, ''),
            COALESCE(c.data_inmatriculare::text, ''),
            COALESCE(c.caen_code, ''),
            COALESCE(cn.name_ro, ''),
            COALESCE(c.adresa_completa, ''),
            c.judet,
            c.localitate,
            c.has_financials,
            c.cifra_afaceri,
            GREATEST(c.rezultat_net, 0)::BIGINT AS profit_net,
            GREATEST(-c.rezultat_net, 0)::BIGINT AS pierdere_neta,
            c.numar_salariati,
            c.an_financiar,
            0.0::DOUBLE PRECISION AS dist_meters
        FROM public.companies c
        LEFT JOIN public.caen_codes cn ON c.caen_code = cn.code
        WHERE c.cui = p_cui::INTEGER;
        RETURN;
    END IF;

    -- Case 2: Only coordinates provided (p_cui is 0 or null)
    IF p_lat IS NOT NULL AND p_lat != 0 THEN
        v_lat := ROUND(p_lat * 1000000)::INTEGER;
        v_lon := ROUND(p_lon * 1000000)::INTEGER;
        RETURN QUERY
        SELECT 
            c.cui::BIGINT,
            c.denumire,
            c.forma_juridica,
            COALESCE(c.nr_reg_com, ''),
            COALESCE(c.data_inmatriculare::text, ''),
            COALESCE(c.caen_code, ''),
            COALESCE(cn.name_ro, ''),
            COALESCE(c.adresa_completa, ''),
            c.judet,
            c.localitate,
            c.has_financials,
            c.cifra_afaceri,
            GREATEST(c.rezultat_net, 0)::BIGINT AS profit_net,
            GREATEST(-c.rezultat_net, 0)::BIGINT AS pierdere_neta,
            c.numar_salariati,
            c.an_financiar,
            0.0::DOUBLE PRECISION AS dist_meters
        FROM public.companies c
        LEFT JOIN public.caen_codes cn ON c.caen_code = cn.code
        WHERE c.latitude BETWEEN (v_lat - 8) AND (v_lat + 8)
          AND c.longitude BETWEEN (v_lon - 8) AND (v_lon + 8)
        ORDER BY c.cifra_afaceri DESC, c.numar_salariati DESC, c.cui ASC
        LIMIT 250;
        RETURN;
    END IF;
END;
$$;

-- Supabase's API roles; skipped on a database without them, such as Neon.
DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'anon') THEN
    GRANT EXECUTE ON FUNCTION public.businesses_at_location(BIGINT, DOUBLE PRECISION, DOUBLE PRECISION) TO anon, authenticated, service_role;
  END IF;
END $$;

-- Fast prefix & trigram company search RPC
CREATE OR REPLACE FUNCTION public.search_companies(
    p_query TEXT,
    p_limit INT DEFAULT 20
)
RETURNS TABLE (
    cui BIGINT,
    denumire TEXT,
    forma_juridica TEXT,
    judet TEXT,
    localitate TEXT,
    caen_code TEXT,
    cifra_afaceri BIGINT,
    numar_salariati INTEGER,
    similarity REAL
)
LANGUAGE plpgsql
SECURITY DEFINER
STABLE
AS $$
DECLARE
    v_clean TEXT := trim(p_query);
    v_is_numeric BOOLEAN := (v_clean ~ '^[0-9]+$');
BEGIN
    IF v_is_numeric THEN
        RETURN QUERY
        SELECT 
            c.cui::BIGINT,
            c.denumire,
            c.forma_juridica,
            c.judet,
            c.localitate,
            c.caen_code,
            c.cifra_afaceri,
            c.numar_salariati,
            1.0::REAL AS similarity
        FROM public.companies c
        WHERE c.cui::text LIKE v_clean || '%'
        ORDER BY c.cifra_afaceri DESC
        LIMIT p_limit;
        RETURN;
    ELSE
        RETURN QUERY
        SELECT 
            c.cui::BIGINT,
            c.denumire,
            c.forma_juridica,
            c.judet,
            c.localitate,
            c.caen_code,
            c.cifra_afaceri,
            c.numar_salariati,
            CASE 
                WHEN c.denumire ILIKE v_clean || '%' THEN 1.0::REAL 
                ELSE 0.8::REAL 
            END AS similarity
        FROM public.companies c
        WHERE c.denumire ILIKE '%' || v_clean || '%'
        ORDER BY (c.denumire ILIKE v_clean || '%') DESC, c.cifra_afaceri DESC
        LIMIT p_limit;
        RETURN;
    END IF;
END;
$$;

-- Supabase's API roles; skipped on a database without them, such as Neon.
DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'anon') THEN
    GRANT EXECUTE ON FUNCTION public.search_companies(TEXT, INT) TO anon, authenticated, service_role;
  END IF;
END $$;
