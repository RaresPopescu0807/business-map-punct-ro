import React from 'react';
import { RotateCcw, Download, Building2 } from 'lucide-react';
import { FilterLocation } from './FilterLocation';
import { FilterCaen } from './FilterCaen';
import { FilterFinancials } from './FilterFinancials';
import type { CountyInfo } from '../../lib/counties';
import type { FilterState } from '../../lib/types';
import { formatRON } from '../../lib/colors';

interface SidebarProps {
  isOpen: boolean;
  filters: FilterState;
  selectedEmpRange: string;
  totalFilteredCount: number;
  totalTurnoverFiltered: number;
  totalEmployeesFiltered: number;
  onCountySelect: (county: CountyInfo | null) => void;
  onLocalitateChange: (loc: string) => void;
  onSectorChange: (sec: number | null) => void;
  onSectionChange: (sec: string) => void;
  onDivisionChange: (div: string) => void;
  onCodeChange: (code: string) => void;
  onLegalFormsChange: (forms: string[]) => void;
  onHasFinancialsToggle: (val: boolean) => void;
  onMinTurnoverChange: (val: number) => void;
  onEmpRangeChange: (range: string) => void;
  onProfitOnlyToggle: (val: boolean) => void;
  onLossOnlyToggle: (val: boolean) => void;
  onResetFilters: () => void;
  onExportCsv: () => void;
}

export const Sidebar: React.FC<SidebarProps> = ({
  isOpen,
  filters,
  selectedEmpRange,
  totalFilteredCount,
  totalTurnoverFiltered,
  totalEmployeesFiltered,
  onCountySelect,
  onLocalitateChange,
  onSectorChange,
  onSectionChange,
  onDivisionChange,
  onCodeChange,
  onLegalFormsChange,
  onHasFinancialsToggle,
  onMinTurnoverChange,
  onEmpRangeChange,
  onProfitOnlyToggle,
  onLossOnlyToggle,
  onResetFilters,
  onExportCsv,
}) => {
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
        <div className="p-2 bg-white rounded-lg border border-slate-200/60 shadow-xs">
          <span className="text-[10px] text-slate-400 font-medium block">Companii</span>
          <span className="text-sm font-bold text-slate-900">{totalFilteredCount.toLocaleString('ro-RO')}</span>
        </div>
        <div className="p-2 bg-white rounded-lg border border-slate-200/60 shadow-xs">
          <span className="text-[10px] text-slate-400 font-medium block">Cifră Afaceri</span>
          <span className="text-sm font-bold text-brand-600 truncate block">{formatRON(totalTurnoverFiltered)}</span>
        </div>
        <div className="p-2 bg-white rounded-lg border border-slate-200/60 shadow-xs">
          <span className="text-[10px] text-slate-400 font-medium block">Salariați</span>
          <span className="text-sm font-bold text-slate-900">{totalEmployeesFiltered.toLocaleString('ro-RO')}</span>
        </div>
      </div>

      {/* Scrollable Filters */}
      <div className="flex-1 overflow-y-auto p-5 space-y-6 divide-y divide-slate-100">
        <div>
          <FilterLocation
            selectedJudet={filters.judet}
            selectedLocalitate={filters.localitate}
            selectedSector={filters.sector}
            onCountySelect={onCountySelect}
            onLocalitateChange={onLocalitateChange}
            onSectorChange={onSectorChange}
          />
        </div>

        <div className="pt-5">
          <FilterCaen
            selectedSection={filters.caenSection}
            selectedDivision={filters.caenDivision}
            selectedCode={filters.caenCode}
            onSectionChange={onSectionChange}
            onDivisionChange={onDivisionChange}
            onCodeChange={onCodeChange}
          />
        </div>

        <div className="pt-5">
          <FilterFinancials
            selectedLegalForms={filters.legalForms}
            hasFinancialsOnly={filters.hasFinancialsOnly}
            minTurnover={filters.minTurnover}
            selectedEmpRange={selectedEmpRange}
            profitOnly={filters.profitOnly}
            lossOnly={filters.lossOnly}
            onLegalFormsChange={onLegalFormsChange}
            onHasFinancialsToggle={onHasFinancialsToggle}
            onMinTurnoverChange={onMinTurnoverChange}
            onEmpRangeChange={onEmpRangeChange}
            onProfitOnlyToggle={onProfitOnlyToggle}
            onLossOnlyToggle={onLossOnlyToggle}
          />
        </div>
      </div>

      {/* Footer Action */}
      <div className="p-4 border-t border-slate-100 bg-white">
        <button
          onClick={onExportCsv}
          className="w-full py-2.5 px-4 bg-slate-900 hover:bg-slate-800 text-white rounded-xl font-semibold text-xs flex items-center justify-center gap-2 shadow-sm transition-all"
        >
          <Download className="w-4 h-4" />
          <span>Exportă Companii Filtrate (CSV)</span>
        </button>
      </div>
    </aside>
  );
};
