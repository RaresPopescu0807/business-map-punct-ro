import React from 'react';
import { DollarSign, ShieldCheck } from 'lucide-react';
import { formatRON } from '../../lib/colors';

interface FilterFinancialsProps {
  selectedLegalForms: string[];
  hasFinancialsOnly: boolean;
  minTurnover: number;
  selectedEmpRange: string;
  profitOnly: boolean;
  lossOnly: boolean;
  onLegalFormsChange: (forms: string[]) => void;
  onHasFinancialsToggle: (val: boolean) => void;
  onMinTurnoverChange: (val: number) => void;
  onEmpRangeChange: (range: string) => void;
  onProfitOnlyToggle: (val: boolean) => void;
  onLossOnlyToggle: (val: boolean) => void;
}

const ALL_FORMS = ['SRL', 'PFA', 'SA', 'II', 'IF'];

export const FilterFinancials: React.FC<FilterFinancialsProps> = ({
  selectedLegalForms,
  hasFinancialsOnly,
  minTurnover,
  selectedEmpRange,
  profitOnly,
  lossOnly,
  onLegalFormsChange,
  onHasFinancialsToggle,
  onMinTurnoverChange,
  onEmpRangeChange,
  onProfitOnlyToggle,
  onLossOnlyToggle,
}) => {
  const toggleForm = (form: string) => {
    if (selectedLegalForms.includes(form)) {
      onLegalFormsChange(selectedLegalForms.filter((f) => f !== form));
    } else {
      onLegalFormsChange([...selectedLegalForms, form]);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex items-center gap-2 text-xs font-bold uppercase tracking-wider text-slate-500">
        <DollarSign className="w-3.5 h-3.5 text-slate-400" />
        Financiar & Formă Juridică
      </div>

      {/* Legal Form Badges */}
      <div>
        <label className="block text-xs font-medium text-slate-600 mb-1.5">Formă Juridică</label>
        <div className="flex flex-wrap gap-1.5">
          {ALL_FORMS.map((form) => {
            const isSelected = selectedLegalForms.length === 0 || selectedLegalForms.includes(form);
            return (
              <button
                key={form}
                onClick={() => toggleForm(form)}
                className={`px-3 py-1 text-xs font-bold rounded-lg border transition-all ${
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

      {/* Filed Balance Sheet Toggle */}
      <div className="p-3 bg-slate-50 rounded-xl border border-slate-100 flex items-center justify-between">
        <div className="flex items-center gap-2">
          <ShieldCheck className="w-4 h-4 text-emerald-600" />
          <div>
            <span className="text-xs font-bold text-slate-800 block">Doar companii cu bilanț</span>
            <span className="text-[11px] text-slate-400 block">Exclude entități fără bilanț</span>
          </div>
        </div>
        <button
          onClick={() => onHasFinancialsToggle(!hasFinancialsOnly)}
          className={`w-10 h-6 flex items-center rounded-full p-1 transition-colors ${
            hasFinancialsOnly ? 'bg-brand-600' : 'bg-slate-300'
          }`}
        >
          <div
            className={`bg-white w-4 h-4 rounded-full shadow-md transform transition-transform ${
              hasFinancialsOnly ? 'translate-x-4' : 'translate-x-0'
            }`}
          />
        </button>
      </div>

      {/* Turnover Slider */}
      <div>
        <div className="flex items-center justify-between text-xs font-medium text-slate-600 mb-1">
          <span>Cifră de Afaceri Minimă</span>
          <span className="font-bold text-brand-600">{formatRON(minTurnover)}</span>
        </div>
        <input
          type="range"
          min="0"
          max="50000000"
          step="100000"
          value={minTurnover}
          onChange={(e) => onMinTurnoverChange(Number(e.target.value))}
          className="w-full accent-brand-600 cursor-pointer"
        />
        <div className="flex justify-between text-[10px] text-slate-400 mt-0.5">
          <span>0 RON</span>
          <span>10 Mil</span>
          <span>50+ Mil RON</span>
        </div>
      </div>

      {/* Employee Range */}
      <div>
        <label className="block text-xs font-medium text-slate-600 mb-1.5">Număr Salariați</label>
        <div className="grid grid-cols-3 gap-1">
          {[
            { id: 'ALL', label: 'Oricâți' },
            { id: '0', label: '0 angajați' },
            { id: '1-9', label: '1 - 9 (Micro)' },
            { id: '10-49', label: '10 - 49 (Mici)' },
            { id: '50-249', label: '50 - 249 (Medii)' },
            { id: '250+', label: '250+ (Mari)' },
          ].map((item) => (
            <button
              key={item.id}
              onClick={() => onEmpRangeChange(item.id)}
              className={`p-1.5 text-[11px] font-medium rounded-md border text-center transition-all ${
                selectedEmpRange === item.id
                  ? 'bg-brand-50 border-brand-300 text-brand-700 font-bold'
                  : 'bg-white border-slate-200 text-slate-600 hover:bg-slate-50'
              }`}
            >
              {item.label}
            </button>
          ))}
        </div>
      </div>

      {/* Profit vs Loss */}
      <div className="flex gap-2 pt-1">
        <button
          onClick={() => onProfitOnlyToggle(!profitOnly)}
          className={`flex-1 py-1.5 px-2.5 text-xs font-bold rounded-lg border transition-all ${
            profitOnly
              ? 'bg-emerald-600 text-white border-emerald-600 shadow-sm'
              : 'bg-white text-slate-600 border-slate-200 hover:bg-slate-50'
          }`}
        >
          Doar pe Profit
        </button>
        <button
          onClick={() => onLossOnlyToggle(!lossOnly)}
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
