# Ingestion pipeline

The pipeline fills `public.companies` (in the companies Neon project, `DATABASE_URL_COMPANIES`),
the web app's filters and a map snapshot (in the map project) for each year from `FIRST_YEAR`
(default 2021) to the latest, from four public sources:

| Source | File (default path, env override) | Used for |
| --- | --- | --- |
| ONRC trade register | `data/raw_data/11_2026/od_firme.csv` (`ONRC_PATH`) | name, legal form, registration, address |
| ONRC yearly dumps, one per past year | `data/raw_data/onrc/<year>/*cu_sediu*.csv` (`ONRC_DUMPS_DIR`) | name, address and state at the end of the year |
| ANAF financial statements | `data/raw_data/financials/*AN<year>.txt` (`FINANCIALS_DIR`) | CAEN code, turnover, net result, employees, each year |
| ANAF taxpayer service (optional) | its answers, in the three consumer Neon projects (`DATABASE_URL_CONSUMER_1` to `_3`) | VAT and fiscal status and when they changed, current CAEN code, postal code, fiscal domicile, ANAF's addresses |
| OpenStreetMap extract of Romania | `data/romania-latest.osm.pbf` (`OSM_PATH`) | administrative boundaries, streets, houses, places |
| Overture Maps places of Romania (optional) | `data/overture_places.csv` (`OVERTURE_PATH`), from `make overture` | the pins of businesses' own listings |

```
pipeline import    [-dry-run] [-report path] [-anaf]   # steps 1-6
pipeline snapshot                                      # step 7
pipeline all       [-dry-run] [-report path] [-anaf]   # steps 1-7
pipeline anaf      [-anaf-limit n] [-anaf-max-age d]   # step 1, then queues the companies for ANAF
```

`make pipeline-import ARGS=-dry-run` runs a command through the Makefile. `-dry-run`
runs steps 1-4, placing every company and writing the report without a database
(`DATABASE_URL_UNPOOLED` of `neon/.env` and `DATABASE_URL_COMPANIES` are not needed), and `all -dry-run` stops there
too. `snapshot` needs only the map project.

