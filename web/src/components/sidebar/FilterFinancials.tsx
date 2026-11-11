import React from 'react';
import { DollarSign } from 'lucide-react';
import { formatRON } from '../../lib/format';
import type { FilterState } from '../../lib/types';
import { FilterHeading } from './fields';

const LEGAL_FORMS = ['SRL', 'PFA', 'SA', 'II', 'IF'];

// The minimum turnover slider, in RON.
const TURNOVER_MAX = 50_000_000;
const TURNOVER_STEP = 100_000;

// The employee range buttons: a FilterState.employeeRange and its label.
const EMPLOYEE_RANGES = [
  { id: 'ALL', label: 'Oricâți' },
  { id: '0', label: '0 angajați' },
  { id: '1-9', label: '1 - 9 (Micro)' },
  { id: '10-49', label: '10 - 49 (Mici)' },
  { id: '50-249', label: '50 - 249 (Medii)' },
  { id: '250+', label: '250+ (Mari)' },
];

interface FilterFinancialsProps {
  filters: FilterState;
  onChange: (patch: Partial<FilterState>) => void;
}

export const FilterFinancials: React.FC<FilterFinancialsProps> = ({ filters, onChange }) => {
  const { legalForms, minTurnover, employeeRange, profitOnly, lossOnly } = filters;

  const toggleForm = (form: string) =>
    onChange({ legalForms: legalForms.includes(form) ? legalForms.filter((f) => f !== form) : [...legalForms, form] });

  return (
    <div className="space-y-4">
      <FilterHeading icon={DollarSign}>Financiar & Formă Juridică</FilterHeading>

      {/* Legal Form Badges */}
      <div>
        <label className="block text-xs font-medium text-slate-600 mb-1.5">Formă Juridică</label>
        {/* One equal column per form, spanning the sidebar like the employee ranges below */}
        <div className="grid grid-cols-5 gap-1.5">
          {LEGAL_FORMS.map((form) => {
            // No form selected means all of them.
            const isSelected = legalForms.length === 0 || legalForms.includes(form);
            return (
              <button
                key={form}
                onClick={() => toggleForm(form)}
                className={`py-1.5 text-xs font-bold text-center rounded-lg border transition-all ${
                  isSelected
                    ? 'bg-slate-900 text-white border-slate-900 shadow-sm'
                    : 'bg-white text-slate-500 border-slate-200 hover:bg-slate-50'
                }`}
              >
                {form}
              </button>
            );
          })}
        </div>
      </div>

      {/* Turnover Slider */}
      <div>
        <div className="flex items-center justify-between text-xs font-medium text-slate-600 mb-1">
          <span>Cifră de Afaceri Minimă</span>
          <span className="font-bold text-brand-600">{formatRON(minTurnover)}</span>
        </div>
        <input
          type="range"
          min={0}
          max={TURNOVER_MAX}
          step={TURNOVER_STEP}
          value={minTurnover}
          onChange={(e) => onChange({ minTurnover: Number(e.target.value) })}
          className="w-full accent-brand-600 cursor-pointer"
        />
        <div className="flex justify-between text-[10px] text-slate-400 mt-0.5">
          <span>0 RON</span>
          <span>10 Milioane</span>
          <span>50+ Milioane RON</span>
        </div>
      </div>

      {/* Employee Range */}
      <div>
        <label className="block text-xs font-medium text-slate-600 mb-1.5">Număr Salariați</label>
        <div className="grid grid-cols-3 gap-1">
          {EMPLOYEE_RANGES.map((range) => (
            <button
              key={range.id}
              onClick={() => onChange({ employeeRange: range.id })}
              className={`p-1.5 text-[11px] font-medium rounded-md border text-center transition-all ${
                employeeRange === range.id
                  ? 'bg-brand-50 border-brand-300 text-brand-700 font-bold'
                  : 'bg-white border-slate-200 text-slate-600 hover:bg-slate-50'
              }`}
            >
              {range.label}
            </button>
          ))}
        </div>
      </div>

      {/* Profit vs Loss: at most one of them is on, so turning one on turns the other off. */}
      <div className="flex gap-2 pt-1">
        <button
          onClick={() => onChange({ profitOnly: !profitOnly, lossOnly: false })}
          className={`flex-1 py-1.5 px-2.5 text-xs font-bold rounded-lg border transition-all ${
            profitOnly
              ? 'bg-emerald-600 text-white border-emerald-600 shadow-sm'
              : 'bg-white text-slate-600 border-slate-200 hover:bg-slate-50'
          }`}
        >
          Doar pe Profit
        </button>
        <button
          onClick={() => onChange({ lossOnly: !lossOnly, profitOnly: false })}
          className={`flex-1 py-1.5 px-2.5 text-xs font-bold rounded-lg border transition-all ${
            lossOnly
              ? 'bg-rose-600 text-white border-rose-600 shadow-sm'
              : 'bg-white text-slate-600 border-slate-200 hover:bg-slate-50'
          }`}
        >
          Doar pe Pierdere
        </button>
      </div>
    </div>
  );
};
