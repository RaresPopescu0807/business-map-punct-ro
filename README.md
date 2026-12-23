# BusinessMapPunctRo

**Live: https://business-map-punct-ro.vercel.app**

A map of Romania's companies: where they are, with their turnover, employees, profit and
debts per year, filters by county, CAEN code, legal form, size and ANAF status, and a search.
A Go pipeline (`backend/`) builds the data from public sources (the ONRC register, ANAF's
financial statements and taxpayer service, OpenStreetMap, Overture Maps); a React app
(`web/`) shows it.

## License

Copyright (c) 2026 Rares Popescu. All rights reserved. The code is public for viewing and
academic evaluation only; it may not be copied, reused or distributed without written
permission. See [`LICENSE`](LICENSE).
