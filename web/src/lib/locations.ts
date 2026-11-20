import type { FilterState } from './types';

/** A point on the map: a location and how many companies (matching the filter) it has. */
export interface MapLocation {
  lon: number; // degrees
  lat: number;
  n: number;
  key: number; // its micro-degree longitude and latitude in one number, to tell locations apart
}

export interface LocationSet {
  locations: MapLocation[];
  companies: number;
  turnover: number;
  employees: number;
  netResult: number;
  debts: number;
}

/**
 * The format of both the snapshot and the filter_companies result: coordinates in
 * micro-degrees, each stored as the difference from the previous location.
 */
export interface LocationsWire {
  companies: number;
  turnover: number;
  employees: number;
  lon: number[];
  lat: number[];
  n: number[];
  net_result?: number; // RON; missing from snapshots made before these totals
  debts?: number;
  year?: number; // the snapshot's year, and all the years the map shows; not in filter results
  years?: number[];
}

/**
 * The snapshot of a past year, next to the latest one: snapshot.json.gz ->
 * snapshot-2024.json.gz, as the pipeline names it (backend/internal/pipeline/snapshot).
 */
export function yearSnapshotUrl(latestUrl: string, year: number): string {
  return latestUrl.replace(/\/([^/.]+)(\.[^/]*)$/, `/$1-${year}$2`);
}

export function decodeLocations(wire: LocationsWire): LocationSet {
  const locations: MapLocation[] = new Array(wire.n.length);
  let lon = 0;
  let lat = 0;
  for (let i = 0; i < wire.n.length; i++) {
    lon += wire.lon[i];
    lat += wire.lat[i];
    locations[i] = { lon: lon / 1e6, lat: lat / 1e6, n: wire.n[i], key: lon * 1e8 + lat };
  }
  return {
    locations,
    companies: wire.companies,
    turnover: wire.turnover,
    employees: wire.employees,
    netResult: wire.net_result ?? 0,
    debts: wire.debts ?? 0,
  };
}

// The employee slider runs from 0 to EMPLOYEE_SLIDER_END on a logarithmic scale, as the
// companies thin out with size: 0, 10, 100 and 1,000 employees fall at 0, 1/4, 1/2 and 3/4 of
// it, and its end has no upper limit. FilterState.employees holds the two handles' positions,
// both ends included.
export const EMPLOYEE_SLIDER_END = 1000;
const EMPLOYEE_SCALE_TOP = 10_000;
export const ALL_EMPLOYEES: [number, number] = [0, EMPLOYEE_SLIDER_END];

// The number of employees at a slider position: every number up to 100, then rounded to two
// significant digits (1,200, not 1,187).
export function employeesAt(position: number): number {
  const employees = Math.pow(EMPLOYEE_SCALE_TOP + 1, position / EMPLOYEE_SLIDER_END) - 1;
  if (employees < 100) return Math.round(employees);
  const unit = Math.pow(10, Math.floor(Math.log10(employees)) - 1);
  return Math.round(employees / unit) * unit;
}

// The slider position of a number of employees.
export function employeesPosition(employees: number): number {
  return (EMPLOYEE_SLIDER_END * Math.log(employees + 1)) / Math.log(EMPLOYEE_SCALE_TOP + 1);
}

/**
 * The filter as arguments of the Supabase functions (filter_companies,
 * businesses_at_location), or null when nothing is filtered.
 */
export function filterArgs(filters: FilterState): Record<string, unknown> | null {
  const args: Record<string, unknown> = {};
  if (filters.judet !== 'ALL') args.p_judet = filters.judet;
  if (filters.place) {
    args.p_localitate = filters.place.uat;
    if (!filters.place.wholeUat && filters.place.settlement) args.p_settlement = filters.place.settlement;
  }
  if (filters.sector !== null) args.p_sector = filters.sector;
  if (filters.caenDivision) args.p_caen_division = filters.caenDivision;
  else if (filters.caenSection !== 'ALL') {
    // A section letter means another thing in each revision.
    args.p_caen_section = filters.caenSection;
    args.p_caen_revision = filters.caenRevision;
  }
  if (filters.legalForms.length > 0) args.p_forma_juridica = filters.legalForms;
  if (filters.minTurnover > 0) args.p_min_turnover = filters.minTurnover;

  const [low, high] = filters.employees;
  if (low > 0) args.p_min_employees = employeesAt(low);
  if (high < EMPLOYEE_SLIDER_END) args.p_max_employees = employeesAt(high);

  if (filters.profitOnly) args.p_profit_only = true;
  if (filters.lossOnly) args.p_loss_only = true;
  if (filters.vatOnly) args.p_vat_only = true;
  if (filters.nonVatOnly) args.p_non_vat_only = true;
  if (filters.activeOnly) args.p_active_only = true;
  if (filters.foreignCapital) args.p_foreign_capital = true;
  if (filters.negativeEquity) args.p_negative_equity = true;
  return Object.keys(args).length > 0 ? args : null;
}
