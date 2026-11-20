import React from 'react';
import { Banknote } from 'lucide-react';
import { formatRON } from '../../lib/format';
import type { FilterState } from '../../lib/types';
import { EMPLOYEE_SLIDER_END, employeesAt, employeesPosition } from '../../lib/locations';
import { Field, FilterHeading, OptionButton, RangeSlider, Slider, SliderMarks } from './fields';

// The minimum turnover slider, in RON.
const TURNOVER_MAX = 50_000_000;
const TURNOVER_STEP = 100_000;
const TURNOVER_MARKS = [
  { at: 0, label: '0 RON' },
  { at: 10_000_000 / TURNOVER_MAX, label: '10 Milioane' },
  { at: 1, label: '50+ Milioane RON' },
];

// The employee slider's summary: "Oricâți", "0", "1 – 9", "250+".
function employeesLabel([low, high]: [number, number]): string {
  const min = employeesAt(low).toLocaleString('ro-RO');
  if (high === EMPLOYEE_SLIDER_END) return low === 0 ? 'Oricâți' : `${min}+`;
  const max = employeesAt(high).toLocaleString('ro-RO');
  return min === max ? min : `${min} – ${max}`;
}

// The marks under the employee slider.
const EMPLOYEE_MARKS = [0, 10, 100, 1000, 10_000];

interface FilterFinancialsProps {
  filters: FilterState;
  onChange: (patch: Partial<FilterState>) => void;
}

export const FilterFinancials: React.FC<FilterFinancialsProps> = ({ filters, onChange }) => {
  const { minTurnover, employees, profitOnly, lossOnly, negativeEquity } = filters;

  return (
    <div className="space-y-4">
      <FilterHeading icon={Banknote}>Financiar</FilterHeading>

      {/* Turnover Slider */}
      <div>
        <div className="flex items-center justify-between text-xs font-medium text-slate-600 mb-1">
          <span>Cifră de Afaceri Minimă</span>
          <span className="font-bold text-brand-600">{formatRON(minTurnover)}</span>
        </div>
        <Slider
          label="Cifră de afaceri minimă"
          max={TURNOVER_MAX}
          step={TURNOVER_STEP}
          value={minTurnover}
          onChange={(value) => onChange({ minTurnover: value })}
        />
        <SliderMarks marks={TURNOVER_MARKS} />
      </div>

      {/* Employee window */}
      <div>
        <div className="flex items-center justify-between text-xs font-medium text-slate-600 mb-1">
          <span>Număr Salariați</span>
          <span className="font-bold text-brand-600">{employeesLabel(employees)}</span>
        </div>
        <RangeSlider
          label="Număr salariați"
          last={EMPLOYEE_SLIDER_END}
          low={employees[0]}
          high={employees[1]}
          onChange={(low, high) => onChange({ employees: [low, high] })}
        />
        <SliderMarks
          marks={EMPLOYEE_MARKS.map((mark, i) => ({
            at: employeesPosition(mark) / EMPLOYEE_SLIDER_END,
            label: `${mark.toLocaleString('ro-RO')}${i === EMPLOYEE_MARKS.length - 1 ? '+' : ''}`,
          }))}
        />
      </div>

      {/* Profit and loss: at most one of them is on, so turning one on turns the other off. */}
      <Field label="Rezultat & Bilanț">
        <div className="grid grid-cols-2 gap-1">
          <OptionButton selected={profitOnly} onClick={() => onChange({ profitOnly: !profitOnly, lossOnly: false })}>
            Doar pe profit
          </OptionButton>
          <OptionButton selected={lossOnly} onClick={() => onChange({ lossOnly: !lossOnly, profitOnly: false })}>
            Doar pe pierdere
          </OptionButton>
          <OptionButton className="col-span-2" selected={negativeEquity} onClick={() => onChange({ negativeEquity: !negativeEquity })}>
            Capitaluri proprii negative
          </OptionButton>
        </div>
      </Field>
    </div>
  );
};
