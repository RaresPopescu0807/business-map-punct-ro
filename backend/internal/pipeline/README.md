# Ingestion pipeline

The pipeline fills `public.companies` and the map snapshot from three public sources:

| Source | File (default path, env override) | Used for |
| --- | --- | --- |
| ONRC trade register | `data/raw_data/09_2026/od_firme.csv` (`ONRC_PATH`) | name, legal form, registration, address |
| ANAF financial statements | `data/raw_data/financials/*AN<year>.txt` (`FINANCIALS_DIR`) | CAEN code, turnover, net result, employees |
| OpenStreetMap extract of Romania | `data/romania-latest.osm.pbf` (`OSM_PATH`) | administrative boundaries, streets, houses, places |

```
pipeline import    [-dry-run] [-report path]   # steps 1-4
pipeline snapshot                              # steps 5-6
pipeline all       [-dry-run] [-report path]   # steps 1-6
```

`make pipeline-import ARGS=-dry-run` runs a command through the Makefile. `-dry-run`
runs steps 1-3, placing every company and writing the report without a database
(`DATABASE_URL` is not needed), and `all -dry-run` stops there too.

## Steps

| # | Step | Package | Does |
| --- | --- | --- | --- |
| 1 | read companies | `sources/` | joins the register with the most recent year of financial statements |
| 2 | load map | `places/` | reads the OSM extract (`sources/osm/`) and indexes it by UAT and settlement |
| 3 | place companies | `geocode/` | places every company from its register address |
| 4 | store companies | `../repository` | recreates `public.companies` with them |
| 5 | refresh filters | `../repository` | rebuilds the web app's copy of the filter columns |
| 6 | publish snapshot | `snapshot/` | writes the map's locations and uploads them |

`pipeline.go` lists the steps of each command (`pipeline.Import`, `pipeline.Snapshot`)
and runs them in order; `cmd/pipeline` only picks the command. Each step prints its
number, what it read or wrote, and how long it took.

The sources change once a year, so the pipeline recreates everything from them each
time. The steps never touch the database themselves: `../repository` holds every
statement, one file per table, on a `sqlx.DB` over the pgx driver. The companies tests
run on a temporary copy of the table, on a single connection that drops it when it
closes.

The pipeline is the only backend: the web app loads the snapshot from Supabase Storage
and reads everything else (search, company details, filter) directly from Supabase,
through the functions in `supabase/migrations`.

### 1. Read companies

`sources/` reads the register (`onrc.go`) and the financial statements (`anaf.go`) and
keeps the companies that have both (`sources.go`). A company that moved to another
county has one register row per registration; the newest one is its current seat. Run
`import -dry-run` first after downloading new sources: its output shows how many
companies were read and placed, before anything is written.

### 2. Load map

`sources/osm/` reads the PBF: commune/town/city boundaries (UATs), settlements and the
outlines of those mapped as areas, address points, named streets with the other names
OSM keeps for them (`old_name`, `alt_name`, ...), named areas and apartment blocks
(buildings named "Bloc A2", and addresses whose house number is a block, "Bl. E16").
București, a county divided into sectors rather than UATs, is one UAT whose sectors are
its settlements.

