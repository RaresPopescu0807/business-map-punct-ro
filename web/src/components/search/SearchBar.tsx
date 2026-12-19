import React, { useState, useEffect, useRef } from 'react';
import { Search, Loader2, MapPin, X } from 'lucide-react';
import { backend } from '../../lib/backend';
import { formatOtherNames, formatRON } from '../../lib/format';
import type { SearchResult } from '../../lib/types';

// Companies are searched for once the query has this many characters and has not changed
// for SEARCH_DELAY_MS; at most MAX_RESULTS of them are shown.
const MIN_QUERY_LENGTH = 2;
const SEARCH_DELAY_MS = 250;
const MAX_RESULTS = 8;

interface SearchBarProps {
  year: number | null; // the year the map shows, whose companies are searched
  onSelectCompany: (company: SearchResult) => void;
}

export const SearchBar: React.FC<SearchBarProps> = ({ year, onSelectCompany }) => {
  const [query, setQuery] = useState('');
  const [results, setResults] = useState<SearchResult[]>([]);
  // The companies found only in other years than the one searched.
  const [otherYears, setOtherYears] = useState(0);
  // The query the results are for: null while there are none to show.
  const [resultsFor, setResultsFor] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [isOpen, setIsOpen] = useState(false);
  const [failed, setFailed] = useState(false);
  const containerRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  // The name of the company picked, which the input then shows: not searched for again.
  const picked = useRef<string | null>(null);

  useEffect(() => {
    const handleOutside = (event: PointerEvent) => {
      if (containerRef.current && !containerRef.current.contains(event.target as Node)) {
        setIsOpen(false);
      }
    };
    document.addEventListener('pointerdown', handleOutside);
    return () => document.removeEventListener('pointerdown', handleOutside);
  }, []);

  useEffect(() => {
    const trimmed = query.trim();
    if (trimmed.length < MIN_QUERY_LENGTH || query === picked.current) {
      setResults([]);
      setResultsFor(null);
      setLoading(false);
      if (query !== picked.current) setIsOpen(false);
      return;
    }

    // A slower answer to an earlier query must not replace this one's.
    let stale = false;
    const timer = setTimeout(async () => {
      setLoading(true);
      try {
        const found = await backend.searchCompanies(trimmed, MAX_RESULTS, year);
        if (stale) return;
        setResults(found.companies);
        setOtherYears(found.otherYears);
        setResultsFor(trimmed);
        setFailed(false);
        setIsOpen(true);
      } catch (err) {
        console.error('Search error:', err);
        if (!stale) {
          setFailed(true);
          setIsOpen(true);
        }
      } finally {
        if (!stale) setLoading(false);
      }
    }, SEARCH_DELAY_MS);

    return () => {
      stale = true;
      clearTimeout(timer);
    };
  }, [query, year]);

  const select = (company: SearchResult) => {
    picked.current = company.denumire;
    setQuery(company.denumire);
    setIsOpen(false);
    // Hides a phone's keyboard, which would cover the company.
    inputRef.current?.blur();
    onSelectCompany(company);
  };

  const clear = () => {
    picked.current = null;
    setQuery('');
    setFailed(false);
    inputRef.current?.focus();
  };

  const showEmpty = !loading && resultsFor !== null && results.length === 0 && otherYears === 0;
  const showOtherYears = !loading && resultsFor !== null && otherYears > 0;

  return (
    <div ref={containerRef} className="relative w-full">
      <div className="relative">
        <input
          ref={inputRef}
          type="text"
          inputMode="search"
          enterKeyHint="search"
          autoComplete="off"
          autoCorrect="off"
          spellCheck={false}
          value={query}
          onChange={(e) => {
            picked.current = null;
            setQuery(e.target.value);
          }}
          onFocus={() => (results.length > 0 || showEmpty || showOtherYears) && setIsOpen(true)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && results.length > 0) select(results[0]);
            else if (e.key === 'Escape') setIsOpen(false);
          }}
          placeholder="Caută după nume sau CUI"
          className="w-full h-11 pl-10 pr-10 bg-white/95 backdrop-blur-md rounded-xl border border-slate-200 shadow-sm text-sm text-slate-800 placeholder-slate-400 focus:outline-none focus:ring-2 focus:ring-brand-500 focus:border-brand-500 transition-all"
        />
        <Search className="w-4 h-4 text-slate-400 absolute left-3.5 top-1/2 -translate-y-1/2 pointer-events-none" />
        {loading ? (
          <Loader2 className="w-4 h-4 text-brand-500 absolute right-3.5 top-1/2 -translate-y-1/2 animate-spin" />
        ) : (
          query && (
            <button
              type="button"
              onClick={clear}
              title="Șterge căutarea"
              className="absolute right-1.5 top-1/2 -translate-y-1/2 w-8 h-8 flex items-center justify-center rounded-lg text-slate-400 hover:text-slate-700 hover:bg-slate-100"
            >
              <X className="w-4 h-4" />
            </button>
          )
        )}
      </div>

      {isOpen && (results.length > 0 || showEmpty || showOtherYears || failed) && (
        <div className="absolute top-full left-0 right-0 mt-2 bg-white rounded-xl shadow-xl border border-slate-100 max-h-[min(20rem,calc(100dvh-5rem))] overflow-y-auto overscroll-contain z-50 divide-y divide-slate-100">
          {failed && <div className="p-3 text-xs text-rose-600">Căutarea nu a reușit. Încearcă din nou.</div>}
          {!failed && showEmpty && (
            <div className="p-3 text-xs text-slate-500">Nicio companie găsită pentru „{resultsFor}”</div>
          )}
          {!failed && results.map((comp) => (
            <button
              key={comp.cui}
              onClick={() => select(comp)}
              className="w-full text-left p-3 hover:bg-slate-50 transition-colors space-y-0.5 group"
            >
              <div className="flex items-center gap-2 whitespace-nowrap">
                <span className="text-xs font-bold text-slate-600 bg-slate-100 px-1.5 py-0.5 rounded">
                  {comp.forma_juridica}
                </span>
                <span className="text-xs text-slate-400 font-mono">CUI: {comp.cui}</span>
                {comp.cifra_afaceri > 0 && (
                  <span className="ml-auto text-xs font-bold text-slate-800" title="Cifră de afaceri">
                    {formatRON(comp.cifra_afaceri)}
                  </span>
                )}
              </div>
              <div className="font-semibold text-slate-900 text-sm truncate group-hover:text-brand-600 transition-colors">
                {comp.denumire}
              </div>
              {comp.alte_denumiri.length > 0 && (
                <div className="text-[11px] text-slate-400 truncate">{formatOtherNames(comp.alte_denumiri)}</div>
              )}
              <div className="flex items-center gap-1.5 text-xs text-slate-500 min-w-0">
                <MapPin className="w-3 h-3 text-slate-400 flex-shrink-0" />
                <span className="truncate">{comp.localitate}, Jud. {comp.judet}</span>
              </div>
            </button>
          ))}
          {!failed && showOtherYears && (
            <div className="p-3 text-xs text-slate-500">
              {otherYears === 1 ? 'O firmă găsită' : `${otherYears.toLocaleString('ro-RO')} ${otherYears % 100 >= 20 || otherYears % 100 === 0 ? 'de ' : ''}firme găsite`} doar în alți ani
            </div>
          )}
        </div>
      )}
    </div>
  );
};
