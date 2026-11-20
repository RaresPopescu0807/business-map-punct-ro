import React, { useEffect, useState } from 'react';
import { BarChart3, Table2 } from 'lucide-react';

import { backend } from '../../lib/backend';
import { formatCompact, formatRON } from '../../lib/format';
import { ANAF_FLAGS, type CompanyYear } from '../../lib/types';

// Histories fetched while the page is open, by CUI.
const histories = new Map<number, Promise<CompanyYear[]>>();

function fetchHistory(cui: number): Promise<CompanyYear[]> {
  let history = histories.get(cui);
  if (!history) {
    history = backend.companyHistory(cui);
    histories.set(cui, history);
    history.catch(() => histories.delete(cui));
  }
  return history;
}

interface Measure {
  title: string;
  value: (row: CompanyYear) => number;
  format: (value: number) => string;
}

const MEASURES: Measure[] = [
  { title: 'Cifră de afaceri', value: (row) => row.cifra_afaceri, format: formatRON },
  { title: 'Rezultat net', value: (row) => row.rezultat_net, format: formatRON },
  { title: 'Salariați', value: (row) => row.numar_salariati, format: (value) => value.toLocaleString('ro-RO') },
  { title: 'Datorii', value: (row) => row.datorii, format: formatRON },
];

// Column colours: the year the popup shows in full, the others a lighter step. Losses are red.
const COLORS = {
  positive: { shown: '#2a78d6', other: '#86b6ef' },
  negative: { shown: '#e34948', other: '#f19c9b' },
};

// The smallest round number (1, 2, 2.5 or 5 times a power of ten) that is at least value.
function niceCeil(value: number): number {
  if (value <= 0) return 0;
  const power = 10 ** Math.floor(Math.log10(value));
  return [1, 2, 2.5, 5, 10].find((step) => step * power >= value)! * power;
}

// The company's numbers in every year the map shows, as small column charts or a table.
export const CompanyHistory: React.FC<{ cui: number; shownYear: number; years: number[] }> = ({
  cui,
  shownYear,
  years,
}) => {
  const [history, setHistory] = useState<{ cui: number; rows: CompanyYear[] } | null>(null);
  const [failedCui, setFailedCui] = useState<number | null>(null);
  const [asTable, setAsTable] = useState(false);

  useEffect(() => {
    let stale = false;
    fetchHistory(cui)
      .then((rows) => !stale && setHistory({ cui, rows }))
      .catch((err) => {
        console.error(`Failed to load the history of ${cui}:`, err);
        if (!stale) setFailedCui(cui);
      });
    return () => {
      stale = true;
    };
  }, [cui]);

  // Until the new company's history arrives, the previous one stays, dimmed.
  const loading = history?.cui !== cui;
  const failed = failedCui === cui;
  const rows = new Map((history?.rows ?? []).map((row) => [row.an, row]));
  const allYears = [...new Set([...years, ...rows.keys()])].sort((first, second) => first - second);
  if (allYears.length < 2) return null;

  return (
    <div>
      <div className="flex items-center justify-between mb-3">
        <span className="text-xs font-bold uppercase tracking-wider text-slate-500">
          Evoluție {allYears[0]}–{allYears[allYears.length - 1]}
        </span>
        <div className="flex p-0.5 rounded-lg border border-slate-200 bg-slate-50">
          {[
            { table: false, label: 'Grafice', icon: BarChart3 },
            { table: true, label: 'Tabel', icon: Table2 },
          ].map(({ table, label, icon: Icon }) => (
            <button
              key={label}
              type="button"
              onClick={() => setAsTable(table)}
              className={`flex items-center gap-1 px-2 py-0.5 rounded-md text-[11px] font-medium transition-colors ${
                asTable === table ? 'bg-white text-slate-800 shadow-sm' : 'text-slate-500 hover:text-slate-700'
              }`}
            >
              <Icon className="w-3.5 h-3.5" />
              {label}
            </button>
          ))}
        </div>
      </div>

      {failed ? (
        <p className="text-xs text-slate-500">Istoricul pe ani nu a putut fi încărcat.</p>
      ) : (
        <div className={`transition-opacity ${loading ? 'opacity-50' : ''}`}>
          {asTable ? (
            <HistoryTable years={allYears} rows={rows} shownYear={shownYear} />
          ) : (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              {MEASURES.map((measure) => (
                <YearColumns
                  key={measure.title}
                  measure={measure}
                  years={allYears}
                  rows={rows}
                  shownYear={shownYear}
                  loading={loading}
                />
              ))}
            </div>
          )}
        </div>
      )}
    </div>
  );
};

