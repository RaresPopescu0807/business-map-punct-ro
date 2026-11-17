import React, { useState, useEffect, useMemo } from 'react';
import { Briefcase } from 'lucide-react';
import { supabase } from '../../lib/supabase';
import type { CaenItem, FilterState } from '../../lib/types';
import { CONTROL_CLASS, Field, FilterHeading, OptionButton, SELECT_CLASS } from './fields';

const REVISIONS = [
  { revision: 3, label: 'CAEN Rev.3 (2025)' },
  { revision: 2, label: 'CAEN Rev.2 (2008)' },
] as const;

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
  const revision = filters.caenRevision;
  // Each revision's sections and divisions, loaded when it is first chosen.
  const [caenLists, setCaenLists] = useState<Partial<Record<2 | 3, CaenItem[]>>>({});

  useEffect(() => {
    if (caenLists[revision]) return;
    supabase
      .from('caen_codes')
      .select('section_code, section_name, division_code, division_name')
      .eq('version', revision)
      .then(({ data, error }) => {
        if (error) console.error('Failed to load the CAEN codes:', error);
        else setCaenLists((lists) => ({ ...lists, [revision]: data }));
      });
  }, [revision, caenLists]);

  const caenList = useMemo(() => caenLists[revision] ?? [], [caenLists, revision]);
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

      {/* Section letters differ by revision, so switching clears the section. */}
      <Field label="Nomenclator">
        <div className="grid grid-cols-2 gap-1">
          {REVISIONS.map((option) => (
            <OptionButton
              key={option.revision}
              selected={revision === option.revision}
              onClick={() =>
                option.revision !== revision && onChange({ caenRevision: option.revision, caenSection: 'ALL', caenDivision: '' })
              }
            >
              {option.label}
            </OptionButton>
          ))}
        </div>
      </Field>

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
          placeholder="ex: 6210, 5611, 4711..."
          className={CONTROL_CLASS}
        />
      </Field>
    </div>
  );
};
