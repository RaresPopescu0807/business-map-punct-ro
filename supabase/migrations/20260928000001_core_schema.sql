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

-- 2. Companies table (Core active business register)
CREATE TABLE IF NOT EXISTS public.companies (
    cui BIGINT PRIMARY KEY,
    denumire TEXT NOT NULL,
    nr_reg_com VARCHAR(50),
    euid VARCHAR(50),
    forma_juridica VARCHAR(10) NOT NULL,
    data_inmatriculare DATE,
    stare VARCHAR(50) DEFAULT 'FUNCTIONARE' NOT NULL,
    caen_code VARCHAR(10) REFERENCES public.caen_codes(code) ON DELETE SET NULL,
    
    -- Address and administrative hierarchy
    adresa_completa TEXT,
    judet VARCHAR(50) NOT NULL,
    localitate VARCHAR(100) NOT NULL,
    strada TEXT,
    numar_strada VARCHAR(20),
    bloc VARCHAR(20),
    scara VARCHAR(10),
    etaj VARCHAR(10),
    apartament VARCHAR(10),
    cod_postal VARCHAR(20),
    sector SMALLINT,
    
    -- Spatial coordinates
    latitude DOUBLE PRECISION,
    longitude DOUBLE PRECISION,
    geom geometry(Point, 4326),
    
    -- Financial statements & business metrics (submission year 2025)
    has_financials BOOLEAN DEFAULT FALSE NOT NULL,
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
    an_financiar SMALLINT DEFAULT 2025 NOT NULL,
    
    created_at TIMESTAMPTZ DEFAULT clock_timestamp() NOT NULL,
    updated_at TIMESTAMPTZ DEFAULT clock_timestamp() NOT NULL
);

-- Core indexes for fast filtering and map streaming
CREATE INDEX IF NOT EXISTS idx_companies_geom ON public.companies USING GIST(geom);
CREATE INDEX IF NOT EXISTS idx_companies_caen ON public.companies(caen_code);
CREATE INDEX IF NOT EXISTS idx_companies_judet ON public.companies(judet);
CREATE INDEX IF NOT EXISTS idx_companies_localitate ON public.companies(localitate);
CREATE INDEX IF NOT EXISTS idx_companies_forma_juridica ON public.companies(forma_juridica);
CREATE INDEX IF NOT EXISTS idx_companies_has_financials ON public.companies(has_financials);
CREATE INDEX IF NOT EXISTS idx_companies_salariati ON public.companies(numar_salariati);
CREATE INDEX IF NOT EXISTS idx_companies_cifra_afaceri ON public.companies(cifra_afaceri);
CREATE INDEX IF NOT EXISTS idx_companies_denumire_trgm ON public.companies USING gin (denumire gin_trgm_ops);

-- 3. Multi-year financial history table
CREATE TABLE IF NOT EXISTS public.company_financials_history (
    id BIGSERIAL PRIMARY KEY,
    cui BIGINT NOT NULL REFERENCES public.companies(cui) ON DELETE CASCADE,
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

CREATE INDEX IF NOT EXISTS idx_financials_history_cui ON public.company_financials_history(cui);

-- 4. Spatial lookup RPC function
CREATE OR REPLACE FUNCTION public.businesses_at_location(
    p_lat DOUBLE PRECISION,
    p_lon DOUBLE PRECISION,
    p_radius_meters DOUBLE PRECISION DEFAULT 25.0
)
RETURNS TABLE (
    cui BIGINT,
    denumire TEXT,
    forma_juridica VARCHAR(10),
    nr_reg_com VARCHAR(50),
    data_inmatriculare DATE,
    caen_code VARCHAR(10),
    caen_name TEXT,
    adresa_completa TEXT,
    judet VARCHAR(50),
    localitate VARCHAR(100),
    has_financials BOOLEAN,
    cifra_afaceri BIGINT,
    profit_net BIGINT,
    pierdere_neta BIGINT,
    numar_salariati INTEGER,
    an_financiar SMALLINT,
    dist_meters DOUBLE PRECISION
)
LANGUAGE sql
STABLE
AS $$
    SELECT 
        c.cui,
        c.denumire,
        c.forma_juridica,
        c.nr_reg_com,
        c.data_inmatriculare,
        c.caen_code,
        cn.name_ro AS caen_name,
        c.adresa_completa,
        c.judet,
        c.localitate,
        c.has_financials,
        c.cifra_afaceri,
        c.profit_net,
        c.pierdere_neta,
        c.numar_salariati,
        c.an_financiar,
        ST_Distance(
            c.geom::geography,
            ST_SetSRID(ST_MakePoint(p_lon, p_lat), 4326)::geography
        ) AS dist_meters
    FROM public.companies c
    LEFT JOIN public.caen_codes cn ON c.caen_code = cn.code
    WHERE c.geom IS NOT NULL
      AND ST_DWithin(
          c.geom::geography,
          ST_SetSRID(ST_MakePoint(p_lon, p_lat), 4326)::geography,
          p_radius_meters
      )
    ORDER BY dist_meters ASC
    LIMIT 100;
$$;

-- 5. Fast company search function with trigram similarity
CREATE OR REPLACE FUNCTION public.search_companies(
    p_query TEXT,
    p_limit INT DEFAULT 20
)
RETURNS TABLE (
    cui BIGINT,
    denumire TEXT,
    forma_juridica VARCHAR(10),
    judet VARCHAR(50),
    localitate VARCHAR(100),
    caen_code VARCHAR(10),
    cifra_afaceri BIGINT,
    numar_salariati INTEGER,
    similarity REAL
)
LANGUAGE sql
STABLE
AS $$
    SELECT 
        c.cui,
        c.denumire,
        c.forma_juridica,
        c.judet,
        c.localitate,
        c.caen_code,
        c.cifra_afaceri,
        c.numar_salariati,
        similarity(c.denumire, p_query) AS similarity
    FROM public.companies c
    WHERE c.denumire % p_query OR c.cui::TEXT LIKE p_query || '%'
    ORDER BY similarity DESC, c.cifra_afaceri DESC
    LIMIT p_limit;
$$;

-- 6. Row Level Security (RLS) setup
ALTER TABLE public.caen_codes ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.companies ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.company_financials_history ENABLE ROW LEVEL SECURITY;

CREATE POLICY "Allow public read access to caen_codes" 
    ON public.caen_codes FOR SELECT USING (true);

CREATE POLICY "Allow public read access to companies" 
    ON public.companies FOR SELECT USING (true);

CREATE POLICY "Allow public read access to company_financials_history" 
    ON public.company_financials_history FOR SELECT USING (true);
