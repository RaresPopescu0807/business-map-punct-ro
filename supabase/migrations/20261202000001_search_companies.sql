-- search_companies, the search bar's, finds more of what people type, and a CUI at once:
--
--   a CUI    with or without RO (a VAT code): the CUI itself first, then the CUIs that start
--            with it, through the primary key; the old prefix match read the whole table
--   a name   every word of the query, in any order, with or without diacritics, leaving out
--            the legal form ('SC', 'S.R.L.', ...): 'altex românia' finds ALTEX ROMANIA SRL,
--            'stefan' ŞTEFAN and ȘTEFAN, 'dedeman s.r.l.' DEDEMAN SRL
--
-- The same arguments and columns; replaces the definition of 20261020000005_compact_filters.sql.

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

NOTIFY pgrst, 'reload schema';
