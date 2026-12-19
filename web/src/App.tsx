import React, { useState, useEffect, useCallback, useMemo, useRef } from 'react';
import { MapContainer, MAX_ZOOM, MIN_ZOOM } from './components/map/MapContainer';
import { MapControls } from './components/map/MapControls';
import { Sidebar } from './components/sidebar/Sidebar';
import { SearchBar } from './components/search/SearchBar';
import { CompanyModal } from './components/modal/CompanyModal';
import type { CountyInfo, SectorInfo } from './lib/counties';
import type { CompanyDetails, FilterState, MapTheme, MapViewState, PlaceResult, SearchResult } from './lib/types';
import { placeFilterOf } from './lib/places';
import { ALL_EMPLOYEES, decodeLocations, filterArgs, yearSnapshotUrl, type LocationSet, type LocationsWire, type MapLocation } from './lib/locations';
import { backend } from './lib/backend';
import { Loader2 } from 'lucide-react';

// The map snapshot of the latest year: every location with companies and the totals, gzipped
// JSON in the format of decodeLocations, uploaded to the backend's storage by the pipeline's
// snapshot stage. It lists the years the map shows; each past year's is next to it.
const SNAPSHOT_URL = import.meta.env.VITE_SNAPSHOT_URL || backend.snapshotUrl;

// readSnapshot parses the snapshot whether it is served with Content-Encoding: gzip
// (the browser has already decompressed it) or as a plain .gz file, as Storage does.
async function readSnapshot(res: Response): Promise<LocationsWire> {
  const bytes = new Uint8Array(await res.arrayBuffer());
  if (bytes[0] !== 0x1f || bytes[1] !== 0x8b) {
    return JSON.parse(new TextDecoder().decode(bytes));
  }
  const stream = new Blob([bytes]).stream().pipeThrough(new DecompressionStream('gzip'));
  return new Response(stream).json();
}

async function fetchSnapshot(url: string): Promise<LocationsWire> {
  const res = await fetch(url, { cache: 'no-cache' });
  if (!res.ok) throw new Error(`${url}: HTTP ${res.status}`);
  return readSnapshot(res);
}

// How long the filter must stay unchanged before the matching locations are fetched.
const FILTER_DELAY_MS = 250;

// Hovering a location loads up to this many of its companies: all of them at most
// locations, so that clicking there needs no second request.
const PREVIEW_LIMIT = 25;
// Clicking a location loads up to this many of its companies.
const LOCATION_LIMIT = 250;
// The location cache is emptied when it holds more entries than this.
const LOCATION_CACHE_SIZE = 1000;

// The zoom a found company, and a place picked in the sidebar, are shown at.
const COMPANY_ZOOM = 16;
const UAT_ZOOM = 12;
const SETTLEMENT_ZOOM = 13;

// How long the notice of a place without companies stays.
const NOTICE_MS = 3000;

const INITIAL_VIEW_STATE: MapViewState = {
  longitude: 24.9668,
  latitude: 45.9432,
  zoom: 6.8,
  pitch: 0,
  bearing: 0,
};

// The view centred on a point, facing north.
function viewAt(longitude: number, latitude: number, zoom: number): MapViewState {
  return { longitude, latitude, zoom, pitch: 0, bearing: 0 };
}

const DEFAULT_FILTERS: FilterState = {
  judet: 'ALL',
  place: null,
  sector: null,
  caenRevision: 3,
  caenSection: 'ALL',
  caenDivision: '',
  legalForms: [],
  minTurnover: 0,
  employees: ALL_EMPLOYEES,
  profitOnly: false,
  lossOnly: false,
  vatOnly: false,
  nonVatOnly: false,
  activeOnly: false,
  foreignCapital: false,
  negativeEquity: false,
};

// The width of the map the open sidebar covers: Sidebar's w-80 sm:w-96. On screens
// where the sidebar leaves less than MIN_VISIBLE_MAP of the map, the map ignores it.
const SIDEBAR_WIDTH = 320;
const SIDEBAR_WIDTH_SM = 384;
const SM_BREAKPOINT = 640;
const MIN_VISIBLE_MAP = 320;

