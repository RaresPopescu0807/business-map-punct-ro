-- The companies Neon project "Business Map Companies": every company the map shows, with its
-- register details and its latest statement, for the search bar and the popup's details. The
-- map project keeps the per-year copy the map and the filters read (neon/migrations).
--
--   public.companies          loaded by the pipeline (backend/internal/repository/companies.go);
--                             the register address is kept only as adresa_completa
--   search_companies          the search bar
--   company_details           the popup's register details, ANAF status and balance sheet of
--                             the companies the map project's businesses_at_location found

CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE SCHEMA IF NOT EXISTS private;

-- Columns ordered by alignment, so that a row takes as little space as possible.
CREATE TABLE public.companies (
    cifra_afaceri BIGINT NOT NULL DEFAULT 0,
    rezultat_net BIGINT NOT NULL DEFAULT 0,
    active_imobilizate BIGINT,   -- the balance sheet of the latest statement, NULL for 0
    active_circulante BIGINT,
    datorii BIGINT,
    capitaluri_proprii BIGINT,
    venituri_totale BIGINT,
    cheltuieli_totale BIGINT,
    cui INTEGER NOT NULL PRIMARY KEY,
    numar_salariati INTEGER NOT NULL DEFAULT 0,
    latitude INTEGER NOT NULL DEFAULT 0,    -- micro-degrees, 0 when not placed
    longitude INTEGER NOT NULL DEFAULT 0,
    data_inmatriculare DATE,
    anaf_verificat_la DATE,
    sector SMALLINT,
    an_financiar SMALLINT NOT NULL DEFAULT 0,
    geocode_precision SMALLINT NOT NULL DEFAULT 0,
    anaf_flags SMALLINT NOT NULL DEFAULT 0,
    denumire TEXT NOT NULL,
    forma_juridica TEXT NOT NULL,
    caen_code TEXT,
    nr_reg_com TEXT,
    judet TEXT NOT NULL,
    localitate TEXT NOT NULL,
    adresa_completa TEXT,
    domiciliu_fiscal TEXT
);
CREATE INDEX idx_companies_denumire_trgm ON public.companies USING gin (denumire gin_trgm_ops);
-- The web app reads it only through the functions below, which are SECURITY DEFINER.
ALTER TABLE public.companies ENABLE ROW LEVEL SECURITY;

-- The legal forms search_companies leaves out of a name, without their dots.
CREATE FUNCTION private.is_legal_form(p_word TEXT)
RETURNS BOOLEAN
LANGUAGE sql
IMMUTABLE
PARALLEL SAFE
SET search_path = ''
AS $$
    SELECT replace(p_word, '.', '') = ANY ('{sc,srl,srld,sa,pfa,ii,if,snc,scs,sca}')
$$;

-- A case-insensitive regex for a lowercased word of a name, matching it with or without
-- diacritics: 'românia' -> 'rom[aăâ]n[iî][aăâ]'. The trigram index of denumire serves it.
CREATE FUNCTION private.name_word_pattern(p_word TEXT)
RETURNS TEXT
LANGUAGE sql
IMMUTABLE
PARALLEL SAFE
SET search_path = ''
AS $$
    SELECT replace(replace(replace(replace(
               regexp_replace(translate(p_word, 'ăâîșşțţ', 'aaisstt'), '([.^$*+?()\[\]{}|\\])', '\\\1', 'g'),
               'a', '[aăâ]'), 'i', '[iî]'), 's', '[sșş]'), 't', '[tțţ]')
$$;

CREATE FUNCTION public.search_companies(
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
    similarity REAL,
    lat DOUBLE PRECISION,
    lon DOUBLE PRECISION
)
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = ''
AS $$
DECLARE
    -- Lowercased with the uppercase diacritics first, which lower() may leave as they are.
    v_query TEXT := btrim(lower(translate(p_query, 'ĂÂÎȘŞȚŢ', 'ăâîșşțţ')));
    v_cui TEXT := substring(v_query FROM '^(?:ro)?\s*([0-9]{1,9})$');
    v_words TEXT[];
    v_where TEXT;
    v_first TEXT;
