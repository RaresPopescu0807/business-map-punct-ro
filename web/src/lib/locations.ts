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

// The employee range filter: each FilterState.employeeRange and the [min, max] number of
// employees it stands for, max null when unbounded.
const EMPLOYEE_BRACKETS: Record<string, [number, number | null]> = {
  '0': [0, 0],
  '1-9': [1, 9],
  '10-49': [10, 49],
  '50-249': [50, 249],
  '250+': [250, null],
};

/**
 * The filter as arguments of the Supabase functions (filter_companies,
 * businesses_at_location), or null when nothing is filtered.
 */
export function filterArgs(filters: FilterState): Record<string, unknown> | null {
  const args: Record<string, unknown> = {};
  if (filters.judet !== 'ALL') args.p_judet = filters.judet;
  if (filters.localitate) args.p_localitate = filters.localitate;
  if (filters.sector !== null) args.p_sector = filters.sector;
  if (filters.caenCode) args.p_caen_code = filters.caenCode;
  else if (filters.caenDivision) args.p_caen_division = filters.caenDivision;
  else if (filters.caenSection !== 'ALL') {
    // A section letter means another thing in each revision.
    args.p_caen_section = filters.caenSection;
    args.p_caen_revision = filters.caenRevision;
  }
  if (filters.legalForms.length > 0) args.p_forma_juridica = filters.legalForms;
  if (filters.minTurnover > 0) args.p_min_turnover = filters.minTurnover;

  const bracket = EMPLOYEE_BRACKETS[filters.employeeRange];
  if (bracket) {
    args.p_min_employees = bracket[0];
    if (bracket[1] !== null) args.p_max_employees = bracket[1];
  }

  if (filters.profitOnly) args.p_profit_only = true;
  if (filters.lossOnly) args.p_loss_only = true;
  if (filters.vatOnly) args.p_vat_only = true;
  if (filters.nonVatOnly) args.p_non_vat_only = true;
  if (filters.activeOnly) args.p_active_only = true;
  if (filters.foreignCapital) args.p_foreign_capital = true;
  if (filters.negativeEquity) args.p_negative_equity = true;
  return Object.keys(args).length > 0 ? args : null;
}
