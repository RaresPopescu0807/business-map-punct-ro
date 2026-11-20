import type { Backend } from './backend';
import type { PlaceResult } from './types';

// The PostgREST calls the web app makes, which supabase-js and Neon's client both offer.
// Each returns the rows, or throws the error.
export interface PostgrestClient {
  rpc<T>(fn: string, args?: object): Promise<T>;
  select<T>(table: string, columns: string, column: string, value: unknown): Promise<T>;
}

// The rows of a supabase-js or Neon client result, or its error thrown.
export async function rows<T>(result: PromiseLike<{ data: unknown; error: unknown }>): Promise<T> {
  const { data, error } = await result;
  if (error) throw error;
  return (data ?? []) as T;
}

// A backend that calls the database functions in supabase/migrations through PostgREST:
// Supabase's API or Neon's Data API.
export function postgrestBackend(client: PostgrestClient, snapshotUrl: string): Backend {
  return {
    snapshotUrl,
    filterCompanies: (filter) => client.rpc('filter_companies', filter),
    companiesAt: (location, limit, filter) =>
      client.rpc('businesses_at_location', { p_lat: location.lat, p_lon: location.lon, p_limit: limit, ...filter }),
    companiesAtCompany: (cui, year) => client.rpc('businesses_at_location', { p_cui: cui, p_an: year }),
    companyHistory: (cui) => client.rpc('company_history', { p_cui: cui }),
    searchCompanies: (query, limit) => client.rpc('search_companies', { p_query: query, p_limit: limit }),
    searchPlaces: (query, limit) => client.rpc('search_places', { p_query: query, p_limit: limit }),
    locatePlace: async (name, lon, lat) =>
      (await client.rpc<PlaceResult[]>('locate_place', { p_name: name, p_lon: lon, p_lat: lat }))[0] ?? null,
    caenCodes: (revision) =>
      client.select('caen_codes', 'section_code, section_name, division_code, division_name', 'version', revision),
  };
}
