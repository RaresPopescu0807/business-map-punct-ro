import type { LocationsWire } from './locations';
import type { CaenItem, CompanyDetails, CompanyYear, PlaceResult, SearchResult } from './types';
import { createNeonBackend } from './neon';
import { createSupabaseBackend } from './supabase';

// Arguments of the database's filter functions (p_judet, p_caen_code, ...), from filterArgs.
export type FilterArgs = Record<string, unknown>;

// Everything the web app reads from the backend. The database functions it calls are in
// supabase/migrations.
export interface Backend {
  // Where the latest year's map snapshot is downloaded from (yearSnapshotUrl gives a past year's).
  snapshotUrl: string;
  // The filter includes p_an, the year; without it, the latest.
  filterCompanies(filter: FilterArgs): Promise<LocationsWire>;
  // The companies at a location that match the filter, largest turnover first.
  companiesAt(location: { lat: number; lon: number }, limit: number, filter: FilterArgs): Promise<CompanyDetails[]>;
  // The companies at the location of the company cui in year (null: the latest).
  companiesAtCompany(cui: number, year: number | null): Promise<CompanyDetails[]>;
  // The company's numbers in every year it filed, oldest first.
  companyHistory(cui: number): Promise<CompanyYear[]>;
  searchCompanies(query: string, limit: number): Promise<SearchResult[]>;
  // The UATs and settlements with a word of their name starting with the query.
  searchPlaces(query: string, limit: number): Promise<PlaceResult[]>;
  // The place whose name the map writes at a point; null when no company is there.
  locatePlace(name: string, lon: number, lat: number): Promise<PlaceResult | null>;
  // The sections and divisions of a CAEN revision.
  caenCodes(revision: 2 | 3): Promise<CaenItem[]>;
}

// VITE_BACKEND: "supabase" (the default) or "neon".
export const backend: Backend = import.meta.env.VITE_BACKEND === 'neon' ? createNeonBackend() : createSupabaseBackend();
