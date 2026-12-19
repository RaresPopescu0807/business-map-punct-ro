import React from 'react';
import { RotateCcw, Building2, PanelLeftClose } from 'lucide-react';
import { FilterLocation } from './FilterLocation';
import { FilterCaen } from './FilterCaen';
import { FilterFinancials } from './FilterFinancials';
import { FilterLegal } from './FilterLegal';
import type { CountyInfo, SectorInfo } from '../../lib/counties';
import type { FilterState, PlaceResult } from '../../lib/types';
import { formatRON } from '../../lib/format';
import { OptionButton } from './fields';

interface SidebarProps {
  isOpen: boolean;
  onClose: () => void;
  filters: FilterState;
  years: number[]; // the years the map shows, oldest first
  year: number | null; // the one it shows
  onYearChange: (year: number) => void;
  totalFilteredCount: number;
  totalTurnoverFiltered: number;
  totalEmployeesFiltered: number;
  totalNetResult: number;
  totalDebts: number;
  onFiltersChange: (patch: Partial<FilterState>) => void;
  onCountySelect: (county: CountyInfo | null, sector?: SectorInfo | null) => void;
  onPlaceSelect: (place: PlaceResult) => void;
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

// An amount in RON. formatRON gives "<amount> <unit>", e.g. "2583.27 Miliarde RON": the
// spelled-out unit doesn't fit beside the number, so it goes on its own line.
const MoneyStat: React.FC<{ label: string; amount: number; valueClassName: string }> = ({ label, amount, valueClassName }) => {
  const [number, ...unitWords] = formatRON(amount).split(' ');
  return (
    <Stat label={label} valueClassName={valueClassName}>
      {number}
      <span className="block text-[10px] font-medium opacity-70">{unitWords.join(' ')}</span>
    </Stat>
  );
};

export const Sidebar: React.FC<SidebarProps> = ({
  isOpen,
  onClose,
  filters,
  years,
  year,
  onYearChange,
  totalFilteredCount,
  totalTurnoverFiltered,
  totalEmployeesFiltered,
  totalNetResult,
  totalDebts,
  onFiltersChange,
  onCountySelect,
  onPlaceSelect,
  onResetFilters,
}) => {
  return (
    <aside
      className={`fixed top-0 left-0 bottom-0 z-40 w-80 sm:w-96 max-w-[calc(100vw-3rem)] short:overflow-y-auto overscroll-contain bg-white/95 backdrop-blur-xl border-r border-slate-200/80 shadow-2xl flex flex-col transition-transform duration-300 ease-in-out ${
        isOpen ? 'translate-x-0' : '-translate-x-full'
      }`}
    >
      {/* Header */}
      <div className="p-5 short:py-3 border-b border-slate-100 flex items-center justify-between">
        <div className="flex items-center gap-2.5">
          <div className="w-8 h-8 rounded-lg bg-brand-600 flex items-center justify-center text-white shadow-md shadow-brand-500/30">
            <Building2 className="w-5 h-5" />
          </div>
          <div>
            <h1 className="text-base font-bold text-slate-900 leading-tight">Harta Afacerilor</h1>
            <p className="text-[11px] text-slate-500">România{year !== null && ` • ${year}`}</p>
          </div>
        </div>

        <div className="flex items-center gap-1">
          <button
            onClick={onResetFilters}
            title="Resetează filtrele"
            className="p-1.5 text-slate-400 hover:text-slate-700 hover:bg-slate-100 rounded-lg transition-colors flex items-center gap-1 text-xs"
          >
            <RotateCcw className="w-3.5 h-3.5" />
            <span>Reset</span>
          </button>
          <button
            onClick={onClose}
            title="Închide panoul de filtre"
            className="w-9 h-9 flex items-center justify-center text-slate-400 hover:text-slate-700 hover:bg-slate-100 rounded-lg transition-colors"
          >
            <PanelLeftClose className="w-4.5 h-4.5" />
          </button>
        </div>
      </div>

      {/* The year the map shows: the companies that filed for it, where they were then */}
      {years.length > 1 && (
        <div className="px-4 pt-3 pb-1 bg-slate-50">
          <div className="grid gap-1.5" style={{ gridTemplateColumns: `repeat(${years.length}, minmax(0, 1fr))` }}>
            {years.map((option) => (
              <OptionButton key={option} selected={option === year} onClick={() => onYearChange(option)}>
                {option}
              </OptionButton>
            ))}
          </div>
        </div>
      )}

      {/* Aggregate Stats Card */}
      <div className="p-4 short:py-3 bg-slate-50 border-b border-slate-100 space-y-2 text-center">
        <div className="grid grid-cols-3 gap-2">
          <Stat label="Companii" valueClassName="text-slate-900">{totalFilteredCount.toLocaleString('ro-RO')}</Stat>
          <MoneyStat label="Cifră Afaceri" amount={totalTurnoverFiltered} valueClassName="text-brand-600" />
          <Stat label="Salariați" valueClassName="text-slate-900">{totalEmployeesFiltered.toLocaleString('ro-RO')}</Stat>
        </div>
        {/* Two cards as wide as the three above, centred under them. */}
        <div className="flex justify-center gap-2 [&>*]:w-[calc((100%-1rem)/3)]">
          <MoneyStat
            label="Profit Net"
            amount={totalNetResult}
            valueClassName={totalNetResult < 0 ? 'text-rose-600' : 'text-emerald-600'}
          />
          <MoneyStat label="Datorii" amount={totalDebts} valueClassName="text-rose-600" />
        </div>
      </div>

      {/* Scrollable Filters */}
      <div className="flex-1 overflow-y-auto short:flex-none short:overflow-visible p-5 space-y-6 divide-y divide-slate-100">
        <div>
          <FilterLocation
            filters={filters}
            onChange={onFiltersChange}
            onCountySelect={onCountySelect}
            onPlaceSelect={onPlaceSelect}
            year={year}
          />
        </div>

        <div className="pt-5">
          <FilterCaen filters={filters} onChange={onFiltersChange} />
        </div>

        <div className="pt-5">
          <FilterLegal filters={filters} onChange={onFiltersChange} />
        </div>

        <div className="pt-5">
          <FilterFinancials filters={filters} onChange={onFiltersChange} />
        </div>
      </div>
    </aside>
  );
};
