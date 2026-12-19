import React, { useEffect, useRef, useState } from 'react';
import { Loader2, MapPin, X } from 'lucide-react';
import { backend } from '../../lib/backend';
import { canNarrow, uatLabel } from '../../lib/places';
import type { FilterState, PlaceResult } from '../../lib/types';
import { CONTROL_CLASS, OptionButton } from './fields';

// Places are searched for once the query has this many characters and has not changed for
// SEARCH_DELAY_MS; at most MAX_RESULTS are shown.
const MIN_QUERY_LENGTH = 2;
const SEARCH_DELAY_MS = 250;
const MAX_RESULTS = 12;

// "the whole ..." of each UAT kind.
const WHOLE_UAT: Record<number, string> = { 1: 'Tot municipiul', 2: 'Tot orașul', 3: 'Toată comuna' };

interface FilterPlaceProps {
  filters: FilterState;
  onChange: (patch: Partial<FilterState>) => void;
  onPlaceSelect: (place: PlaceResult) => void;
  year: number | null; // the year the map shows
}

/** The commune, town, city or village filter: a search, or the chosen place. */
export const FilterPlace: React.FC<FilterPlaceProps> = ({ filters, onChange, onPlaceSelect, year }) => {
  const place = filters.place;
  if (!place) return <PlaceSearch county={filters.judet} year={year} onSelect={onPlaceSelect} />;

  const uat = uatLabel(place.uat, place.uatKind);
  return (
    <div className="space-y-2">
      <div className="flex items-start gap-2 px-3 py-2 bg-brand-50 border border-brand-200 rounded-lg">
        <MapPin className="w-4 h-4 mt-0.5 text-brand-600 flex-shrink-0" />
        <div className="min-w-0 flex-1">
          <div className="text-sm font-semibold text-slate-900 truncate">
            {place.wholeUat || !place.settlement ? uat : place.settlement}
          </div>
          <div className="text-xs text-slate-500 truncate">
            {!place.wholeUat && place.settlement ? `${uat}, ` : ''}Jud. {filters.judet}
          </div>
        </div>
        <button
          onClick={() => onChange({ place: null })}
          title="Șterge localitatea"
          className="p-0.5 text-slate-400 hover:text-slate-700 rounded"
        >
          <X className="w-4 h-4" />
        </button>
      </div>
      {canNarrow(place) && (
        <div className="grid grid-cols-2 gap-1.5">
          <OptionButton selected={!place.wholeUat} onClick={() => onChange({ place: { ...place, wholeUat: false } })}>
            Doar {place.settlement}
          </OptionButton>
          <OptionButton selected={place.wholeUat} onClick={() => onChange({ place: { ...place, wholeUat: true } })}>
            {WHOLE_UAT[place.uatKind] ?? 'Toată localitatea'}
          </OptionButton>
        </div>
      )}
    </div>
  );
};

/** Searches the places with companies in the year by name, those of the chosen county first. */
const PlaceSearch: React.FC<{ county: string; year: number | null; onSelect: (place: PlaceResult) => void }> = ({
  county,
  year,
  onSelect,
}) => {
  const [query, setQuery] = useState('');
  const [results, setResults] = useState<PlaceResult[]>([]);
  const [loading, setLoading] = useState(false);
  const [isOpen, setIsOpen] = useState(false);
  const containerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const handleClickOutside = (event: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(event.target as Node)) setIsOpen(false);
    };
    document.addEventListener('mousedown', handleClickOutside);
    return () => document.removeEventListener('mousedown', handleClickOutside);
  }, []);

  useEffect(() => {
    if (query.trim().length < MIN_QUERY_LENGTH) {
      setResults([]);
      setIsOpen(false);
      return;
    }
    let stale = false;
    const timer = setTimeout(async () => {
      setLoading(true);
      try {
        const found = await backend.searchPlaces(query.trim(), MAX_RESULTS, year);
        if (stale) return;
        const inCounty = (place: PlaceResult) => (place.judet === county ? 0 : 1);
        setResults([...found].sort((a, b) => inCounty(a) - inCounty(b)));
        setIsOpen(true);
      } catch (err) {
        console.error('Place search error:', err);
      } finally {
        if (!stale) setLoading(false);
      }
    }, SEARCH_DELAY_MS);
    return () => {
      stale = true;
      clearTimeout(timer);
    };
  }, [query, county, year]);

  return (
    <div ref={containerRef} className="relative">
      <input
        type="text"
        value={query}
        onChange={(e) => setQuery(e.target.value)}
        onFocus={() => results.length > 0 && setIsOpen(true)}
        placeholder="Caută oraș, comună sau sat..."
        className={`${CONTROL_CLASS} pr-9`}
      />
      {loading && <Loader2 className="w-4 h-4 text-brand-500 absolute right-3 top-2.5 animate-spin" />}
      <p className="mt-1 text-[11px] text-slate-400">sau apasă pe numele unei localități de pe hartă</p>

      {isOpen && (
        <div className="absolute top-10 left-0 right-0 bg-white rounded-lg shadow-xl border border-slate-100 max-h-72 overflow-y-auto z-50 divide-y divide-slate-100">
          {results.length === 0 && (
            <div className="p-3 text-xs text-slate-500">Nicio localitate cu firme{year ? ` în ${year}` : ''}</div>
          )}
          {results.map((place) => (
            <button
              key={`${place.judet}|${place.uat}|${place.uat_kind}|${place.settlement}`}
              onClick={() => {
                onSelect(place);
                setQuery('');
                setIsOpen(false);
              }}
              className="w-full text-left px-3 py-2 hover:bg-slate-50 flex items-center justify-between gap-3"
            >
              <div className="min-w-0">
                <div className="text-sm font-semibold text-slate-900 truncate">
                  {place.settlement || uatLabel(place.uat, place.uat_kind)}
                </div>
                <div className="text-xs text-slate-500 truncate">
                  {place.settlement ? `${uatLabel(place.uat, place.uat_kind)}, ` : ''}Jud. {place.judet}
                </div>
              </div>
              {place.companies !== undefined && (
                <span className="text-[11px] text-slate-400 flex-shrink-0">
                  {place.companies.toLocaleString('ro-RO')} firme
                </span>
              )}
            </button>
          ))}
        </div>
      )}
    </div>
  );
};
