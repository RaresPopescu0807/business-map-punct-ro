// Every field of a company is its value in the year shown (an_financiar) where the data has
// one: name, seat, CAEN code, numbers, state and point.
export interface CompanyDetails {
  cui: number;
  denumire: string; // the name in the year
  alte_denumiri: OtherName[];
  forma_juridica: string;
  nr_reg_com: string;
  data_inmatriculare: string;
  caen_code: string;
  caen_name_rev2: string; // '' when Rev.2 has no such code
  caen_name_rev3: string; // '' when Rev.3 has no such code
  adresa_completa: string; // the seat in the year, where the point is
  judet: string;
  localitate: string;
  cifra_afaceri: number;
  profit_net: number;
  pierdere_neta: number;
  numar_salariati: number;
  an_financiar: number;
  anaf_flags: number; // the year's ANAF_FLAGS bits: on 31 December of a past year; 0 without ANAF
  anaf_verificat_la: string; // YYYY-MM-DD, when ANAF was asked about the latest year
  dist_meters?: number;
  datorii: number; // the year's debts, rounded to thousands except in the company's latest year
  capitaluri_negative: boolean; // negative equity in the year's statement
  // The balance sheet, only for the company's latest year; null otherwise and for 0.
  active_imobilizate: number | null;
  active_circulante: number | null;
  capitaluri_proprii: number | null;
  venituri_totale: number | null;
  cheltuieli_totale: number | null;
  lat: number; // the point in the year, 0 when not placed
  lon: number;
}

// A name the company had in other years than the one shown, with those years; [] for today's
// name when no year on the map has it.
export interface OtherName {
  denumire: string;
  ani: number[];
}

// A company's numbers in one year, from company_history.
export interface CompanyYear {
  an: number;
  cifra_afaceri: number;
  rezultat_net: number;
  numar_salariati: number;
  datorii: number;
  anaf_flags: number; // the year's ANAF_FLAGS bits
}

// The same bits as repository.ANAF* in the backend.
export const ANAF_FLAGS = {
  found: 1,
  vat: 2,
  inactive: 4,
  struckOff: 8,
  suspended: 16,
  windingUp: 32,
  eFactura: 64,
  vatOnCollection: 128,
  placedAtFiscalDomicile: 256,
  foreignCapital: 512, // wholly or partly
  stateCapital: 1024,
  negativeEquity: 2048, // in the year's statement
} as const;

/** A company the search found, in the year searched: its name, turnover and place then. */
export type SearchResult = Pick<
  CompanyDetails,
  'cui' | 'denumire' | 'alte_denumiri' | 'forma_juridica' | 'judet' | 'localitate' | 'cifra_afaceri'
>;

// The companies a search found in the year, and how many it found only in other years.
export interface SearchResults {
  companies: SearchResult[];
  otherYears: number;
}

export interface CaenItem {
  section_code: string;
  section_name: string;
  division_code: string;
  division_name: string;
}

// A commune, town or city (UAT) and a village or sector in it, as search_places and
// locate_place return them. uat_kind is the backend's address.UATKind: UAT_KINDS.
export interface PlaceResult {
  judet: string;
  uat: string;
  uat_kind: number;
  settlement: string; // '' for the whole UAT
  companies?: number; // in the year searched; search_places only
  lon?: number; // where the map writes its name, 0 when unknown; search_places only
  lat?: number;
}

export const UAT_KINDS: Record<number, string> = { 1: 'Mun.', 2: 'Oraș', 3: 'Com.' };

// The place filter: a UAT, or a settlement of it unless the whole UAT is chosen.
export interface PlaceFilter {
  uat: string;
  uatKind: number;
  settlement: string; // '' when none was picked
  wholeUat: boolean;
}

export interface FilterState {
  judet: string;
  place: PlaceFilter | null;
  sector: number | null;
  caenRevision: 2 | 3;
  caenSection: string; // a section of caenRevision
  caenDivision: string;
  legalForms: string[];
  minTurnover: number;
  employees: [number, number]; // the employee slider's handles: see EMPLOYEE_SLIDER_END
  profitOnly: boolean;
  lossOnly: boolean;
  vatOnly: boolean;
  nonVatOnly: boolean;
  activeOnly: boolean; // not inactive, suspended, winding up or struck off
  foreignCapital: boolean; // owned wholly or partly by foreign capital
  negativeEquity: boolean; // negative equity in the year's statement
}

export interface MapViewState {
  longitude: number;
  latitude: number;
  zoom: number;
  pitch: number;
  bearing: number;
}

export type MapTheme = 'voyager' | 'dark';