Step 2 runs only with `-anaf`, and reads ANAF's taxpayer status from the three consumer Neon
projects (shards); the pipeline never asks ANAF itself. `pipeline anaf` (`make pipeline-anaf`) is
the producer: it queues each company of every year without an answer in its shard, says how
many 13-minute runs each shard needs, and returns at once. Each shard asks ANAF every
15 minutes, 13 minutes a run, about 1.5 hours for every company (see "ANAF
consumer projects" below). `-anaf-max-age 720h` also queues the companies answered more than
30 days ago; `-anaf-limit n` looks only at the first n companies by CUI.

Without `-anaf`, every company is stored without status (`anaf_flags` 0) and placed by the
register's address alone, as before the step existed. With it, a company without an answer
yet is stored without status too, and the step says how to queue it.

## Steps

| # | Step | Package | Does |
| --- | --- | --- | --- |
| 1 | read companies | `sources/` | joins the register with each year's financial statements, and the yearly dumps |
| 2 | read taxpayer status | `sources/tax_payers/` | sets ANAF's status and its dates, current CAEN code, postal code and fiscal domicile on each company (optional) |
| 3 | load map | `places/` | reads the OSM extract (`sources/osm/`) and indexes it by UAT and settlement |
| 4 | place companies | `geocode/` | places every company from its register address, then the badly placed ones from ANAF's, then each past year |
| 5 | store companies | `../repository` | recreates the companies project's `public.companies` with them, and `public.company_years` with their past names and seats |
| 6 | store filters | `../repository` | recreates the web app's copy of the filter columns, a row per company and year, and each place's companies per year |
| 7 | publish snapshots | `snapshot/` | writes each year's locations and uploads them |

`pipeline.go` lists the steps of each command (`pipeline.Import`, `pipeline.Snapshot`,
`pipeline.Taxpayers`) and runs them in order; `cmd/pipeline` only picks the command. Each
step prints its number, what it read or wrote, and how long it took. Without `-anaf`
step 2 is not in the list, and the others are numbered as they run.

The sources change once a year, so the pipeline recreates everything from them each
time. The steps never touch the database themselves: `../repository` holds every
statement, one file per table, on a `sqlx.DB` over the pgx driver. The companies tests
run on a temporary copy of the table, on a single connection that drops it when it
closes; they need `DATABASE_URL_COMPANIES`. The ANAF tests that run `anaf.save_answer` need
`ANAF_TEST_DATABASE_URL`, a local database migrated with `consumer/migrations`
(`DATABASE_URL=<url> go run ./cmd/migrate ../consumer/migrations` from `backend/`); they run
in a transaction that is rolled back.

The pipeline is the only backend. The data lives in two Neon projects, so that each has room
under the Free plan's 1 GB: the map project (`neon/migrations`) keeps the filter copy,
the places and the snapshots, and the companies project (`companies/migrations`)
the companies' register details and past names and seats. The web app loads the snapshot
from the map project's storage and calls the functions of both through their Data APIs: the
map, the filters, the places and the history charts on the map project, the search bar on
the companies project (`search_companies`), which then asks the map project for the year's
turnover and place of what it found (`companies_in_year`). A popup asks the map project for
the companies at the point (`businesses_at_location`) and then the companies project for
their details in the year (`company_details`).

Everything the web app shows is the selected year's where the data has it: the name, seat,
CAEN code, state, VAT, numbers and point. Only the legal form, registration number and date,
and ownership are today's in every year, and the latest year has ANAF's status of today.

Each Neon project's tables and functions are in its migrations folder (`neon/migrations`,
`companies/migrations`, `consumer/migrations`), applied on merge by `backend/cmd/migrate`,
which records them in the project's `migrations.applied`. To try them on a scratch database:
`DATABASE_URL=<scratch url> go run ./cmd/migrate ../neon/migrations` from `backend/`.

### 1. Read companies

`sources/` reads the register (`onrc.go`) and the financial statements of each year
(`anaf.go`) and keeps the companies that have both (`sources.go`): every company in
today's register that filed for any year the map shows, with its latest statement. A
company that moved to another county has one register row per registration; the newest
one is its current seat. A statement with more than a million employees counts as none
(9999999 and 777777777777777 were typed in). Besides turnover, net result and employees,
the companies table keeps the balance sheet of the latest statement (fixed and current
assets, debts, equity, total revenue and expenses), and every year keeps its debts and
whether its equity was negative.

For each past year, it reads the register's dump taken just after the year ended
(`data/raw_data/onrc/<year>/`, from data.gov.ro): the company's name, address and state
(`STARE_FIRMA`) then. A company the dump lacks keeps today's name and address. The name is
kept only when it really differs from today's (`names.go`): compared without case,
punctuation, spaces and legal form, "GEOTOM SIGTECH SRL-D" is "GEOTOM SIGTECH S.R.L.", and
"ALFA SRL" is "ALFA SA". A past year keeps its statement's CAEN code, or the current one
when the statement has none, and every year the current legal form. Run `import -dry-run` first after
downloading new sources: its output shows how many companies were read and placed,
before anything is written.

### 2. Read taxpayer status

`sources/tax_payers/` reads, from each shard in turn, the columns it uses of `anaf.taxpayers`
and the VAT periods of `anaf.vat_periods` (`tax_payers.go`), about 20 of the 58 fields, so a
full read sends a few hundred MB instead of the 2 GB of JSON the whole answers were.
`records.go` turns each row into what the pipeline keeps. Besides the status, it keeps the
ownership (foreign or state capital, wholly or partly), which every year takes, and ANAF's
dates: the VAT registration periods, the latest fiscal inactivity (`data_inactivare` to
`data_reactivare`), the latest VAT on collection (`data_inceput_tva_inc` to
`data_sfarsit_tva_inc`) and the registration in RO e-Factura, from which step 6 sets a past
year's state on 31 December. ANAF gives only the latest inactivity and VAT on collection, so
an earlier one is missed.

