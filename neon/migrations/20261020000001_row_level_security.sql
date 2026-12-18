-- Row level security as it was set up on the live database outside the migrations, so a
-- database built from them matches it. On the live database this changes nothing.
--
-- With the public key (web/.env) the web app can read every table directly, and write
-- none: there are only SELECT policies. It actually reads through search_companies and
-- businesses_at_location, which are SECURITY DEFINER and owned by postgres, so they do not
-- need these policies. The backend connects as postgres, which bypasses RLS.
ALTER TABLE public.caen_codes ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.companies ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.company_financials_history ENABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS "Allow public read access to caen_codes" ON public.caen_codes;
CREATE POLICY "Allow public read access to caen_codes" ON public.caen_codes
    FOR SELECT TO public USING (true);

DROP POLICY IF EXISTS "Allow public read access to companies" ON public.companies;
CREATE POLICY "Allow public read access to companies" ON public.companies
    FOR SELECT TO public USING (true);

DROP POLICY IF EXISTS "Allow public read access to company_financials_history" ON public.company_financials_history;
CREATE POLICY "Allow public read access to company_financials_history" ON public.company_financials_history
    FOR SELECT TO public USING (true);