`places/` indexes each feature under the UAT whose boundary contains it and, inside the
UAT, under its settlement: the one whose outline contains it, else the one named in its
`addr:place`/`addr:city`, else the nearest. It splits OSM ways where they cross into
another UAT or settlement, joins same-named ways of one type that touch into one street,
and same-named stretches whose ends come within 800 m (a street broken by a junction, as
Galați's Drumul de Centură is), and attaches house tags to the street they lie next to
(OSM houses often carry the name without its type).

### 3. Place companies

`geocode/` resolves each register address in three steps (`resolver.go`):

1. `locality.go` ties it to its UAT and settlement (`Sat X, Comuna Y`, `Municipiul X`,
   `Bucureşti Sectorul N`, ...);
2. `street.go` finds its street with `street_match/` (see below);
3. `placement_rules/` places it by the first rule of its ladder that can: by its house
   number (`houses.go`), its house number along its street when OSM does not have the
   house (`number_along_street.go`), its street (`street.go`), or the area or locality it
   names (`areas.go`). A rule only sees features of the company's own UAT, and its point must
   lie inside that UAT.

| Precision | Rules |
| --- | --- |
| 1 rooftop | `house` exact house number, on the street or, for an address without one, among the houses OSM numbers in its village without a street; `street.block` the named block next to the street (when names repeat, the one OSM tags with the street, then one tagged with none; OSM blocks are building names, or house numbers "Bl. F2" or just "F2", as house numbers start with their digits); `area.block` the named block within 1 km of the neighbourhood the register names (`DOROBANŢI 2, Bl. F24`) |
| 2 interpolated | `interpolated` between the nearest houses on the same side; `nearest_house` a neighbour at most 4 numbers away; both among the same houses as `house` |
| 3 street | `number_along_street` a house number OSM does not have, as far along the street as the number is towards the highest number the register or OSM gives on it; the numbers grow the way the street's OSM houses do, else from the end nearer the centre of the place. `street` the middle of the street, when the register gives no number |
| 4 area | `area` a named district, industrial zone or resort, when no street has that name, or else the addresses OSM tags with its name, with or without a house number (`Strada Cartier Dorobanți 2`); `area.locality` the suburb, quarter or zone the register names as its locality ("Loc. Danc"), when OSM maps it only as an area |
| 5 locality | `village.centre` the centre of the village the register names (OSM `place=village` or `hamlet`); `locality.centre`, the best guess left, the centre of the town, town quarter or sector it names, or, when it names none OSM has, of the UAT's seat (the settlement named like the UAT): kilometres off in a city |
| 0 unresolved | the locality is unknown or ambiguous and no street of the county tells it, or OSM has no seat for the UAT: the company is left off the map |

The area and locality rules do not pile their companies on one point: `scatter.go` spreads
them over the place, onto its named streets within 1 km of its centre, or else within
300 m of the centre, as for a named area. The point follows from the company's CUI, so it
stays the same from one run to the next; the precision stored is still the area's or the
locality's.

When the register's locality is missing (`***localitatea negasita***`) or names two UATs,
the one UAT of the county with a street of the register's name is taken, as a guess.

When the register's street field holds more than a street and the whole of it names none,
its parts are tried in turn (`matchStreetPart` in `street.go`): it is split at commas,
parentheses and dashes (`Str. Spiru Haret, Pavilion Adm`), at a corner (`Vasile Alecsandri
si Constantin Daniel`), and before a road or kilometre (`Calea Aradului, DN 69 KM 6`). The
first part that is a street of the UAT stands for the field, or else the first that is an
area OSM maps there.

A road written by its number (`DN 69`, `DJ 709 B`, `Drumul Național 1`) is a street named
`dn69`: OSM's `ref` tag makes the number another name of the road's ways (Calea Aradului in
Timișoara), or their name where they have no other. A kilometre (`KM 6+625`) given instead
of a house number is read as a distance along the street from its numbering start
(`number_along_street`): right where the road's kilometres start in the company's town, and
ignored, leaving the street's middle point, when it lies past the street's end there.

The street match (`street_match/`) normalizes names alike on both sides: types, titles and ranks (`G-RAL`, `SG.MAJ.`), saints, diacritics and articles
dropped, and first names and abbreviated words written one way (`ION` and `IOAN`, `GHE.`
and `GEORGE` for Gheorghe, `TG.` for Târgu, `D-NA` for Doamna; `../address/names.go`), and
numbered streets named by their number however the ordinal is written (`A II-A`, `A 2-A`,
`AI-A`, `Strada a Doua` and OSM's `Strada II` or `Strada 2` are all street 2, as in
Sulina; `../address/ordinal.go`). Register street names
are then compared by normalized name, then pre-1993 spelling or doubled letters
(`CÎMPULUI`, `HERACLEEA`), then "e" for "i" in a long word (`NICHITA` for Nechita), then
the "i" between a vowel and "e" left out as the old spelling did (`CIMITIRUL EVREESC` for
Aleea Cimitirul Evreiesc, `BUZOENI` for Buzoieni), then connective words left out on one side (`REVOLUŢIEI 1989`
for Revoluției din 1989), then the same words in another order (`LAZĂR GHEORGHE` for
Gheorghe Lazăr, `MIREA MIOARA LUIZA` for Aleea Luiza Mioara Mirea), then abbreviated
first names (`AL. I. CUZA`), then both together (`ALEXANDRU XENOPOL` for Xenopol D.
Alexandru), then first or middle names left out: by the register (`BALCESCU`, `JEAN
STERIADI` for Jean Alexandru Steriadi), or by OSM when they are common first names or
follow a rank (`G-RAL LEONARD MOCIULSCHI` for Strada General Mociulschi; never when the
name left is itself a first name, as a saint's is); a surname alone must have five letters
or more, unless a rank or profession shows it is one (`PICTOR AMAN` for Strada Pictor
Theodor Aman), then a word in the genitive on one
side only (`CĂLĂRAȘI` for Calea Călărașilor, `RAHOVA` for Strada Rahovei, `BUZĂU` for
Strada Buzăului, `CENTURII` for Centura), then a letter added or dropped at the end of one
word (`DIMITRIE POMPEI` for Pompeiu), then two of these differences, one on each side
(`CENTURII` for Șoseaua de Centură: a genitive and a connective; never with a letter at
the end, which would make `ROMANA` Strada Românului), then a name OSM
keeps as the street's Romanian, former or alternative one (`GRĂNICERILOR` for Bulevardul
Regele Ferdinand in Baia Mare), so that a street named so now always wins, then a name OSM
writes surname first, as Hungarian names are, when the register leaves out the first names
after it (`KOVARI` for Strada Kővári László), and last a letter added, dropped or changed
inside a word of six letters or more (`NEGEL` for Niegel, `MARIN COLCIU` for Strada Marin
Calciu). That last one may find a similar street when the register's is missing from OSM
(Brizei, Brazei; Prutului, Prunului), so for a name of one word it counts only where the
address itself is found on the street. The candidates are narrowed down to one street:

- when the register names a village, town quarter or sector, the street must run
  through it, or come close to it: within 150 m of its outline when OSM maps one (a
  street along a sector border), else within 2.5 km of its centre. A same-named street
  elsewhere in the UAT is never taken for it;
- then the register's street type wins (it is often wrong, so it comes after the
  settlement); without one (most register rows), main streets win over the small ones
  named after them (Bulevardul Timișoara over Intrarea Timișoara);