#### ANAF consumer projects

Three Neon projects (shards, "Business Map ANAF") ask ANAF's taxpayer service
(`PlatitorTvaRest` v9, public, without authentication). A company's shard is `cui % 3`
(`DATABASE_URL_CONSUMER_1` holds `cui % 3 = 0`) and never changes; each shard keeps about
430,000 companies, about 315 MB, as the Free plan allows 1 GB a project. The shards are
identical: one `consumer/` folder, its tables and functions in `consumer/migrations/`, the
Neon Function that asks in `consumer/ask-anaf.ts`, deployed to all three by the Production
workflow's `consumer` matrix.

- `anaf.request_taxpayers(cuis, answered_since)`, the producer, puts in the queue table
  `anaf.queue` the CUIs with no answer since `answered_since` and not already queued.
- the `ask-anaf` function, the consumer, runs every 15 minutes on a schedule
  (`consumer/neon.ts`), on every shard at once. A run asks about 100 queued CUIs per request,
  at least 1.1 s apart, as ANAF allows one a second, until the queue is empty or 13 minutes
  pass; with nothing queued it only wakes and stops. `make anaf-ask SHARD=n` starts a run now,
  calling the function with the key `ASK_ANAF_KEY` (in the root `.env` and the repository's
  secrets: Neon has no way to run a function on demand, and its URL is public), and waits for
  its answer. A request that fails, times out, or comes back as anything but ANAF's answer
  about exactly those CUIs (its firewall answers with an HTML page at times) ends the run; its
  CUIs are tried again 5 minutes later, and after five tries wait until the next `pipeline
  anaf` queues them again.
- `anaf.save_answer` unpacks each answer in SQL into typed rows: `anaf.taxpayers`, one row
  per company with a column per field of ANAF's answer (ANAF's names in snake_case, dates as
  `date`, statuses as `boolean`, an empty string as null), and `anaf.vat_periods`, a row per
  VAT period. A company ANAF does not know has `found` false. Only the newest answer about a
  company is kept: ANAF's answer already dates the VAT periods and the inactive and
  VAT-on-collection changes, so older answers would only add earlier addresses, names and
  CAEN codes.

From each company's newest answer it sets (`apply.go`):

- `anaf_flags`: found, registered for VAT, fiscally inactive, struck off, suspended,
  winding up, in RO e-Factura, VAT on collection (the bits are in
  `../repository/companies.go`), and `anaf_verificat_la`, the day ANAF was asked. The
  registration state (`stare_inregistrare`, "RADIERE din data 07.08.2024") is classified by
  an explicit table of states, `stateFlags` in `records.go`; the step lists every state
  with its count, and those the table does not know apart: they set no flag until they are
  added to it.
