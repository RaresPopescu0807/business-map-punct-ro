import type { LocationsWire } from './locations';
import type { CaenItem, CompanyDetails, SearchResult } from './types';
import { createNeonBackend } from './neon';
import { createSupabaseBackend } from './supabase';

// Arguments of the database's filter functions (p_judet, p_caen_code, ...), from filterArgs.
export type FilterArgs = Record<string, unknown>;

// Everything the web app reads from the backend. The database functions it calls are in
// supabase/migrations.
export interface Backend {
  // Where the map snapshot is downloaded from.
  snapshotUrl: string;
  filterCompanies(filter: FilterArgs): Promise<LocationsWire>;
  // The companies at a location that match the filter, largest turnover first.
  companiesAt(location: { lat: number; lon: number }, limit: number, filter: FilterArgs | null): Promise<CompanyDetails[]>;
  // The companies at the location of the company cui.
  companiesAtCompany(cui: number): Promise<CompanyDetails[]>;
  searchCompanies(query: string, limit: number): Promise<SearchResult[]>;
  // The sections and divisions of a CAEN revision.
  caenCodes(revision: 2 | 3): Promise<CaenItem[]>;
}

// VITE_BACKEND: "supabase" (the default) or "neon".
export const backend: Backend = import.meta.env.VITE_BACKEND === 'neon' ? createNeonBackend() : createSupabaseBackend();
