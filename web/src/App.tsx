import React, { useState, useEffect, useCallback, useMemo } from 'react';
import { MapContainer, type MapTheme, type LayerMode } from './components/map/MapContainer';
import { MapControls } from './components/map/MapControls';
import { Sidebar } from './components/sidebar/Sidebar';
import { SearchBar } from './components/search/SearchBar';
import { CompanyModal } from './components/modal/CompanyModal';
import type { CountyInfo } from './lib/counties';
import type { CompactCompanyPoint, CompanyDetails, FilterState, MapViewState } from './lib/types';
import { supabase } from './lib/supabase';
import { Loader2 } from 'lucide-react';

const INITIAL_VIEW_STATE: MapViewState = {
  longitude: 24.9668,
  latitude: 45.9432,
  zoom: 6.8,
  pitch: 0,
  bearing: 0,
};

const DEFAULT_FILTERS: FilterState = {
  judet: 'ALL',
  localitate: '',
  sector: null,
  caenSection: 'ALL',
  caenDivision: '',
  caenCode: '',
  legalForms: [],
  hasFinancialsOnly: false,
  minTurnover: 0,
  maxTurnover: 0,
  minEmployees: 0,
  maxEmployees: 0,
  profitOnly: false,
  lossOnly: false,
};

export const App: React.FC = () => {
  const [viewState, setViewState] = useState<MapViewState>(INITIAL_VIEW_STATE);
  const [points, setPoints] = useState<CompactCompanyPoint[]>([]);
  const [activeCuis, setActiveCuis] = useState<Set<number> | null>(null);
  const [filters, setFilters] = useState<FilterState>(DEFAULT_FILTERS);
  const [selectedEmpRange, setSelectedEmpRange] = useState<string>('ALL');
  const [layerMode, setLayerMode] = useState<LayerMode>('hybrid');
  const [mapTheme, setMapTheme] = useState<MapTheme>('voyager');
  const [isSidebarOpen, setIsSidebarOpen] = useState<boolean>(true);
  const [selectedCompanies, setSelectedCompanies] = useState<CompanyDetails[] | null>(null);
  const [selectedCui, setSelectedCui] = useState<number | null>(null);
  const [loadingInitial, setLoadingInitial] = useState<boolean>(true);
  const [filtering, setFiltering] = useState<boolean>(false);

  // 1. Initial snapshot loading from Go backend API
  useEffect(() => {
    async function loadSnapshot() {
      try {
        setLoadingInitial(true);
        const res = await fetch('/api/v1/snapshot', { cache: 'no-cache' });
        if (res.ok) {
          const rawData: any[][] = await res.json();
          // Transform compact array [cui, lon, lat, caen, formaJuridica, turnover, employees]
          const mapped: CompactCompanyPoint[] = rawData.map((row) => ({
            cui: row[0],
            lon: row[1],
            lat: row[2],
            caen: row[3] || '',
            formaJuridica: row[4] || 'SRL',
            turnover: row[5] || 0,
            employees: row[6] || 0,
          }));
          setPoints(mapped);
        }
      } catch (err) {
        console.error('Failed to load snapshot from API:', err);
      } finally {
        setLoadingInitial(false);
      }
    }

    loadSnapshot();
  }, []);

  // 2. Fetch filtered CUIs whenever filters change
  useEffect(() => {
    // If all default, show all points
    const isDefault =
      filters.judet === 'ALL' &&
      !filters.localitate &&
      filters.sector === null &&
      filters.caenSection === 'ALL' &&
      !filters.caenDivision &&
      !filters.caenCode &&
      filters.legalForms.length === 0 &&
      !filters.hasFinancialsOnly &&
      filters.minTurnover === 0 &&
      selectedEmpRange === 'ALL' &&
      !filters.profitOnly &&
      !filters.lossOnly;

    if (isDefault) {
      setActiveCuis(null);
      return;
    }

    const timer = setTimeout(async () => {
      setFiltering(true);
      try {
        const params = new URLSearchParams();
        if (filters.judet !== 'ALL') params.set('judet', filters.judet);
        if (filters.localitate) params.set('localitate', filters.localitate);
        if (filters.sector !== null) params.set('sector', filters.sector.toString());
        if (filters.caenCode) params.set('caen_code', filters.caenCode);
        else if (filters.caenDivision) params.set('caen_division', filters.caenDivision);
        else if (filters.caenSection !== 'ALL') params.set('caen_section', filters.caenSection);

        if (filters.legalForms.length > 0) {
          params.set('forma_juridica', filters.legalForms.join(','));
        }
        if (filters.hasFinancialsOnly) params.set('has_financials', 'true');
        if (filters.minTurnover > 0) params.set('min_turnover', filters.minTurnover.toString());

        // Employee brackets
        if (selectedEmpRange === '0') {
          params.set('min_employees', '0');
          params.set('max_employees', '0');
        } else if (selectedEmpRange === '1-9') {
          params.set('min_employees', '1');
          params.set('max_employees', '9');
        } else if (selectedEmpRange === '10-49') {
          params.set('min_employees', '10');
          params.set('max_employees', '49');
        } else if (selectedEmpRange === '50-249') {
          params.set('min_employees', '50');
          params.set('max_employees', '249');
        } else if (selectedEmpRange === '250+') {
          params.set('min_employees', '250');
        }

        if (filters.profitOnly) params.set('profit_only', 'true');
        if (filters.lossOnly) params.set('loss_only', 'true');

        const res = await fetch(`/api/v1/filter?${params.toString()}`);
        if (res.ok) {
          const cuis: number[] = await res.json();
          setActiveCuis(new Set(cuis));
        }
      } catch (err) {
        console.error('Filter error:', err);
      } finally {
        setFiltering(false);
      }
    }, 250);

    return () => clearTimeout(timer);
  }, [filters, selectedEmpRange]);

  // Aggregate statistics for active/filtered companies
  const { totalFilteredCount, totalTurnoverFiltered, totalEmployeesFiltered } = useMemo(() => {
    let count = 0;
    let turnover = 0;
    let employees = 0;

    for (const p of points) {
      if (!activeCuis || activeCuis.has(p.cui)) {
        count++;
        turnover += p.turnover;
        employees += p.employees;
      }
    }

    return {
      totalFilteredCount: count,
      totalTurnoverFiltered: turnover,
      totalEmployeesFiltered: employees,
    };
  }, [points, activeCuis]);

  // Map Click handler - fetch all companies at this location directly from Supabase
  const handlePointClick = useCallback(async (lat: number, lon: number, cui: number) => {
    try {
      const { data, error } = await supabase.rpc('businesses_at_location', {
        p_cui: cui,
        p_lat: lat,
        p_lon: lon,
      });

      if (!error && data && data.length > 0) {
        let companiesList = data as CompanyDetails[];
        if (activeCuis) {
          const matching = companiesList.filter((c) => activeCuis.has(c.cui));
          if (matching.length > 0) {
            companiesList = matching;
          }
        }
        setSelectedCompanies(companiesList);
        setSelectedCui(null); // Map click: always start at index 0 (top company by turnover)
      }
    } catch (err) {
      console.error('Error fetching point details from Supabase:', err);
    }
  }, [activeCuis]);

  // Search selection handler - fetch company details directly from Supabase
  const handleSearchSelect = useCallback(async (cui: number) => {
    try {
      // Find point in loaded set for coordinates
      const p = points.find((pt) => pt.cui === cui);
      if (p) {
        setViewState({
          longitude: p.lon,
          latitude: p.lat,
          zoom: 16,
          pitch: 0,
          bearing: 0,
        });
      }

      // Query companies directly from Supabase
      const { data, error } = await supabase.rpc('businesses_at_location', {
        p_cui: cui,
        p_lat: p ? p.lat : 0,
        p_lon: p ? p.lon : 0,
      });

      if (!error && data && data.length > 0) {
        setSelectedCompanies(data as CompanyDetails[]);
        setSelectedCui(cui);
      }
    } catch (err) {
      console.error('Search select error from Supabase:', err);
    }
  }, [points]);


  // County select & fly-to
  const handleCountySelect = useCallback((county: CountyInfo | null) => {
    if (!county) {
      setFilters((prev) => ({ ...prev, judet: 'ALL' }));
      setViewState(INITIAL_VIEW_STATE);
    } else {
      setFilters((prev) => ({ ...prev, judet: county.name }));
      setViewState({
        longitude: county.lon,
        latitude: county.lat,
        zoom: county.zoom,
        pitch: 0,
        bearing: 0,
      });
    }
  }, []);

  // CSV Export
  const handleExportCsv = useCallback(() => {
    const params = new URLSearchParams();
    if (filters.judet !== 'ALL') params.set('judet', filters.judet);
    if (filters.localitate) params.set('localitate', filters.localitate);
    if (filters.caenCode) params.set('caen_code', filters.caenCode);
    else if (filters.caenDivision) params.set('caen_division', filters.caenDivision);
    if (filters.legalForms.length > 0) params.set('forma_juridica', filters.legalForms.join(','));

    window.open(`/api/v1/export?${params.toString()}`, '_blank');
  }, [filters]);

  return (
    <div className="relative w-screen h-screen overflow-hidden select-none bg-slate-900">
      {/* MapLibre + DeckGL Map */}
      <MapContainer
        viewState={viewState}
        onViewStateChange={setViewState}
        points={points}
        activeCuis={activeCuis}
        layerMode={layerMode}
        mapTheme={mapTheme}
        onPointClick={handlePointClick}
      />

      {/* Floating Search Bar (Top Center) */}
      <div className="fixed top-4 left-1/2 transform -translate-x-1/2 z-30">
        <SearchBar onSelectCompany={handleSearchSelect} />
      </div>

      {/* Map Controls (Top Right) */}
      <MapControls
        layerMode={layerMode}
        onLayerModeChange={setLayerMode}
        mapTheme={mapTheme}
        onMapThemeChange={setMapTheme}
        onZoomIn={() => setViewState((prev) => ({ ...prev, zoom: Math.min(prev.zoom + 1, 18) }))}
        onZoomOut={() => setViewState((prev) => ({ ...prev, zoom: Math.max(prev.zoom - 1, 4) }))}
        onResetView={() => setViewState(INITIAL_VIEW_STATE)}
        onToggleSidebar={() => setIsSidebarOpen(!isSidebarOpen)}
        isSidebarOpen={isSidebarOpen}
      />

      {/* Sidebar Drawer */}
      <Sidebar
        isOpen={isSidebarOpen}
        filters={filters}
        selectedEmpRange={selectedEmpRange}
        totalFilteredCount={totalFilteredCount}
        totalTurnoverFiltered={totalTurnoverFiltered}
        totalEmployeesFiltered={totalEmployeesFiltered}
        onCountySelect={handleCountySelect}
        onLocalitateChange={(loc) => setFilters((prev) => ({ ...prev, localitate: loc }))}
        onSectorChange={(sec) => setFilters((prev) => ({ ...prev, sector: sec }))}
        onSectionChange={(sec) => setFilters((prev) => ({ ...prev, caenSection: sec }))}
        onDivisionChange={(div) => setFilters((prev) => ({ ...prev, caenDivision: div }))}
        onCodeChange={(code) => setFilters((prev) => ({ ...prev, caenCode: code }))}
        onLegalFormsChange={(forms) => setFilters((prev) => ({ ...prev, legalForms: forms }))}
        onHasFinancialsToggle={(val) => setFilters((prev) => ({ ...prev, hasFinancialsOnly: val }))}
        onMinTurnoverChange={(val) => setFilters((prev) => ({ ...prev, minTurnover: val }))}
        onEmpRangeChange={setSelectedEmpRange}
        onProfitOnlyToggle={(val) => setFilters((prev) => ({ ...prev, profitOnly: val, lossOnly: val ? false : prev.lossOnly }))}
        onLossOnlyToggle={(val) => setFilters((prev) => ({ ...prev, lossOnly: val, profitOnly: val ? false : prev.profitOnly }))}
        onResetFilters={() => {
          setFilters(DEFAULT_FILTERS);
          setSelectedEmpRange('ALL');
        }}
        onExportCsv={handleExportCsv}
      />

      {/* Detail Modal */}
      <CompanyModal 
        companies={selectedCompanies} 
        selectedCui={selectedCui} 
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
      {filtering && (
        <div className="fixed bottom-6 left-1/2 transform -translate-x-1/2 z-30 px-4 py-2 bg-slate-900/90 backdrop-blur-md rounded-full text-white text-xs font-medium flex items-center gap-2 shadow-xl border border-slate-700">
          <Loader2 className="w-3.5 h-3.5 text-brand-400 animate-spin" />
          <span>Filtrare în curs...</span>
        </div>
      )}
    </div>
  );
};

export default App;