- the CAEN code: ANAF's current one, as ANAF gives it, else the statement's (see "Activity
  codes" below). Companies had until September 2026 to move to CAEN Rev.3, and many did
  after filing their statement.
- the postal code: ANAF's six-digit code of the seat, when the register has none.
- the fiscal domicile: ANAF's one-line address of it, when it is another place than the
  registered seat, about 1% of the companies; only for placing them (step 4) and its report. ANAF often writes the two as
  one address spelled two ways (Stîngă and Stângă, Calea Lugoj and Calea Lugojului), which
  `address.SamePlace` takes for the same place, as the street match does.

It also gives the geocoder ANAF's seat and, when it differs, the fiscal domicile, parsed
as register addresses (`../address/anaf.go`): ANAF uses the register's words, and only
writes the parts of a locality without commas ("Sat X Com. Y"). Phone numbers, IBANs and the rest of the answers stay in the consumer shards.

### 3. Load map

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

### 4. Place companies

`geocode/` resolves each register address in three steps (`resolver.go`):

1. `locality.go` ties it to its UAT and settlement (`Sat X, Comuna Y`, `Municipiul X`,
   `Bucureşti Sectorul N`, ...);
2. `street.go` finds its street with `street_match/` (see below);
3. `placement_rules/` places it by the first rule of its ladder that can: by its house
   number (`houses.go`), its house number along its street when OSM does not have the
   house (`number_along_street.go`), its street (`street.go`), or the area or locality it
   names (`areas.go`). A rule only sees features of the company's own UAT, and its point must
   lie inside that UAT.

The precision is stored in `companies.geocode_precision`. `overture` took number 1 when it
was added, so the levels after it moved down one; the column's migration still lists the
old numbers.

| Precision | Rules |
| --- | --- |
| 1 overture | `overture` the company's own Overture place on its street (see below) |
| 2 rooftop | `house` exact house number, on the street or, for an address without one, among the houses OSM numbers in its village without a street; `street.block` the named block next to the street (when names repeat, the one OSM tags with the street, then one tagged with none; OSM blocks are building names, or house numbers "Bl. F2" or just "F2", as house numbers start with their digits); `area.block` the named block within 1 km of the neighbourhood the register names (`DOROBANŢI 2, Bl. F24`) |
| 3 interpolated | `interpolated` between the nearest houses on the same side; `nearest_house` a neighbour at most 4 numbers away; both among the same houses as `house` |
| 4 street | `number_along_street` a house number OSM does not have, as far along the street as the number is towards the highest number the register or OSM gives on it; the numbers grow the way the street's OSM houses do, else from the end nearer the centre of the place. `street` the middle of the street, when the register gives no number |
| 5 area | `area` a named district, industrial zone or resort, when no street has that name, or else the addresses OSM tags with its name, with or without a house number (`Strada Cartier Dorobanți 2`); `area.locality` the suburb, quarter or zone the register names as its locality ("Loc. Danc"), when OSM maps it only as an area |
| 6 locality | `village.centre` the centre of the village the register names (OSM `place=village` or `hamlet`); `locality.centre`, the best guess left, the centre of the town, town quarter or sector it names, or, when it names none OSM has, of the UAT's seat (the settlement named like the UAT): kilometres off in a city |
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

A company the register's address places at area or locality precision, or not at all, is
tried again from ANAF's addresses of it, when step 2 ran (`alternatives.go`): its seat,
then its fiscal domicile. One replaces the register's placement only when it is strictly
more precise and lies in the register address's UAT (or its county, when the register
address names no UAT that exists): the county and locality filters use the register's
names, so a company must not move out of them. A company placed by its fiscal domicile gets
the bit that says so, and its fiscal domicile as the address the popup shows, so that the
address is always where the point is; its past years at the same place follow. The step prints how many ANAF seats lie in the register address's
UAT (all but a few should: they are one address in two notations) and how many companies
each address moved to a better precision. Without ANAF's addresses every company is placed
exactly as by the register's address alone.

Before the rooftop rules of the street, the `overture` rule, with a precision
of its own, looks for the company's own listing among Overture Maps' places (`overture/`, from `make overture`): the
pin of the business's Facebook or Bing page. Names are compared without the legal form and
folded (`address.Fold`), so `MARMUR FIT S.R.L.` finds `MarmurFit`, and a name more than 3
places share is a chain's and left out. A place counts when it lies in the company's UAT
and its address names the company's street (`address.SamePlace`; house numbers are not
compared): a business's shop often lies far from its registered seat. Tried on
companies OSM places by their house, such places lay a median of 19 m from it, 85% within
100 m. Only today's register addresses look: Overture shows where businesses are now, not
in past years or at ANAF's other addresses. Overture has no Romanian addresses, only places; without
`data/overture_places.csv` (`OVERTURE_PATH`) the rule finds nothing.

