-- The companies as they were in each year the map shows:
--
--   public.companies.ani      the years the company is on the map, a bit per year:
--                             1 << (an - 2021)
--   public.companies          domiciliu_fiscal dropped: the popup shows one address, the year's
--   public.company_years      the name and the seat at the end of each past year in which either
--                             differed from today's (NULL for the one that did not), loaded by the
--                             pipeline (backend/internal/repository/company_years.go)
--   search_companies          takes the year, p_an; finds only the companies on its map, by
--                             today's name or a past one, and returns JSON: the companies with
--                             their name in the year and their other names, and how many match
--                             only in other years
--   company_details           takes the year: the name and the seat then, and the other names
--
-- Run `pipeline import` afterwards: until then no company has a year, and search finds none.

ALTER TABLE public.companies
    ADD COLUMN ani SMALLINT NOT NULL DEFAULT 0,
    DROP COLUMN domiciliu_fiscal;

CREATE TABLE public.company_years (
    cui INTEGER NOT NULL,
    an SMALLINT NOT NULL,
    denumire TEXT,
    adresa_completa TEXT,
    PRIMARY KEY (cui, an)
);
CREATE INDEX idx_company_years_denumire_trgm ON public.company_years USING gin (denumire gin_trgm_ops)
    WHERE denumire IS NOT NULL;
-- The web app reads it only through the functions below, which are SECURITY DEFINER.
ALTER TABLE public.company_years ENABLE ROW LEVEL SECURITY;

-- The company's names other than p_shown, with the years it had each, oldest first:
-- [{"denumire": "ALFA SRL", "ani": [2021, 2022]}]. Today's name, p_denumire, when no year on
-- the map has it, comes last, without years.
CREATE FUNCTION private.other_names(p_cui INTEGER, p_ani SMALLINT, p_denumire TEXT, p_shown TEXT)
RETURNS JSONB
LANGUAGE sql
STABLE
SET search_path = ''
AS $$
    WITH years AS (
        SELECT COALESCE(y.denumire, p_denumire) AS denumire, a.an
        FROM generate_series(2021, 2035) a(an)
        LEFT JOIN public.company_years y ON y.cui = p_cui AND y.an = a.an
        WHERE p_ani & (1 << (a.an - 2021)) <> 0
    ), names AS (
        SELECT denumire, array_agg(an ORDER BY an) AS ani FROM years GROUP BY denumire
        UNION ALL
        SELECT p_denumire, '{}'::INTEGER[] WHERE NOT EXISTS (SELECT FROM years WHERE denumire = p_denumire)
    )
    SELECT COALESCE(jsonb_agg(jsonb_build_object('denumire', denumire, 'ani', ani) ORDER BY ani[1] NULLS LAST), '[]')
    FROM names
    WHERE denumire <> p_shown
$$;

-- The companies whose name, today or in a past year, has every word of the query, or whose
-- CUI starts with it: the first p_limit of those on the map in p_an (any year when NULL), those
-- with a name starting with the first word (or the very CUI) first, then the largest. Each
-- has its name in p_an and its other names; alti_ani counts the matches only in other years.
-- The web app adds the year's turnover and place from the map project's companies_in_year.
DROP FUNCTION public.search_companies(TEXT, INT);
CREATE FUNCTION public.search_companies(
    p_query TEXT,
    p_limit INT DEFAULT 20,
    p_an SMALLINT DEFAULT NULL
)
RETURNS JSON
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = ''
AS $$
DECLARE
    -- Lowercased with the uppercase diacritics first, which lower() may leave as they are.
    v_query TEXT := btrim(lower(translate(p_query, 'ĂÂÎȘŞȚŢ', 'ăâîșşțţ')));
    v_cui TEXT := substring(v_query FROM '^(?:ro)?\s*([0-9]{1,9})$');
    v_in_year TEXT := CASE WHEN p_an IS NULL THEN 'true' ELSE format('(ani & %s) <> 0', 1 << (p_an - 2021)) END;
    v_words TEXT[];
    v_first TEXT;
    v_found TEXT; -- a query of the companies found: cui, whether it ranks first (starts), ani, cifra_afaceri
    v_limit INT := LEAST(GREATEST(COALESCE(p_limit, 20), 1), 50);
    v_result JSON;