- of several left (Bulevardul and Splaiul Unirii), they are ranked by what the rest of
  the address points to (`geocode/street_match/tiebreaker.go`), each clue outweighing those after
  it: the register's house number on the street, its block within 250 m, OSM addresses
  tagged with its six-digit postal code within 100 m, and, when the register names only
  the town ("Municipiul X"), the street of the town itself over those of its component
  villages; then the more extensively mapped first (Calea Călărași before a short Strada
  Călărași). The first on which the address itself is found (its house, its block, or a
  place between or next to its neighbouring numbers) is the street. "Drumul" is a street
  type like "Strada", so `NISIPOASA` also finds Drumul Nisipoasa, and the house decides;
- when the address fits none of them, the first in rank is still the street when it is
  clearly the one meant: the rest of the address points to it more than to the second,
  it dwarfs the second (five times the ways and houses), or every other namesake comes
  within 50 m of it, one street mapped in pieces of different types (Galați's Strada and
  Bulevardul Brăilei; Mangalia's Bulevardul 1 Decembrie 1918 and the lanes off it,
  mapped as Strada 1 Decembrie 1918). Otherwise the first in rank is taken as a guess
  ("a guess, street 1 of 2 of that name" in the report).

In communes, house numbers are
only searched within the company's village, since each village numbers its houses from 1.
When the register names only the town and no street has the whole name, a name ending
with one of the town's villages is that village's street (`BRANULUI TOHANUL NOU` in
Zărnești is Strada Branului in Tohanu Nou), and the company is placed in that village even
when the street is missing there. A street OSM's boundary leaves outside its town
(Cluj-Napoca's Strada Dinu Lipatti, in Feleacu) is the neighbouring UAT's, and the
company stays unresolved.

The geocode report (`data/geocode_report.csv`, `GEOCODE_REPORT_PATH`; `report.go`)
lists for every company the rule that placed it and the reason.

### 4. Store companies

`../repository/companies.go` empties the companies table and bulk-loads it, with the
secondary indexes dropped during the load and rebuilt after. While it loads (a few
minutes), the web app's search and company details find nothing; the map and its filters
keep the previous year's data until steps 5 and 6 refresh them.

### 5. Refresh filters

`../repository/company_filters.go` refreshes `private.company_filters`, the compact copy
of the filter columns the web app's filters scan, from `public.companies`. Run it after
the import, as `all` does: until then the filters and the map show the previous data.

### 6. Publish snapshot

`snapshot/` reads every location with companies from the filter copy, so the map agrees
with the filters, and writes them, their count and the sidebar totals (about 1.3 MB) to
`SNAPSHOT_PATH` (default `data/snapshot.json.gz`). It uploads the file to the public
`snapshots` bucket in Supabase Storage, with `SUPABASE_URL` and `SUPABASE_SECRET_KEY` (or
the legacy `SUPABASE_SERVICE_ROLE_KEY`); without the key it only writes the file. The web
app downloads it from the bucket's public URL, or from `VITE_SNAPSHOT_URL` when that is
set.

## Adjusting

- Street types, titles, area and locality designations: tables at the top of
  `../address/street.go`; first-name variants and common first names in
  `../address/names.go`; locality prefixes in `../address/locality.go`.
- Thresholds (interpolation gaps and distances, ambiguity radii, the small-place centre
  limit): constants at the top of `geocode/placement_rules/placement_rules.go`, and those
  of the street match at the top of `geocode/street_match/street_match.go`.
- Rule order, or removing a rule: the `placementLadder` in
  `geocode/placement_rules/placement_rules.go`; street name comparisons: `nameLookups` in
  `geocode/street_match/names.go`, built on `../address/compare.go`.
- Which OSM features count as areas, blocks or settlements: `sources/osm/osm.go`.

Run `go test ./...` from `backend/` after a change; `geocode/resolver_test.go` describes
the expected placement for each rule on a small synthetic map.