// Below this height (a phone held sideways, as the short: variant) the sidebar starts closed.
const SHORT_HEIGHT = 500;

function sidebarInsetOf(isSidebarOpen: boolean, windowWidth: number): number {
  if (!isSidebarOpen) return 0;
  const width = windowWidth >= SM_BREAKPOINT ? SIDEBAR_WIDTH_SM : SIDEBAR_WIDTH;
  return windowWidth - width >= MIN_VISIBLE_MAP ? width : 0;
}

// The sidebar starts open where it leaves room for the map: not on phones, where it would
// cover it.
function sidebarOpenAtStart(): boolean {
  return sidebarInsetOf(true, window.innerWidth) > 0 && window.innerHeight > SHORT_HEIGHT;
}

// The search bar is SEARCH_WIDTH(_SM) wide and centred over the visible map. Where that
// would run into the map controls (top right, MapControls' width), it moves left and,
// down to MIN_SEARCH_WIDTH, narrows, keeping SEARCH_GAP clear of the sidebar and controls.
const SEARCH_WIDTH = 288;
const SEARCH_WIDTH_SM = 384;
const MIN_SEARCH_WIDTH = 240;
const SEARCH_GAP = 12;
const CONTROLS_WIDTH = 173;
const CONTROLS_OFFSET = 16;

// On narrow screens it runs from the sidebar's button (MENU_BUTTON_WIDTH, top left) to the
// screen's edge, and the map controls go under it.
const MENU_BUTTON_WIDTH = 44;
const MENU_BUTTON_GAP = 8;

function searchPlacementOf(windowWidth: number, sidebarInset: number): { centre: number; width: number } {
  if (windowWidth < SM_BREAKPOINT) {
    const left = CONTROLS_OFFSET + MENU_BUTTON_WIDTH + MENU_BUTTON_GAP;
    const width = windowWidth - left - CONTROLS_OFFSET;
    return { centre: left + width / 2, width };
  }
  const minLeft = sidebarInset + SEARCH_GAP;
  const maxRight = windowWidth - CONTROLS_OFFSET - CONTROLS_WIDTH - SEARCH_GAP;
  const preferred = windowWidth >= SM_BREAKPOINT ? SEARCH_WIDTH_SM : SEARCH_WIDTH;
  const width = Math.max(MIN_SEARCH_WIDTH, Math.min(preferred, maxRight - minLeft));
  const centre = (sidebarInset + windowWidth) / 2;
  // Without room for it, the search bar keeps clear of the sidebar and covers the controls' edge.
  return { centre: Math.max(minLeft + width / 2, Math.min(centre, maxRight - width / 2)), width };
}

function useWindowWidth(): number {
  const [windowWidth, setWindowWidth] = useState(() => window.innerWidth);
  useEffect(() => {
    const onResize = () => setWindowWidth(window.innerWidth);
    window.addEventListener('resize', onResize);
    return () => window.removeEventListener('resize', onResize);
  }, []);
  return windowWidth;
}