BEGIN
    IF v_cui IS NOT NULL THEN
        -- The CUIs that start with the digits lie between them followed by zeros and by nines,
        -- for each number of digits up to 9.
        SELECT format('SELECT c.cui, c.cui = %s AS starts, c.ani, c.cifra_afaceri FROM public.companies c WHERE %s', v_cui::BIGINT,
                      string_agg(format('(c.cui >= %s AND c.cui < %s)',
                                        v_cui::BIGINT * power(10, k)::BIGINT, (v_cui::BIGINT + 1) * power(10, k)::BIGINT), ' OR '))
        INTO v_found
        FROM generate_series(0, 9 - length(v_cui)) k;
    ELSE
        -- The words, without the punctuation around them, and without the legal form unless
        -- the query is nothing else.
        SELECT array_agg(w) INTO v_words
        FROM regexp_split_to_table(v_query, '\s+') AS t(word),
             btrim(word, '.,;:"''()!?') AS w
        WHERE w <> '';
        IF v_words IS NULL THEN
            RETURN json_build_object('companies', '[]'::JSON, 'alti_ani', 0);
        END IF;
        IF EXISTS (SELECT FROM unnest(v_words) w WHERE NOT private.is_legal_form(w)) THEN
            SELECT array_agg(w) INTO v_words FROM unnest(v_words) w WHERE NOT private.is_legal_form(w);
        END IF;

        -- Today's names and the past ones, each with every word.
        v_first := '^' || private.name_word_pattern(v_words[1]);
        SELECT format('SELECT c.cui, c.denumire ~* %3$L AS starts, c.ani, c.cifra_afaceri FROM public.companies c WHERE %1$s
                       UNION ALL
                       SELECT c.cui, y.denumire ~* %3$L, c.ani, c.cifra_afaceri
                       FROM public.company_years y JOIN public.companies c ON c.cui = y.cui WHERE %2$s',
                      string_agg(format('c.denumire ~* %L', private.name_word_pattern(w)), ' AND '),
                      string_agg(format('y.denumire ~* %L', private.name_word_pattern(w)), ' AND '),
                      v_first)
        INTO v_found
        FROM unnest(v_words) w;
    END IF;

    EXECUTE format($query$
        WITH matches AS (
            SELECT cui, bool_or(starts) AS starts, cifra_afaceri, %2$s AS in_year
            FROM (%1$s) found
            GROUP BY cui, ani, cifra_afaceri
        ), shown AS (
            SELECT c.*, m.starts, COALESCE(y.denumire, c.denumire) AS year_name
            FROM (SELECT * FROM matches WHERE in_year ORDER BY starts DESC, cifra_afaceri DESC LIMIT %4$s) m
            JOIN public.companies c ON c.cui = m.cui
            LEFT JOIN public.company_years y ON y.cui = m.cui AND y.an = %3$L
        )
        SELECT json_build_object(
            'companies', COALESCE((
                SELECT json_agg(json_build_object(
                    'cui', s.cui, 'denumire', s.year_name,
                    'alte_denumiri', private.other_names(s.cui, s.ani, s.denumire, s.year_name),
                    'forma_juridica', s.forma_juridica, 'judet', s.judet, 'localitate', s.localitate,
                    'caen_code', s.caen_code, 'cifra_afaceri', s.cifra_afaceri, 'numar_salariati', s.numar_salariati,
                    'similarity', CASE WHEN s.starts THEN 1.0 ELSE 0.8 END)
                    ORDER BY s.starts DESC, s.cifra_afaceri DESC)
                FROM shown s), '[]'::JSON),
            'alti_ani', (SELECT count(*) FROM matches WHERE NOT in_year))$query$,
        v_found, v_in_year, p_an, v_limit)
    INTO v_result;
    RETURN v_result;
END;
$$;

-- The details of the companies p_cuis that the map project does not keep, in the year p_an
-- (today when NULL): the name and the seat then, and the other names. The popup joins them to
-- the rows of businesses_at_location; the balance sheet and the exact debts are the latest
-- statement's (an_financiar).
DROP FUNCTION public.company_details(BIGINT[]);
CREATE FUNCTION public.company_details(p_cuis BIGINT[], p_an SMALLINT DEFAULT NULL)
RETURNS TABLE (
    cui BIGINT,
    denumire TEXT,
    alte_denumiri JSONB,
    nr_reg_com TEXT,
    data_inmatriculare TEXT,
    adresa_completa TEXT,
    judet TEXT,
    localitate TEXT,
    anaf_verificat_la TEXT,
    an_financiar SMALLINT,
    datorii BIGINT,
    active_imobilizate BIGINT,
    active_circulante BIGINT,
    capitaluri_proprii BIGINT,
    venituri_totale BIGINT,
    cheltuieli_totale BIGINT
)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = ''
AS $$
    SELECT c.cui::BIGINT, COALESCE(y.denumire, c.denumire),
           private.other_names(c.cui, c.ani, c.denumire, COALESCE(y.denumire, c.denumire)),
           COALESCE(c.nr_reg_com, ''), COALESCE(c.data_inmatriculare::TEXT, ''),
           COALESCE(y.adresa_completa, c.adresa_completa, ''), c.judet, c.localitate,
           COALESCE(c.anaf_verificat_la::TEXT, ''), c.an_financiar, COALESCE(c.datorii, 0),
           c.active_imobilizate, c.active_circulante, c.capitaluri_proprii, c.venituri_totale, c.cheltuieli_totale
    FROM public.companies c
    LEFT JOIN public.company_years y ON y.cui = c.cui AND y.an = p_an
    -- At most the 250 companies of a popup.
    WHERE c.cui = ANY ((p_cuis[1:250])::INTEGER[]);
$$;

-- PostgREST reads the functions it serves from its schema cache.
NOTIFY pgrst, 'reload schema';
