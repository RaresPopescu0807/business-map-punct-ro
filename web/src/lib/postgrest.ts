import type { Backend } from './backend';
import type { CompanyDetails, CompanyYear, PlaceResult } from './types';

// The Data API (PostgREST) calls the web app makes. Each returns the rows, or throws the error.
export interface PostgrestClient {
  rpc<T>(fn: string, args?: object): Promise<T>;
  select<T>(table: string, columns: string, column: string, value: unknown): Promise<T>;
}

// The rows of a Neon client result, or its error thrown.
export async function rows<T>(result: PromiseLike<{ data: unknown; error: unknown }>): Promise<T> {
  const { data, error } = await result;
  if (error) throw error;
  return (data ?? []) as T;
}

// A company at a point in a year, from the map project's businesses_at_location.
type CompanyAt = Pick<
  CompanyDetails,
  | 'cui' | 'forma_juridica' | 'caen_code' | 'caen_name_rev2' | 'caen_name_rev3' | 'cifra_afaceri' | 'profit_net'
  | 'pierdere_neta' | 'numar_salariati' | 'an_financiar' | 'dist_meters' | 'datorii' | 'capitaluri_negative'
>;

// The rest of a company, from the companies project's company_details: an_financiar, datorii
// and the balance sheet are its latest statement's.
type Details = Omit<CompanyDetails, keyof CompanyAt | 'capitaluri_negative'> & Pick<CompanyDetails, 'cui' | 'an_financiar' | 'datorii'>;

// A backend that calls the database functions through Neon's Data API: the map project's
// (neon/migrations) on map, and the companies project's (companies/migrations)
// on companies.
export function postgrestBackend(map: PostgrestClient, companies: PostgrestClient, snapshotUrl: string): Backend {
  const details = (cuis: number[]) => companies.rpc<Details[]>('company_details', { p_cuis: cuis });

  // The companies with their details; the balance sheet and the exact debts only in the
  // company's latest year, as the popup shows them.
  async function withDetails(found: Promise<CompanyAt[]>): Promise<CompanyDetails[]> {
    const rows = await found;
    if (rows.length === 0) return [];
    const byCui = new Map((await details(rows.map((row) => row.cui))).map((company) => [company.cui, company]));
    return rows.flatMap((row) => {
      const company = byCui.get(row.cui);
      if (!company) return [];
      const { an_financiar: latestYear, datorii, ...register } = company;
      const latest = row.an_financiar === latestYear;
      return [{
        ...register,
        ...row,
        datorii: latest ? datorii : row.datorii,
        active_imobilizate: latest ? company.active_imobilizate : null,
        active_circulante: latest ? company.active_circulante : null,
        capitaluri_proprii: latest ? company.capitaluri_proprii : null,
        venituri_totale: latest ? company.venituri_totale : null,
        cheltuieli_totale: latest ? company.cheltuieli_totale : null,
      }];
    });
  }

  return {
    snapshotUrl,
    filterCompanies: (filter) => map.rpc('filter_companies', filter),
    companiesAt: (location, limit, filter) =>
      withDetails(map.rpc('businesses_at_location', { p_lat: location.lat, p_lon: location.lon, p_limit: limit, ...filter })),
    companiesAtCompany: (cui, year) => withDetails(map.rpc('businesses_at_location', { p_cui: cui, p_an: year })),
    // The map project rounds debts to thousands; the latest statement's are exact.
    companyHistory: async (cui) => {
      const [history, [company]] = await Promise.all([map.rpc<CompanyYear[]>('company_history', { p_cui: cui }), details([cui])]);
      return history.map((row) => (row.an === company?.an_financiar ? { ...row, datorii: company.datorii } : row));
    },
    searchCompanies: (query, limit) => companies.rpc('search_companies', { p_query: query, p_limit: limit }),
    searchPlaces: (query, limit) => map.rpc('search_places', { p_query: query, p_limit: limit }),
    locatePlace: async (name, lon, lat) =>
      (await map.rpc<PlaceResult[]>('locate_place', { p_name: name, p_lon: lon, p_lat: lat }))[0] ?? null,
    caenCodes: (revision) =>
      map.select('caen_codes', 'section_code, section_name, division_code, division_name', 'version', revision),
  };
}
