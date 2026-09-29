import React, { useState, useEffect } from 'react';
import { Briefcase } from 'lucide-react';
import type { CaenItem } from '../../lib/types';

interface FilterCaenProps {
  selectedSection: string;
  selectedDivision: string;
  selectedCode: string;
  onSectionChange: (sec: string) => void;
  onDivisionChange: (div: string) => void;
  onCodeChange: (code: string) => void;
}

export const FilterCaen: React.FC<FilterCaenProps> = ({
  selectedSection,
  selectedDivision,
  selectedCode,
  onSectionChange,
  onDivisionChange,
  onCodeChange,
}) => {
  const [caenList, setCaenList] = useState<CaenItem[]>([]);
  const [sections, setSections] = useState<{ code: string; name: string }[]>([]);
  const [divisions, setDivisions] = useState<{ code: string; name: string }[]>([]);

  useEffect(() => {
    fetch('/data/caen_rev2.json')
      .then((res) => res.json())
      .then((data: CaenItem[]) => {
        setCaenList(data);

        // Extract unique sections
        const secMap = new Map<string, string>();
        data.forEach((item) => {
          if (item.section_code && !secMap.has(item.section_code)) {
            secMap.set(item.section_code, item.section_name);
          }
        });
        const secs = Array.from(secMap.entries()).map(([code, name]) => ({ code, name }));
        secs.sort((a, b) => a.code.localeCompare(b.code));
        setSections(secs);
      })
      .catch((err) => console.error('Failed to load CAEN JSON:', err));
  }, []);

  // Update divisions whenever selected section changes
  useEffect(() => {
    if (!selectedSection || selectedSection === 'ALL') {
      const divMap = new Map<string, string>();
      caenList.forEach((item) => {
        if (item.division_code && !divMap.has(item.division_code)) {
          divMap.set(item.division_code, item.division_name);
        }
      });
      const divs = Array.from(divMap.entries()).map(([code, name]) => ({ code, name }));
      divs.sort((a, b) => a.code.localeCompare(b.code));
      setDivisions(divs);
    } else {
      const divMap = new Map<string, string>();
      caenList
        .filter((item) => item.section_code === selectedSection)
        .forEach((item) => {
          if (item.division_code && !divMap.has(item.division_code)) {
            divMap.set(item.division_code, item.division_name);
          }
        });
      const divs = Array.from(divMap.entries()).map(([code, name]) => ({ code, name }));
      divs.sort((a, b) => a.code.localeCompare(b.code));
      setDivisions(divs);
    }
  }, [selectedSection, caenList]);

  return (
    <div className="space-y-3.5">
      <div className="flex items-center gap-2 text-xs font-bold uppercase tracking-wider text-slate-500">
        <Briefcase className="w-3.5 h-3.5 text-slate-400" />
        Domeniu de Activitate (CAEN)
      </div>

      {/* Section Picker */}
      <div>
        <label className="block text-xs font-medium text-slate-600 mb-1">Secțiune CAEN</label>
        <select
          value={selectedSection}
          onChange={(e) => {
            onSectionChange(e.target.value);
            onDivisionChange('');
            onCodeChange('');
          }}
          className="w-full px-3 py-2 bg-slate-50 border border-slate-200 rounded-lg text-sm text-slate-800 focus:outline-none focus:ring-2 focus:ring-brand-500"
        >
          <option value="ALL">Toate domeniile de activitate</option>
          {sections.map((s) => (
            <option key={s.code} value={s.code}>
              [{s.code}] {s.name}
            </option>
          ))}
        </select>
      </div>

      {/* Division Picker */}
      <div>
        <label className="block text-xs font-medium text-slate-600 mb-1">Diviziune (Ramură)</label>
        <select
          value={selectedDivision}
          onChange={(e) => {
            onDivisionChange(e.target.value);
            onCodeChange('');
          }}
          className="w-full px-3 py-2 bg-slate-50 border border-slate-200 rounded-lg text-sm text-slate-800 focus:outline-none focus:ring-2 focus:ring-brand-500"
        >
          <option value="">Toate diviziunile</option>
          {divisions.map((d) => (
            <option key={d.code} value={d.code}>
              [{d.code}] {d.name}
            </option>
          ))}
        </select>
      </div>

      {/* Specific CAEN code input */}
      <div>
        <label className="block text-xs font-medium text-slate-600 mb-1">Cod Clasă Exact (4 cifre)</label>
        <input
          type="text"
          maxLength={4}
          value={selectedCode}
          onChange={(e) => onCodeChange(e.target.value)}
          placeholder="ex: 6201, 5610, 4711..."
          className="w-full px-3 py-2 bg-slate-50 border border-slate-200 rounded-lg text-sm text-slate-800 placeholder-slate-400 focus:outline-none focus:ring-2 focus:ring-brand-500"
        />
      </div>
    </div>
  );
};
