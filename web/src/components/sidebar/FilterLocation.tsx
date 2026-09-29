import React from 'react';
import { MapPin } from 'lucide-react';
import { ROMANIAN_COUNTIES, type CountyInfo } from '../../lib/counties';

interface FilterLocationProps {
  selectedJudet: string;
  selectedLocalitate: string;
  selectedSector: number | null;
  onCountySelect: (county: CountyInfo | null) => void;
  onLocalitateChange: (localitate: string) => void;
  onSectorChange: (sector: number | null) => void;
}

export const FilterLocation: React.FC<FilterLocationProps> = ({
  selectedJudet,
  selectedLocalitate,
  selectedSector,
  onCountySelect,
  onLocalitateChange,
  onSectorChange,
}) => {
  const isBucharest = selectedJudet.toLowerCase() === 'bucureşti' || selectedJudet.toLowerCase() === 'bucuresti';

  return (
    <div className="space-y-3.5">
      <div className="flex items-center gap-2 text-xs font-bold uppercase tracking-wider text-slate-500">
        <MapPin className="w-3.5 h-3.5 text-slate-400" />
        Localizare Geografică
      </div>

      {/* County Picker */}
      <div>
        <label className="block text-xs font-medium text-slate-600 mb-1">Județ</label>
        <select
          value={selectedJudet}
          onChange={(e) => {
            const val = e.target.value;
            if (!val || val === 'ALL') {
              onCountySelect(null);
            } else {
              const county = ROMANIAN_COUNTIES.find((c) => c.name === val) || null;
              onCountySelect(county);
            }
          }}
          className="w-full px-3 py-2 bg-slate-50 border border-slate-200 rounded-lg text-sm text-slate-800 focus:outline-none focus:ring-2 focus:ring-brand-500"
        >
          <option value="ALL">Toată România (Național)</option>
          {ROMANIAN_COUNTIES.map((c) => (
            <option key={c.code} value={c.name}>
              {c.name} ({c.code})
            </option>
          ))}
        </select>
      </div>

      {/* Bucharest Sector Selector */}
      {isBucharest && (
        <div className="animate-in fade-in duration-200">
          <label className="block text-xs font-medium text-slate-600 mb-1">Sector București</label>
          <div className="grid grid-cols-6 gap-1">
            {[1, 2, 3, 4, 5, 6].map((s) => (
              <button
                key={s}
                onClick={() => onSectorChange(selectedSector === s ? null : s)}
                className={`py-1.5 text-xs font-bold rounded-md transition-colors ${
                  selectedSector === s
                    ? 'bg-brand-600 text-white'
                    : 'bg-slate-100 text-slate-700 hover:bg-slate-200'
                }`}
              >
                S{s}
              </button>
            ))}
          </div>
        </div>
      )}

      {/* Locality search input */}
      <div>
        <label className="block text-xs font-medium text-slate-600 mb-1">Oraș / Comună</label>
        <input
          type="text"
          value={selectedLocalitate}
          onChange={(e) => onLocalitateChange(e.target.value)}
          placeholder="ex: Cluj-Napoca, Otopeni..."
          className="w-full px-3 py-2 bg-slate-50 border border-slate-200 rounded-lg text-sm text-slate-800 placeholder-slate-400 focus:outline-none focus:ring-2 focus:ring-brand-500"
        />
      </div>
    </div>
  );
};
