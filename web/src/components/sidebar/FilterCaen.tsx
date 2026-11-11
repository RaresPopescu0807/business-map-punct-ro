import React, { useState, useEffect, useMemo } from 'react';
import { Briefcase } from 'lucide-react';
import type { CaenItem, FilterState } from '../../lib/types';
import { CONTROL_CLASS, Field, FilterHeading, SELECT_CLASS } from './fields';

interface CaenOption {
  code: string;
  name: string;
}

// The distinct sections or divisions of items, sorted by code.
function distinctOptions(items: CaenItem[], level: 'section' | 'division'): CaenOption[] {
  const names = new Map<string, string>();
  for (const item of items) {
    const code = item[`${level}_code`];
    if (code && !names.has(code)) names.set(code, item[`${level}_name`]);
  }
  return Array.from(names, ([code, name]) => ({ code, name })).sort((a, b) => a.code.localeCompare(b.code));
}

interface FilterCaenProps {
  filters: FilterState;
  onChange: (patch: Partial<FilterState>) => void;
}

export const FilterCaen: React.FC<FilterCaenProps> = ({ filters, onChange }) => {
  const [caenList, setCaenList] = useState<CaenItem[]>([]);

  useEffect(() => {
    fetch('/data/caen_rev2.json')
      .then((res) => res.json())
      .then((data: CaenItem[]) => setCaenList(data))
      .catch((err) => console.error('Failed to load CAEN JSON:', err));
  }, []);

  const sections = useMemo(() => distinctOptions(caenList, 'section'), [caenList]);

  // The divisions of the selected section, or all of them.
  const divisions = useMemo(() => {
    const section = filters.caenSection;
    const items = !section || section === 'ALL' ? caenList : caenList.filter((item) => item.section_code === section);
    return distinctOptions(items, 'division');
  }, [caenList, filters.caenSection]);

  return (
    <div className="space-y-3.5">
      <FilterHeading icon={Briefcase}>Domeniu de Activitate (CAEN)</FilterHeading>

      <Field label="Secțiune CAEN">
        <select
          value={filters.caenSection}
          onChange={(e) => onChange({ caenSection: e.target.value, caenDivision: '', caenCode: '' })}
          className={SELECT_CLASS}
        >
          <option value="ALL">Toate domeniile de activitate</option>
          {sections.map((s) => (
            <option key={s.code} value={s.code}>
              [{s.code}] {s.name}
            </option>
          ))}
        </select>
      </Field>

      <Field label="Diviziune (Ramură)">
        <select
          value={filters.caenDivision}
          onChange={(e) => onChange({ caenDivision: e.target.value, caenCode: '' })}
          className={SELECT_CLASS}
        >
          <option value="">Toate diviziunile</option>
          {divisions.map((d) => (
            <option key={d.code} value={d.code}>
              [{d.code}] {d.name}
            </option>
          ))}
        </select>
      </Field>

      <Field label="Cod Clasă Exact (4 cifre)">
        <input
          type="text"
          maxLength={4}
          value={filters.caenCode}
          onChange={(e) => onChange({ caenCode: e.target.value })}
          placeholder="ex: 6201, 5610, 4711..."
          className={CONTROL_CLASS}
        />
      </Field>
    </div>
  );
};