A past year's address that `address.SamePlace` takes for the same place as today's keeps
the company's point (`years.go`): older dumps write addresses differently, and placing
them again would move most companies by up to a few hundred metres from year to year
without a move. Only the others, 3-15% a year, are placed from the year's address, and
keep it for step 5.

The geocode report (`data/geocode_report.csv`, `GEOCODE_REPORT_PATH`; `report.go`)
lists for every company the rule that placed it and the reason, and the address that did
(`source`: `register`, `anaf_seat` or `fiscal_domicile`; the rule of an ANAF address is
prefixed with it, `anaf_seat.house`).

### 5. Store companies

`../repository/companies.go` empties the companies project's companies table and bulk-loads it, with the
secondary indexes dropped during the load and rebuilt after. While it loads (a few
minutes), the web app's search and company details find nothing. ANAF's status is written
by this load, never by an `UPDATE`, which would write a second copy of the table.

Each company has `ani`, the years it is on the map, a bit each (`1 << (year - 2021)`), from
its latest statement and its past years: the search bar finds only the companies on the
selected year's map, and says how many it found only in other years.

`../repository/company_years.go` then recreates `public.company_years`: a company's name and
address at the end of each past year in which the name really differs from today's or step 4
placed it at another place than today, NULL for the one that does not. `company_details`
returns the year's name and address, and the company's other names with their years, shown
small under its name in the popup and the search results; the search matches the past names
too. A character the register's dump cut in half, as some rows of 2022 and 2023 end, is
dropped from the address.

### 6. Store filters

`../repository/company_filters.go` empties `private.company_filters`, the compact copy of
the filter columns the web app's filters scan, and loads it with a row per company and
year: the latest year from the companies, with ANAF's status and current CAEN code, and the
past years with their own numbers, CAEN code, place, register state and ANAF's state on 31
December (found, VAT, fiscally inactive, RO e-Factura, VAT on collection;
`Company.FlagsOn`). Each year goes through a temporary table,
where the database looks up the place and CAEN sections, and is stored by location, so
that a year, or a point in it, is read without the other years. Last it counts each place's
companies in each year into `private.company_place_years`, which the place search ranks
by. Until the step ends the filters find nothing; the map keeps the old snapshots until
step 7.

### 7. Publish snapshots

`snapshot/` reads every location with companies of each year from the filter copy, so
the map agrees with the filters, and writes them, their count and the sidebar totals
(about 2 MB a year) next to `SNAPSHOT_PATH` (default `data/snapshot.json.gz`): the latest
year at that path, each past year with the year in its name (`snapshot-2024.json.gz`).
Each lists the years, for the web app's year selector. It uploads them to the public
`snapshots` bucket in the map project's Neon object storage, with the `AWS_*` variables of
`neon/.env`; without them it only writes the files. The web app downloads the latest from the bucket's public URL,
or from `VITE_SNAPSHOT_URL` when that is set, and a past year's next to it.

## Activity codes

Each company has one code today, `companies.caen_code`, and one in each year of the filter
copy (the year's statement's in a past year), stored as its source gives it. Companies
are midway between CAEN Rev.2 and Rev.3, and neither the statements nor ANAF say which
revision a code is in; 505 numbers are in both, a few of them for different activities
(4781 is food sold at stalls in Rev.2, car retail in Rev.3). So nothing is converted or
guessed: `public.caen_codes` holds both revisions as published, one row per code and
revision (`version` 2 or 3, from `neon/migrations/20260928000002_seed_caen_codes.sql`
and `20261112000001_caen_rev3.sql`), and a code is looked up in each on its own. The web
app filters sections by the revision chosen (a section letter means another thing in
each), classes and divisions by number, and shows the code's name in each revision that
has it.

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
- ANAF's registration states and the flag each sets: `stateFlags` in
  `sources/tax_payers/records.go`.

Run `go test ./...` from `backend/` after a change; `geocode/resolver_test.go` describes
the expected placement for each rule on a small synthetic map.
