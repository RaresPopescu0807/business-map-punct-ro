-- The map filter and the CSV export, called by the web app directly (they used to be the
-- Go API's /api/v1/filter and /api/v1/export). Both take the same optional filter; a NULL
-- or empty parameter does not filter:
--
--   p_judet            county as spelled in the register ('Timiş', 'Bucureşti')
--   p_localitate       locality
--   p_sector           Bucharest sector, 1-6
--   p_caen_code        CAEN class ('6201'); takes precedence over division and section
--   p_caen_division    CAEN division ('62'); takes precedence over section
--   p_caen_section     CAEN section ('J')
--   p_forma_juridica   legal forms (['SRL', 'SA'])
--   p_has_financials   only companies with (true) or without (false) a statement
--   p_min_turnover, p_max_turnover     bounds in RON, 0 does not filter
--   p_min_employees    0 does not filter
--   p_max_employees    0 is a bound: companies without employees
--   p_profit_only, p_loss_only
--
-- They return a single value, an array or a CSV text, because PostgREST caps the rows a
-- set-returning function may return (max_rows).

-- Helpers the two functions share; the private schema is not exposed through the API.
CREATE SCHEMA IF NOT EXISTS private;

-- The WHERE clause of a filter, empty when nothing is filtered. It refers to the
-- parameters as $1-$12 in the order above (the last two need none), to companies as c
-- and to caen_codes as cn.
CREATE OR REPLACE FUNCTION private.company_filter_where(
    p_judet TEXT, p_localitate TEXT, p_sector SMALLINT,
    p_caen_code TEXT, p_caen_division TEXT, p_caen_section TEXT,
    p_forma_juridica TEXT[], p_has_financials BOOLEAN,
    p_min_turnover BIGINT, p_max_turnover BIGINT, p_min_employees INTEGER, p_max_employees INTEGER,
    p_profit_only BOOLEAN, p_loss_only BOOLEAN
)
RETURNS TEXT
LANGUAGE plpgsql
IMMUTABLE
SET search_path = ''
AS $$
DECLARE
    v_conditions TEXT[] := '{}';
BEGIN
    IF NULLIF(p_judet, '') IS NOT NULL THEN
        v_conditions := array_append(v_conditions, 'c.judet = $1');
    END IF;
    IF NULLIF(p_localitate, '') IS NOT NULL THEN
        v_conditions := array_append(v_conditions, 'c.localitate = $2');
    END IF;
    IF p_sector BETWEEN 1 AND 6 THEN
        v_conditions := array_append(v_conditions, 'c.sector = $3');
    END IF;
    IF NULLIF(p_caen_code, '') IS NOT NULL THEN
        v_conditions := array_append(v_conditions, 'c.caen_code = $4');
    ELSIF NULLIF(p_caen_division, '') IS NOT NULL THEN
        v_conditions := array_append(v_conditions, 'LEFT(c.caen_code, 2) = $5');
    ELSIF NULLIF(p_caen_section, '') IS NOT NULL THEN
        v_conditions := array_append(v_conditions, 'cn.section_code = $6');
    END IF;
    IF cardinality(p_forma_juridica) > 0 THEN
        v_conditions := array_append(v_conditions, 'c.forma_juridica = ANY($7)');
    END IF;
    IF p_has_financials IS NOT NULL THEN
        v_conditions := array_append(v_conditions, 'c.has_financials = $8');
    END IF;
    IF p_min_turnover > 0 THEN
        v_conditions := array_append(v_conditions, 'c.cifra_afaceri >= $9');
    END IF;
    IF p_max_turnover > 0 THEN
        v_conditions := array_append(v_conditions, 'c.cifra_afaceri <= $10');
    END IF;
    IF p_min_employees > 0 THEN
        v_conditions := array_append(v_conditions, 'c.numar_salariati >= $11');
    END IF;
    IF p_max_employees >= 0 THEN
        v_conditions := array_append(v_conditions, 'c.numar_salariati <= $12');
    END IF;
    IF p_profit_only THEN
        v_conditions := array_append(v_conditions, 'c.rezultat_net > 0');
    END IF;
    IF p_loss_only THEN
        v_conditions := array_append(v_conditions, 'c.rezultat_net < 0');
    END IF;
    IF cardinality(v_conditions) = 0 THEN
        RETURN '';
    END IF;
    RETURN 'WHERE ' || array_to_string(v_conditions, ' AND ');
END;
$$;

-- A CSV field, quoted when it holds a separator, a quote, a line break or leading space.
CREATE OR REPLACE FUNCTION private.csv_field(p_value TEXT)
RETURNS TEXT
LANGUAGE sql
IMMUTABLE
SET search_path = ''
AS $$
    SELECT CASE WHEN p_value ~ '[",\r\n]' OR p_value ~ '^\s'
                THEN '"' || replace(p_value, '"', '""') || '"'
                ELSE p_value END;
$$;

-- The CUIs of the matching companies, largest turnover first, at most 200,000.
CREATE OR REPLACE FUNCTION public.filter_companies(
    p_judet TEXT DEFAULT NULL,
    p_localitate TEXT DEFAULT NULL,
    p_sector SMALLINT DEFAULT NULL,
    p_caen_code TEXT DEFAULT NULL,
    p_caen_division TEXT DEFAULT NULL,
    p_caen_section TEXT DEFAULT NULL,
    p_forma_juridica TEXT[] DEFAULT NULL,
    p_has_financials BOOLEAN DEFAULT NULL,
    p_min_turnover BIGINT DEFAULT NULL,
    p_max_turnover BIGINT DEFAULT NULL,
    p_min_employees INTEGER DEFAULT NULL,
    p_max_employees INTEGER DEFAULT NULL,
    p_profit_only BOOLEAN DEFAULT false,
    p_loss_only BOOLEAN DEFAULT false
)
RETURNS INTEGER[]
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = ''
AS $$
DECLARE
    v_join TEXT := '';
    v_cuis INTEGER[];
BEGIN
    -- caen_codes is only needed to filter by section.
    IF NULLIF(p_caen_code, '') IS NULL AND NULLIF(p_caen_division, '') IS NULL AND NULLIF(p_caen_section, '') IS NOT NULL THEN
        v_join := 'LEFT JOIN public.caen_codes cn ON c.caen_code = cn.code';
    END IF;
    EXECUTE format(
        'SELECT COALESCE(array_agg(f.cui ORDER BY f.cifra_afaceri DESC), ''{}'') FROM (
             SELECT c.cui, c.cifra_afaceri FROM public.companies c %s %s
             ORDER BY c.cifra_afaceri DESC LIMIT 200000) f',
        v_join,
        private.company_filter_where(p_judet, p_localitate, p_sector, p_caen_code, p_caen_division, p_caen_section,
            p_forma_juridica, p_has_financials, p_min_turnover, p_max_turnover, p_min_employees, p_max_employees,
            p_profit_only, p_loss_only))
    INTO v_cuis
    USING p_judet, p_localitate, p_sector, p_caen_code, p_caen_division, p_caen_section,
        p_forma_juridica, p_has_financials, p_min_turnover, p_max_turnover, p_min_employees, p_max_employees;
    RETURN v_cuis;
