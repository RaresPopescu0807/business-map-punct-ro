import type { LocationsWire } from './locations';
import type { CaenItem, CompanyDetails, CompanyYear, PlaceResult, SearchResults } from './types';
import { createNeonBackend } from './neon';

// Arguments of the database's filter functions (p_judet, p_caen_code, ...), from filterArgs.
export type FilterArgs = Record<string, unknown>;

// Everything the web app reads from the backend. The database functions it calls are in
// neon/migrations (the map project) and companies/migrations.
export interface Backend {
  // Where the latest year's map snapshot is downloaded from (yearSnapshotUrl gives a past year's).
  snapshotUrl: string;
  // The filter includes p_an, the year; without it, the latest.
  filterCompanies(filter: FilterArgs): Promise<LocationsWire>;
  // The companies at a location that match the filter, largest turnover first.
  companiesAt(location: { lat: number; lon: number }, limit: number, filter: FilterArgs): Promise<CompanyDetails[]>;
  // The companies at the location of the company cui in the filter's year that match the
  // filter, the company among them unless the filter leaves it out; none when the company is
  // not on the year's map. Each has its point in the year.
  companiesAtCompany(cui: number, filter: FilterArgs): Promise<CompanyDetails[]>;
  // The company's numbers in every year it filed, oldest first.
  companyHistory(cui: number): Promise<CompanyYear[]>;
  // The companies on the map of year (null: the latest) by name, today's or a past one, or CUI.
  searchCompanies(query: string, limit: number, year: number | null): Promise<SearchResults>;
  // The UATs and settlements with companies in year and a word of their name starting with the query.
  searchPlaces(query: string, limit: number, year: number | null): Promise<PlaceResult[]>;
  // The place whose name the map writes at a point; null when no company is there in year.
  locatePlace(name: string, lon: number, lat: number, year: number | null): Promise<PlaceResult | null>;
  // The sections and divisions of a CAEN revision.
  caenCodes(revision: 2 | 3): Promise<CaenItem[]>;
}

export const backend: Backend = createNeonBackend();
