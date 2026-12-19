import type { Backend } from './backend';
import { uatLabel } from './places';
import type { CompanyDetails, CompanyYear, PlaceResult, SearchResult } from './types';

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
  | 'anaf_flags' | 'lat' | 'lon'
>;

// The rest of a company, from the companies project's company_details: its name and seat in
// the year asked for; an_financiar, datorii and the balance sheet are its latest statement's.
type Details = Omit<CompanyDetails, keyof CompanyAt> & Pick<CompanyDetails, 'cui' | 'an_financiar' | 'datorii'>;

// A company search_companies found, by its latest statement; similarity ranks the names that
// start with the query first.
type Found = SearchResult & { similarity: number };

// A company's turnover and place in a year, from the map project's companies_in_year.
interface InYear {
  cui: number;
  cifra_afaceri: number;
  judet: string;
  uat: string;
  uat_kind: number;
  settlement: string;
}

// A backend that calls the database functions through Neon's Data API: the map project's
// (neon/migrations) on map, and the companies project's (companies/migrations)
// on companies.
export function postgrestBackend(map: PostgrestClient, companies: PostgrestClient, snapshotUrl: string): Backend {
  const details = (cuis: number[], year: number | null = null) =>
    companies.rpc<Details[]>('company_details', { p_cuis: cuis, p_an: year });

  // The companies, all of one year, with their details in it; the balance sheet and the
  // exact debts only in the company's latest year, as the popup shows them.
  async function withDetails(found: Promise<CompanyAt[]>): Promise<CompanyDetails[]> {
    const rows = await found;
    if (rows.length === 0) return [];
    const byCui = new Map((await details(rows.map((row) => row.cui), rows[0].an_financiar)).map((company) => [company.cui, company]));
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
    companiesAtCompany: (cui, filter) => withDetails(map.rpc('businesses_at_location', { p_cui: cui, ...filter })),
    // The map project rounds debts to thousands; the latest statement's are exact.
    companyHistory: async (cui) => {
      const [history, [company]] = await Promise.all([map.rpc<CompanyYear[]>('company_history', { p_cui: cui }), details([cui])]);
      return history.map((row) => (row.an === company?.an_financiar ? { ...row, datorii: company.datorii } : row));
    },
    // The companies project finds the companies, and the map project gives their turnover and
    // place in the year, which then rank them after their names.
    searchCompanies: async (query, limit, year) => {
      const found = await companies.rpc<{ companies: Found[]; alti_ani: number }>(
        'search_companies', { p_query: query, p_limit: limit, p_an: year });
      if (found.companies.length === 0) return { companies: [], otherYears: found.alti_ani };
      const inYear = await map.rpc<InYear[]>('companies_in_year', { p_cuis: found.companies.map((company) => company.cui), p_an: year });
      const byCui = new Map(inYear.map((row) => [row.cui, row]));
      const results = found.companies.map(({ similarity, ...company }) => {
        const row = byCui.get(company.cui);
        const town = row && (row.settlement || (row.uat && uatLabel(row.uat, row.uat_kind)));
        return {
          similarity,
          company: row ? { ...company, cifra_afaceri: row.cifra_afaceri, judet: row.judet, localitate: town || company.localitate } : company,
        };
      });
      results.sort((a, b) => b.similarity - a.similarity || b.company.cifra_afaceri - a.company.cifra_afaceri);
      return { companies: results.map((result) => result.company), otherYears: found.alti_ani };
    },
    searchPlaces: (query, limit, year) => map.rpc('search_places', { p_query: query, p_limit: limit, p_an: year }),
    locatePlace: async (name, lon, lat, year) =>
      (await map.rpc<PlaceResult[]>('locate_place', { p_name: name, p_lon: lon, p_lat: lat, p_an: year }))[0] ?? null,
    caenCodes: (revision) =>
      map.select('caen_codes', 'section_code, section_name, division_code, division_name', 'version', revision),
  };
}