END;
$$;

-- The matching companies as CSV, largest turnover first, at most 50,000.
CREATE OR REPLACE FUNCTION public.export_companies(
    p_judet TEXT DEFAULT NULL,
    p_localitate TEXT DEFAULT NULL,
    p_sector SMALLINT DEFAULT NULL,
    p_caen_code TEXT DEFAULT NULL,
    p_caen_division TEXT DEFAULT NULL,
    p_caen_section TEXT DEFAULT NULL,
    p_forma_juridica TEXT[] DEFAULT NULL,
    p_has_financials BOOLEAN DEFAULT NULL,
    p_min_turnover BIGINT DEFAULT NULL,
    p_max_turnover BIGINT DEFAULT NULL,
    p_min_employees INTEGER DEFAULT NULL,
    p_max_employees INTEGER DEFAULT NULL,
    p_profit_only BOOLEAN DEFAULT false,
    p_loss_only BOOLEAN DEFAULT false
)
RETURNS TEXT
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = ''
AS $$
DECLARE
    v_csv TEXT;
BEGIN
    EXECUTE format(
        'SELECT COALESCE(string_agg(concat_ws('','',
                    e.cui, private.csv_field(e.denumire), private.csv_field(e.forma_juridica),
                    private.csv_field(e.nr_reg_com), private.csv_field(e.judet), private.csv_field(e.localitate),
                    private.csv_field(e.adresa_completa), private.csv_field(e.caen_code), private.csv_field(e.caen_name),
                    e.cifra_afaceri, e.profit_net, e.pierdere_neta, e.numar_salariati) || E''\n'', ''''
                ORDER BY e.cifra_afaceri DESC), '''')
         FROM (
             SELECT c.cui, c.denumire, c.forma_juridica, COALESCE(c.nr_reg_com, '''') AS nr_reg_com,
                    c.judet, c.localitate, COALESCE(c.adresa_completa, '''') AS adresa_completa,
                    COALESCE(c.caen_code, '''') AS caen_code, COALESCE(cn.name_ro, '''') AS caen_name,
                    c.cifra_afaceri, GREATEST(c.rezultat_net, 0) AS profit_net,
                    GREATEST(-c.rezultat_net, 0) AS pierdere_neta, c.numar_salariati
             FROM public.companies c
             LEFT JOIN public.caen_codes cn ON c.caen_code = cn.code
             %s
             ORDER BY c.cifra_afaceri DESC LIMIT 50000) e',
        private.company_filter_where(p_judet, p_localitate, p_sector, p_caen_code, p_caen_division, p_caen_section,
            p_forma_juridica, p_has_financials, p_min_turnover, p_max_turnover, p_min_employees, p_max_employees,
            p_profit_only, p_loss_only))
    INTO v_csv
    USING p_judet, p_localitate, p_sector, p_caen_code, p_caen_division, p_caen_section,
        p_forma_juridica, p_has_financials, p_min_turnover, p_max_turnover, p_min_employees, p_max_employees;
    RETURN 'CUI,Denumire,Forma Juridica,Nr Reg Com,Judet,Localitate,Adresa Completa,Cod CAEN,Denumire CAEN,'
        || 'Cifra Afaceri (RON),Profit Net (RON),Pierdere Neta (RON),Numar Salariati' || E'\n' || v_csv;
END;
$$;

-- Supabase's API roles; skipped on a database without them, such as Neon.
DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'anon') THEN
    GRANT EXECUTE ON FUNCTION public.filter_companies(TEXT, TEXT, SMALLINT, TEXT, TEXT, TEXT, TEXT[], BOOLEAN, BIGINT, BIGINT, INTEGER, INTEGER, BOOLEAN, BOOLEAN)
        TO anon, authenticated, service_role;
    GRANT EXECUTE ON FUNCTION public.export_companies(TEXT, TEXT, SMALLINT, TEXT, TEXT, TEXT, TEXT[], BOOLEAN, BIGINT, BIGINT, INTEGER, INTEGER, BOOLEAN, BOOLEAN)
        TO anon, authenticated, service_role;
  END IF;
END $$;
