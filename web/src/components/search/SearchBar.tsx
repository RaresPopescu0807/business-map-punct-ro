import React, { useState, useEffect, useRef } from 'react';
import { Search, Loader2, MapPin } from 'lucide-react';
import { supabase } from '../../lib/supabase';
import { formatRON } from '../../lib/format';
import type { SearchResult } from '../../lib/types';

// Companies are searched for once the query has this many characters and has not changed
// for SEARCH_DELAY_MS; at most MAX_RESULTS of them are shown.
const MIN_QUERY_LENGTH = 2;
const SEARCH_DELAY_MS = 250;
const MAX_RESULTS = 8;

interface SearchBarProps {
  onSelectCompany: (company: SearchResult) => void;
}

export const SearchBar: React.FC<SearchBarProps> = ({ onSelectCompany }) => {
  const [query, setQuery] = useState('');
  const [results, setResults] = useState<SearchResult[]>([]);
  const [loading, setLoading] = useState(false);
  const [isOpen, setIsOpen] = useState(false);
  const containerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const handleClickOutside = (event: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(event.target as Node)) {
        setIsOpen(false);
      }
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

    const timer = setTimeout(async () => {
      setLoading(true);
      try {
        const { data, error } = await supabase.rpc('search_companies', {
          p_query: query.trim(),
          p_limit: MAX_RESULTS,
        });

        if (!error && data) {
          setResults(data);
          setIsOpen(true);
        }
      } catch (err) {
        console.error('Search error from Supabase:', err);
      } finally {
        setLoading(false);
      }
    }, SEARCH_DELAY_MS);

    return () => clearTimeout(timer);
  }, [query]);

  return (
    <div ref={containerRef} className="relative w-full">
      <div className="relative">
        <input
          type="text"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onFocus={() => results.length > 0 && setIsOpen(true)}
          placeholder="Caută companie (nume sau CUI)..."
          className="w-full pl-10 pr-9 py-2.5 bg-white/95 backdrop-blur-md rounded-xl border border-slate-200 shadow-sm text-sm text-slate-800 placeholder-slate-400 focus:outline-none focus:ring-2 focus:ring-brand-500 focus:border-brand-500 transition-all"
        />
        <Search className="w-4 h-4 text-slate-400 absolute left-3.5 top-3.5" />
        {loading && (
          <Loader2 className="w-4 h-4 text-brand-500 absolute right-3.5 top-3.5 animate-spin" />
        )}
      </div>

      {isOpen && results.length > 0 && (
        <div className="absolute top-full left-0 right-0 mt-2 bg-white rounded-xl shadow-xl border border-slate-100 max-h-80 overflow-y-auto z-50 divide-y divide-slate-100">
          {results.map((comp) => (
            <button
              key={comp.cui}
              onClick={() => {
                onSelectCompany(comp);
                setIsOpen(false);
                setQuery(comp.denumire);
              }}
              className="w-full text-left p-3 hover:bg-slate-50 transition-colors flex items-start justify-between gap-3 group"
            >
              <div className="space-y-0.5 min-w-0">
                <div className="flex items-center gap-2">
                  <span className="text-xs font-bold text-slate-600 bg-slate-100 px-1.5 py-0.5 rounded">
                    {comp.forma_juridica}
                  </span>
                  <span className="text-xs text-slate-400 font-mono">CUI: {comp.cui}</span>
                </div>
                <div className="font-semibold text-slate-900 text-sm truncate group-hover:text-brand-600 transition-colors">
                  {comp.denumire}
                </div>
                <div className="flex items-center gap-1.5 text-xs text-slate-500">
                  <MapPin className="w-3 h-3 text-slate-400" />
                  <span>{comp.localitate}, Jud. {comp.judet}</span>
                </div>
              </div>

              {comp.cifra_afaceri > 0 && (
                <div className="text-right flex-shrink-0">
                  <div className="text-xs font-bold text-slate-800">
                    {formatRON(comp.cifra_afaceri)}
                  </div>
                  <div className="text-[10px] text-slate-400">cifră afaceri</div>
                </div>
              )}
            </button>
          ))}
        </div>
      )}
    </div>
  );
};
