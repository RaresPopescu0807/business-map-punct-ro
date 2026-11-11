import React from 'react';
import { RotateCcw, Building2 } from 'lucide-react';
import { FilterLocation } from './FilterLocation';
import { FilterCaen } from './FilterCaen';
import { FilterFinancials } from './FilterFinancials';
import type { CountyInfo, SectorInfo } from '../../lib/counties';
import type { FilterState } from '../../lib/types';
import { formatRON } from '../../lib/format';

interface SidebarProps {
  isOpen: boolean;
  filters: FilterState;
  totalFilteredCount: number;
  totalTurnoverFiltered: number;
  totalEmployeesFiltered: number;
  onFiltersChange: (patch: Partial<FilterState>) => void;
  onCountySelect: (county: CountyInfo | null, sector?: SectorInfo | null) => void;
  onResetFilters: () => void;
}

// One of the totals above the filters.
const Stat: React.FC<{ label: string; valueClassName: string; children: React.ReactNode }> = ({
  label,
  valueClassName,
  children,
}) => (
  <div className="p-2 bg-white rounded-lg border border-slate-200/60 shadow-xs">
    <span className="text-[10px] text-slate-400 font-medium block">{label}</span>
    <div className={`text-sm font-bold ${valueClassName}`}>{children}</div>
  </div>
);

export const Sidebar: React.FC<SidebarProps> = ({
  isOpen,
  filters,
  totalFilteredCount,
  totalTurnoverFiltered,
  totalEmployeesFiltered,
  onFiltersChange,
  onCountySelect,
  onResetFilters,
}) => {
  // formatRON gives "<amount> <unit>", e.g. "2583.27 Miliarde RON".
  const [turnoverAmount, ...unitWords] = formatRON(totalTurnoverFiltered).split(' ');
  const turnoverUnit = unitWords.join(' ');

  return (
    <aside
      className={`fixed top-0 left-0 bottom-0 z-40 w-80 sm:w-96 bg-white/95 backdrop-blur-xl border-r border-slate-200/80 shadow-2xl flex flex-col transition-transform duration-300 ease-in-out ${
        isOpen ? 'translate-x-0' : '-translate-x-full'
      }`}
    >
      {/* Header */}
      <div className="p-5 border-b border-slate-100 flex items-center justify-between">
        <div className="flex items-center gap-2.5">
          <div className="w-8 h-8 rounded-lg bg-brand-600 flex items-center justify-center text-white shadow-md shadow-brand-500/30">
            <Building2 className="w-5 h-5" />
          </div>
          <div>
            <h1 className="text-base font-bold text-slate-900 leading-tight">Harta Afacerilor</h1>
            <p className="text-[11px] text-slate-500">România • 2025</p>
          </div>
        </div>

        <button
          onClick={onResetFilters}
          title="Resetează filtrele"
          className="p-1.5 text-slate-400 hover:text-slate-700 hover:bg-slate-100 rounded-lg transition-colors flex items-center gap-1 text-xs"
        >
          <RotateCcw className="w-3.5 h-3.5" />
          <span>Reset</span>
        </button>
      </div>

      {/* Aggregate Stats Card */}
      <div className="p-4 bg-slate-50 border-b border-slate-100 grid grid-cols-3 gap-2 text-center">
        <Stat label="Companii" valueClassName="text-slate-900">{totalFilteredCount.toLocaleString('ro-RO')}</Stat>
        {/* The spelled-out unit doesn't fit beside the number, so it goes on its own line */}
        <Stat label="Cifră Afaceri" valueClassName="text-brand-600">
          {turnoverAmount}
          <span className="block text-[10px] font-medium text-brand-600/70">{turnoverUnit}</span>
        </Stat>
        <Stat label="Salariați" valueClassName="text-slate-900">{totalEmployeesFiltered.toLocaleString('ro-RO')}</Stat>
      </div>

      {/* Scrollable Filters */}
      <div className="flex-1 overflow-y-auto p-5 space-y-6 divide-y divide-slate-100">
        <div>
          <FilterLocation filters={filters} onChange={onFiltersChange} onCountySelect={onCountySelect} />
        </div>

        <div className="pt-5">
          <FilterCaen filters={filters} onChange={onFiltersChange} />
        </div>

        <div className="pt-5">
          <FilterFinancials filters={filters} onChange={onFiltersChange} />
        </div>
      </div>
    </aside>
  );
};