export const App: React.FC = () => {
  const [viewState, setViewState] = useState<MapViewState>(INITIAL_VIEW_STATE);
  const [snapshot, setSnapshot] = useState<LocationSet | null>(null);
  const [filtered, setFiltered] = useState<LocationSet | null>(null);
  const [filters, setFilters] = useState<FilterState>(DEFAULT_FILTERS);
  // The years the map shows, oldest first, and the one it shows; null before the snapshot
  // says, which the backend takes for the latest.
  const [years, setYears] = useState<number[]>([]);
  const [year, setYear] = useState<number | null>(null);
  const snapshotCache = useRef(new Map<number, LocationSet>());
  // The filter as database function arguments, null when nothing is filtered.
  const activeFilter = useMemo(() => filterArgs(filters), [filters]);
  const [showHeatmap, setShowHeatmap] = useState<boolean>(true);
  const [mapTheme, setMapTheme] = useState<MapTheme>('voyager');
  const [isSidebarOpen, setIsSidebarOpen] = useState<boolean>(sidebarOpenAtStart);
  const windowWidth = useWindowWidth();
  const sidebarInset = sidebarInsetOf(isSidebarOpen, windowWidth);
  const search = searchPlacementOf(windowWidth, sidebarInset);
  const [selectedCompanies, setSelectedCompanies] = useState<CompanyDetails[] | null>(null);
  const [selectedCui, setSelectedCui] = useState<number | null>(null);
  const [loadingInitial, setLoadingInitial] = useState<boolean>(true);
  const [loadingYear, setLoadingYear] = useState<boolean>(false);
  const [filtering, setFiltering] = useState<boolean>(false);
  const [notice, setNotice] = useState<string | null>(null);

  useEffect(() => {
    if (!notice) return;
    const timer = setTimeout(() => setNotice(null), NOTICE_MS);
    return () => clearTimeout(timer);
  }, [notice]);

  // 1. Initial snapshot loading from the backend's storage: the latest year
  useEffect(() => {
    async function loadSnapshot() {
      try {
        const wire = await fetchSnapshot(SNAPSHOT_URL);
        const latest = decodeLocations(wire);
        setSnapshot(latest);
        if (wire.year) {
          snapshotCache.current.set(wire.year, latest);
          setYears(wire.years ?? [wire.year]);
          setYear(wire.year);
        }
      } catch (err) {
        console.error('Failed to load snapshot:', err);
      } finally {
        setLoadingInitial(false);
      }
    }

    loadSnapshot();
  }, []);

  // 2. Show the snapshot of the selected year, loaded the first time it is selected
  useEffect(() => {
    if (year === null) return;
    const cached = snapshotCache.current.get(year);
    if (cached) {
      setSnapshot(cached);
      setLoadingYear(false);
      return;
    }

    let stale = false;
    setLoadingYear(true);
    fetchSnapshot(yearSnapshotUrl(SNAPSHOT_URL, year))
      .then((wire) => {
        const yearSnapshot = decodeLocations(wire);
        snapshotCache.current.set(year, yearSnapshot);
        if (!stale) setSnapshot(yearSnapshot);
      })
      .catch((err) => console.error(`Failed to load the snapshot of ${year}:`, err))
      .finally(() => {
        if (!stale) setLoadingYear(false);
      });
    return () => {
      stale = true;
    };
  }, [year]);

  // 3. Fetch the matching locations whenever the filter or the year changes
  useEffect(() => {
    if (!activeFilter) {
      setFiltered(null);
      setFiltering(false);
      return;
    }

    let stale = false;
    const timer = setTimeout(async () => {
      setFiltering(true);
      try {
        const data = await backend.filterCompanies({ ...activeFilter, p_an: year });
        if (!stale) setFiltered(decodeLocations(data));
      } catch (err) {
        console.error('Filter error:', err);
      } finally {
        if (!stale) setFiltering(false);
      }
    }, FILTER_DELAY_MS);

    return () => {
      stale = true;
      clearTimeout(timer);
    };
  }, [activeFilter, year]);

  // What the map shows, and the sidebar totals: the filter's result, or everything.
  const shown = (activeFilter && filtered) || snapshot;
  const totalFilteredCount = shown?.companies ?? 0;
  const totalTurnoverFiltered = shown?.turnover ?? 0;
  const totalEmployeesFiltered = shown?.employees ?? 0;

  // The companies at a location in the year that match the filter, largest turnover first.
  // full loads all of them (up to LOCATION_LIMIT), otherwise PREVIEW_LIMIT; results are cached
  // per location, year and filter.
  const locationCache = useRef(new Map<string, { companies: CompanyDetails[]; complete: boolean }>());
  const fetchLocation = useCallback(async (location: MapLocation, full: boolean): Promise<CompanyDetails[]> => {
    const cacheKey = `${location.key}|${year}|${JSON.stringify(activeFilter)}`;
    const cached = locationCache.current.get(cacheKey);
    if (cached && (cached.complete || !full)) return cached.companies;

    const limit = full ? LOCATION_LIMIT : PREVIEW_LIMIT;
    const companies = await backend.companiesAt(location, limit, { ...activeFilter, p_an: year });
    if (locationCache.current.size > LOCATION_CACHE_SIZE) locationCache.current.clear();
    locationCache.current.set(cacheKey, { companies, complete: full || companies.length < limit });
    return companies;
  }, [activeFilter, year]);

  const loadPreview = useCallback((location: MapLocation) => fetchLocation(location, false), [fetchLocation]);

  // Map Click handler - the companies at this location that match the filter
  const handlePointClick = useCallback(async (location: MapLocation) => {
    try {
      const companies = await fetchLocation(location, true);
      if (companies.length > 0) {
        setSelectedCompanies(companies);
        setSelectedCui(null); // Map click: always start at index 0 (top company by turnover)
      }
    } catch (err) {
      console.error('Error fetching point details:', err);
    }
  }, [fetchLocation]);

  // Search selection: the companies at the found company's point in the year that match the
  // filter, as a click there shows them. When the filter leaves the company out, it is reset
  // and they are asked for again. The map flies to the point, unless the company is not placed.
  const handleSearchSelect = useCallback(async (company: SearchResult) => {
    try {
      let companies = await backend.companiesAtCompany(company.cui, { ...activeFilter, p_an: year });
      if (activeFilter && !companies.some((found) => found.cui === company.cui)) {
        setFilters(DEFAULT_FILTERS);
        setNotice(`Filtrele au fost resetate pentru a afișa ${company.denumire}`);
        companies = await backend.companiesAtCompany(company.cui, { p_an: year });
      }
      const found = companies.find((candidate) => candidate.cui === company.cui);
      if (!found) {
        setNotice(`${company.denumire} nu are date pe hartă${year ? ` în ${year}` : ''}`);
        return;
      }
      if (found.lat !== 0 && found.lon !== 0) {
        setViewState(viewAt(found.lon, found.lat, COMPANY_ZOOM));
      }
      setSelectedCompanies(companies);
      setSelectedCui(company.cui);
    } catch (err) {
      console.error('Search select error:', err);
    }
  }, [activeFilter, year]);

  const updateFilters = useCallback((patch: Partial<FilterState>) => {
    setFilters((prev) => ({ ...prev, ...patch }));
  }, []);

  // County (or Bucharest sector) select & fly-to. A county without a sector clears the sector,
  // and any county the place.
  const handleCountySelect = useCallback((county: CountyInfo | null, sector: SectorInfo | null = null) => {
    setFilters((prev) => ({ ...prev, judet: county?.name ?? 'ALL', sector: sector?.sector ?? null, place: null }));
    const place = sector ?? county;
    setViewState(place ? viewAt(place.lon, place.lat, place.zoom) : INITIAL_VIEW_STATE);
  }, []);

  // A place picked in the sidebar's search: filter by it and fly to it.
  const handlePlaceSelect = useCallback((place: PlaceResult) => {
    setFilters((prev) => ({ ...prev, judet: place.judet, sector: null, place: placeFilterOf(place) }));
    if (place.lon && place.lat) {
      setViewState(viewAt(place.lon, place.lat, place.settlement ? SETTLEMENT_ZOOM : UAT_ZOOM));
    }
  }, []);

  // A name of a place clicked on the map: filter by the place written there, staying put,
  // unless it has no companies in the year.
  const handlePlaceLabelClick = useCallback(async (name: string, lon: number, lat: number) => {
    try {
      const place = await backend.locatePlace(name, lon, lat, year);
      if (place) {
        setFilters((prev) => ({ ...prev, judet: place.judet, sector: null, place: placeFilterOf(place) }));
      } else {
        setNotice(`Nicio firmă în ${name}${year ? ` în ${year}` : ''}`);
      }
    } catch (err) {
      console.error('Place lookup error:', err);
    }
  }, [year]);

  return (
    <div className="relative w-screen h-dvh overflow-hidden bg-slate-900">
      {/* The map, with the companies' heat and points; dragging it selects no text */}
      <div className="absolute inset-0 select-none">
      <MapContainer
        viewState={viewState}
        onViewStateChange={setViewState}
        leftInset={sidebarInset}
        locations={shown?.locations ?? []}
        isFiltered={activeFilter !== null && filtered !== null}
        showHeatmap={showHeatmap}
        mapTheme={mapTheme}
        onPointClick={handlePointClick}
        onPlaceLabelClick={handlePlaceLabelClick}
        loadPreview={loadPreview}
      />
      </div>

      {/* Floating Search Bar, centred over the part of the map the sidebar leaves visible; its
          results drop over the map controls */}
      <div
        className="fixed top-4 transform -translate-x-1/2 z-[35]"
        style={{ left: search.centre, width: search.width }}
      >
        <SearchBar year={year} onSelectCompany={handleSearchSelect} />
      </div>

      {/* Map Controls (Top Right) */}
      <MapControls
        showHeatmap={showHeatmap}
        onShowHeatmapChange={setShowHeatmap}
        mapTheme={mapTheme}
        onMapThemeChange={setMapTheme}
        onZoomIn={() => setViewState((prev) => ({ ...prev, zoom: Math.min(prev.zoom + 1, MAX_ZOOM) }))}
        onZoomOut={() => setViewState((prev) => ({ ...prev, zoom: Math.max(prev.zoom - 1, MIN_ZOOM) }))}
        onResetView={() => setViewState(INITIAL_VIEW_STATE)}
        onToggleSidebar={() => setIsSidebarOpen(!isSidebarOpen)}
        isSidebarOpen={isSidebarOpen}
      />

      {/* Where the sidebar covers the map (phones), tapping beside it closes it */}
      {isSidebarOpen && sidebarInset === 0 && (
        <div className="fixed inset-0 z-40 bg-slate-900/40" onClick={() => setIsSidebarOpen(false)} />
      )}

      {/* Sidebar Drawer */}
      <Sidebar
        isOpen={isSidebarOpen}
        onClose={() => setIsSidebarOpen(false)}
        filters={filters}
        years={years}
        year={year}
        onYearChange={setYear}
        totalFilteredCount={totalFilteredCount}
        totalTurnoverFiltered={totalTurnoverFiltered}
        totalEmployeesFiltered={totalEmployeesFiltered}
        totalNetResult={shown?.netResult ?? 0}
        totalDebts={shown?.debts ?? 0}
        onFiltersChange={updateFilters}
        onCountySelect={handleCountySelect}
        onPlaceSelect={handlePlaceSelect}
        onResetFilters={() => setFilters(DEFAULT_FILTERS)}
      />

      {/* Detail Modal */}
      <CompanyModal
        companies={selectedCompanies}
        selectedCui={selectedCui}
        years={years}
        onClose={() => {
          setSelectedCompanies(null);
          setSelectedCui(null);
        }}
      />

      {/* Initial Loading Screen */}
      {loadingInitial && (
        <div className="fixed inset-0 z-50 flex flex-col items-center justify-center bg-slate-900/80 backdrop-blur-md text-white space-y-4">
          <Loader2 className="w-10 h-10 text-brand-500 animate-spin" />
          <div className="text-center">
            <h2 className="text-lg font-bold">Se încarcă harta afacerilor...</h2>
            <p className="text-xs text-slate-400">Pregătire date cartografice și companii</p>
          </div>
        </div>
      )}

      {/* Filter Status Indicator */}
      {notice && !filtering && !loadingYear && (
        <div className="fixed bottom-6 left-1/2 transform -translate-x-1/2 z-[60] max-w-[calc(100vw-2rem)] text-center px-4 py-2 bg-slate-900/90 backdrop-blur-md rounded-full text-white text-xs font-medium shadow-xl border border-slate-700">
          {notice}
        </div>
      )}
      {(filtering || loadingYear) && (
        <div className="fixed bottom-6 left-1/2 transform -translate-x-1/2 z-30 px-4 py-2 bg-slate-900/90 backdrop-blur-md rounded-full text-white text-xs font-medium flex items-center gap-2 shadow-xl border border-slate-700">
          <Loader2 className="w-3.5 h-3.5 text-brand-400 animate-spin" />
          <span>{loadingYear ? `Se încarcă anul ${year}...` : 'Filtrare în curs...'}</span>
        </div>
      )}
    </div>
  );
};

export default App;