// One measure across the years: a column per year rising from zero, losses hanging below it.
// Pointing at a year shows its value in the corner; otherwise the shown year's.
const YearColumns: React.FC<{
  measure: Measure;
  years: number[];
  rows: Map<number, CompanyYear>;
  shownYear: number;
  loading: boolean;
}> = ({ measure, years, rows, shownYear, loading }) => {
  const [pointed, setPointed] = useState<number | null>(null);

  const values = years.map((year) => {
    const row = rows.get(year);
    return row ? measure.value(row) : null;
  });
  const known = values.filter((value): value is number => value !== null);
  const top = niceCeil(Math.max(0, ...known));
  const bottom = -niceCeil(Math.max(0, ...known.map((value) => -value)));
  const range = top - bottom || 1;
  const zero = (top / range) * 100; // % from the top of the plot
  const percent = (value: number) => (Math.abs(value) / range) * 100;

  const describe = (year: number) => {
    const value = values[years.indexOf(year)];
    return value === null ? 'fără bilanț' : measure.format(value);
  };
  const readoutYear = pointed ?? shownYear;

  // The zero tick only where it does not crowd the top or bottom one.
  const ticks = [
    ...(top > 0 ? [{ value: top, at: 0 }] : []),
    ...(zero > 15 && zero < 85 ? [{ value: 0, at: zero }] : []),
    ...(bottom < 0 ? [{ value: bottom, at: 100 }] : []),
  ];

  return (
    <div role="group" aria-label={measure.title} className="p-3 rounded-xl border border-slate-200 bg-white">
      <div className="flex items-baseline justify-between gap-2 text-xs">
        <span className="font-semibold text-slate-600 whitespace-nowrap">{measure.title}</span>
        <span className="font-semibold text-slate-900 truncate">
          {loading ? '…' : `${readoutYear}: ${describe(readoutYear)}`}
        </span>
      </div>

      <div className="mt-3 flex">
        {/* Value axis */}
        <div className="relative w-10 h-20 flex-shrink-0">
          {ticks.map((tick) => (
            <span
              key={tick.at}
              className="absolute right-1.5 -translate-y-1/2 text-[10px] leading-none text-slate-400 tabular-nums whitespace-nowrap"
              style={{ top: `${tick.at}%` }}
            >
              {formatCompact(tick.value)}
            </span>
          ))}
        </div>

        <div className="flex-1 min-w-0">
          <div className="relative h-20 flex">
            {ticks.map((tick) => (
              <div key={tick.at} className="absolute inset-x-0 border-t border-slate-100" style={{ top: `${tick.at}%` }} />
            ))}
            <div className="absolute inset-x-0 border-t border-slate-300" style={{ top: `${zero}%` }} />

            {years.map((year, index) => {
              const value = values[index];
              const shown = year === shownYear;
              const color = (value ?? 0) < 0 ? COLORS.negative : COLORS.positive;
              return (
                <button
                  key={year}
                  type="button"
                  aria-label={`${measure.title} ${year}: ${describe(year)}`}
                  onPointerEnter={() => setPointed(year)}
                  onPointerLeave={() => setPointed(null)}
                  onFocus={() => setPointed(year)}
                  onBlur={() => setPointed(null)}
                  className={`relative flex-1 rounded-md outline-none transition-colors focus-visible:ring-2 focus-visible:ring-blue-300 ${
                    pointed === year ? 'bg-slate-100/80' : ''
                  }`}
                >
                  {value === null ? (
                    <span
                      className="absolute left-1/2 -translate-x-1/2 -translate-y-full text-[10px] leading-none text-slate-300"
                      style={{ top: `${zero}%` }}
                    >
                      –
                    </span>
                  ) : (
                    value !== 0 && (
                      <span
                        className={`absolute left-1/2 -translate-x-1/2 ${value > 0 ? 'rounded-t-[4px]' : 'rounded-b-[4px]'}`}
                        style={{
                          width: 'min(24px, 60%)',
                          top: `${value > 0 ? zero - percent(value) : zero}%`,
                          height: `max(${percent(value)}%, 1px)`,
                          backgroundColor: shown ? color.shown : color.other,
                        }}
                      />
                    )
                  )}
                </button>
              );
            })}
          </div>

          <div className="mt-1 flex">
            {years.map((year) => (
              <span
                key={year}
                className={`flex-1 text-center text-[10px] tabular-nums ${
                  year === shownYear ? 'font-bold text-slate-800' : rows.has(year) ? 'text-slate-500' : 'text-slate-300'
                }`}
              >
                {year}
              </span>
            ))}
          </div>
        </div>
      </div>
    </div>
  );
};

// Every year's numbers, with the year's VAT registration and negative equity.
const HistoryTable: React.FC<{ years: number[]; rows: Map<number, CompanyYear>; shownYear: number }> = ({
  years,
  rows,
  shownYear,
}) => (
  <div className="overflow-x-auto rounded-xl border border-slate-200">
    <table className="w-full text-xs tabular-nums">
      <thead className="bg-slate-50 text-slate-500">
        <tr>
          {['An', ...MEASURES.map((measure) => measure.title), 'TVA'].map((title, index) => (
            <th key={title} className={`px-2.5 py-2 font-semibold whitespace-nowrap ${index === 0 ? 'text-left' : 'text-right'}`}>
              {title}
            </th>
          ))}
        </tr>
      </thead>
      <tbody className="divide-y divide-slate-100">
        {years.map((year) => {
          const row = rows.get(year);
          return (
            <tr key={year} className={year === shownYear ? 'bg-blue-50/60 font-semibold' : ''}>
              <td className="px-2.5 py-1.5 text-slate-800">{year}</td>
              {row ? (
                <>
                  {MEASURES.map((measure) => {
                    const value = measure.value(row);
                    return (
                      <td
                        key={measure.title}
                        className={`px-2.5 py-1.5 text-right whitespace-nowrap ${value < 0 ? 'text-rose-700' : 'text-slate-800'}`}
                      >
                        {measure.format(value)}
                        {measure.title === 'Datorii' && (row.anaf_flags & ANAF_FLAGS.negativeEquity) !== 0 && (
                          <span className="block text-[10px] font-medium text-rose-700">capitaluri negative</span>
                        )}
                      </td>
                    );
                  })}
                  <td className="px-2.5 py-1.5 text-right text-slate-600">{row.anaf_flags & ANAF_FLAGS.vat ? 'Da' : 'Nu'}</td>
                </>
              ) : (
                <td colSpan={MEASURES.length + 1} className="px-2.5 py-1.5 text-right text-slate-400">
                  fără bilanț
                </td>
              )}
            </tr>
          );
        })}
      </tbody>
    </table>
  </div>
);