BEGIN
    IF v_cui IS NOT NULL THEN
        -- The CUIs that start with the digits lie between them followed by zeros and by nines,
        -- for each number of digits up to 9.
        SELECT string_agg(format('(c.cui >= %s AND c.cui < %s)',
                                 v_cui::BIGINT * power(10, k)::BIGINT, (v_cui::BIGINT + 1) * power(10, k)::BIGINT), ' OR ')
        INTO v_where
        FROM generate_series(0, 9 - length(v_cui)) k;

        RETURN QUERY EXECUTE format($query$
            SELECT c.cui::BIGINT, c.denumire, c.forma_juridica, c.judet, c.localitate, c.caen_code,
                   c.cifra_afaceri, c.numar_salariati, 1.0::REAL,
                   c.latitude / 1e6::DOUBLE PRECISION, c.longitude / 1e6::DOUBLE PRECISION
            FROM public.companies c
            WHERE %s
            ORDER BY (c.cui = %s) DESC, c.cifra_afaceri DESC
            LIMIT %s$query$, v_where, v_cui::BIGINT, p_limit);
        RETURN;
    END IF;

    -- The words, without the punctuation around them, and without the legal form unless
    -- the query is nothing else.
    SELECT array_agg(w) INTO v_words
    FROM regexp_split_to_table(v_query, '\s+') AS t(word),
         btrim(word, '.,;:"''()!?') AS w
    WHERE w <> '';
    IF v_words IS NULL THEN
        RETURN;
    END IF;
    IF EXISTS (SELECT FROM unnest(v_words) w WHERE NOT private.is_legal_form(w)) THEN
        SELECT array_agg(w) INTO v_words FROM unnest(v_words) w WHERE NOT private.is_legal_form(w);
    END IF;

    SELECT string_agg(format('c.denumire ~* %L', private.name_word_pattern(w)), ' AND ')
    INTO v_where
    FROM unnest(v_words) w;
    v_first := '^' || private.name_word_pattern(v_words[1]);

    -- Names that start with the first word first.
    RETURN QUERY EXECUTE format($query$
        SELECT c.cui::BIGINT, c.denumire, c.forma_juridica, c.judet, c.localitate, c.caen_code,
               c.cifra_afaceri, c.numar_salariati,
               CASE WHEN c.denumire ~* %1$L THEN 1.0::REAL ELSE 0.8::REAL END,
               c.latitude / 1e6::DOUBLE PRECISION, c.longitude / 1e6::DOUBLE PRECISION
        FROM public.companies c
        WHERE %2$s
        ORDER BY (c.denumire ~* %1$L) DESC, c.cifra_afaceri DESC
        LIMIT %3$s$query$, v_first, v_where, p_limit);
END;
$$;

-- The details of the companies p_cuis that the map project does not keep. The popup joins
-- them to the rows of businesses_at_location; the balance sheet and the exact debts are the
-- latest statement's (an_financiar).
CREATE FUNCTION public.company_details(p_cuis BIGINT[])
RETURNS TABLE (
    cui BIGINT,
    denumire TEXT,
    nr_reg_com TEXT,
    data_inmatriculare TEXT,
    adresa_completa TEXT,
    judet TEXT,
    localitate TEXT,
    anaf_flags SMALLINT,
    anaf_verificat_la TEXT,
    domiciliu_fiscal TEXT,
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
    SELECT c.cui::BIGINT, c.denumire, COALESCE(c.nr_reg_com, ''), COALESCE(c.data_inmatriculare::TEXT, ''),
           COALESCE(c.adresa_completa, ''), c.judet, c.localitate,
           c.anaf_flags, COALESCE(c.anaf_verificat_la::TEXT, ''), COALESCE(c.domiciliu_fiscal, ''),
           c.an_financiar, COALESCE(c.datorii, 0),
           c.active_imobilizate, c.active_circulante, c.capitaluri_proprii, c.venituri_totale, c.cheltuieli_totale
    FROM public.companies c
    -- At most the 250 companies of a popup.
    WHERE c.cui = ANY ((p_cuis[1:250])::INTEGER[]);
$$;

-- PostgREST reads the functions it serves from its schema cache.
NOTIFY pgrst, 'reload schema';
