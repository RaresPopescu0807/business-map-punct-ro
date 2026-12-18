-- How exactly the geocode stage placed each company (backend/internal/pipeline/geocode):
--   0 not placed, 1 rooftop, 2 interpolated between house numbers, 3 street,
--   4 named area, 5 centre of the locality.
-- The geocoder processes every company whose precision is 0, so adding the column queues
-- all companies for one run of the new geocoder.
ALTER TABLE public.companies
    ADD COLUMN IF NOT EXISTS geocode_precision SMALLINT NOT NULL DEFAULT 0;
