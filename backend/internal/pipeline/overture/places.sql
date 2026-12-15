-- Overture's places in Romania that have a name and an address, for overture.Refine.
-- `make overture` runs it with DuckDB, after setting the variable release, and keeps what it writes to stdout.
INSTALL httpfs;
LOAD httpfs;
SET s3_region = 'us-west-2';
SET enable_progress_bar = false;

COPY (
  SELECT names.primary AS name, addresses[1].freeform AS address,
         round(bbox.ymin, 6) AS lat, round(bbox.xmin, 6) AS lon
  FROM read_parquet('s3://overturemaps-us-west-2/release/' || getvariable('release') || '/theme=places/type=place/*')
  WHERE bbox.xmin BETWEEN 20.2 AND 29.8 AND bbox.ymin BETWEEN 43.6 AND 48.3
    AND addresses[1].country = 'RO' AND names.primary IS NOT NULL AND addresses[1].freeform IS NOT NULL
) TO '/dev/stdout' (FORMAT csv, HEADER);
