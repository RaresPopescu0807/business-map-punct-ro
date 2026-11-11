import React from 'react';
import { MapPin } from 'lucide-react';
import { BUCHAREST_SECTORS, ROMANIAN_COUNTIES, type CountyInfo, type SectorInfo } from '../../lib/counties';
import type { FilterState } from '../../lib/types';
import { CONTROL_CLASS, Field, FilterHeading, SELECT_CLASS } from './fields';

// Bucharest's sectors are listed right after the whole city.
const BUCHAREST = ROMANIAN_COUNTIES.find((c) => c.code === 'B')!;

// A sector's option value; county options use the county name.
const SECTOR_PREFIX = 'sector:';

interface FilterLocationProps {
  filters: FilterState;
  onChange: (patch: Partial<FilterState>) => void;
  onCountySelect: (county: CountyInfo | null, sector?: SectorInfo | null) => void;
}

export const FilterLocation: React.FC<FilterLocationProps> = ({ filters, onChange, onCountySelect }) => {
  const selected = filters.sector !== null ? SECTOR_PREFIX + filters.sector : filters.judet;

  const handleSelect = (value: string) => {
    if (value.startsWith(SECTOR_PREFIX)) {
      const sector = BUCHAREST_SECTORS.find((s) => SECTOR_PREFIX + s.sector === value) ?? null;
      onCountySelect(BUCHAREST, sector);
    } else {
      // 'ALL' matches no county.
      onCountySelect(ROMANIAN_COUNTIES.find((c) => c.name === value) ?? null);
    }
  };

  return (
    <div className="space-y-3.5">
      <FilterHeading icon={MapPin}>Localizare Geografică</FilterHeading>

      <Field label="Județ">
        <select value={selected} onChange={(e) => handleSelect(e.target.value)} className={SELECT_CLASS}>
          <option value="ALL">Toată România (Național)</option>
          {ROMANIAN_COUNTIES.map((c) => (
            <React.Fragment key={c.code}>
              <option value={c.name}>
                {c.name} ({c.code})
              </option>
              {c === BUCHAREST &&
                BUCHAREST_SECTORS.map((s) => (
                  <option key={s.sector} value={SECTOR_PREFIX + s.sector}>
                    {c.name} – Sector {s.sector}
                  </option>
                ))}
            </React.Fragment>
          ))}
        </select>
      </Field>

      <Field label="Oraș / Comună">
        <input
          type="text"
          value={filters.localitate}
          onChange={(e) => onChange({ localitate: e.target.value })}
          placeholder="ex: Cluj-Napoca, Otopeni..."
          className={CONTROL_CLASS}
        />
      </Field>
    </div>
  );
};
