export interface CompanyDetails {
  cui: number;
  denumire: string;
  forma_juridica: string;
  nr_reg_com: string;
  data_inmatriculare: string;
  caen_code: string;
  caen_name_rev2: string; // '' when Rev.2 has no such code
  caen_name_rev3: string; // '' when Rev.3 has no such code
  adresa_completa: string;
  judet: string;
  localitate: string;
  cifra_afaceri: number;
  profit_net: number;
  pierdere_neta: number;
  numar_salariati: number;
  an_financiar: number;
  anaf_flags: number; // ANAF_FLAGS bits, 0 without ANAF
  anaf_verificat_la: string; // YYYY-MM-DD
  domiciliu_fiscal: string; // only when it is not the registered seat
  dist_meters?: number;
  datorii: number; // the year's debts, rounded to thousands except in the company's latest year
  capitaluri_negative: boolean; // negative equity in the year's statement
  // The balance sheet, only for the company's latest year; null otherwise and for 0.
  active_imobilizate: number | null;
  active_circulante: number | null;
  capitaluri_proprii: number | null;
  venituri_totale: number | null;
  cheltuieli_totale: number | null;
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

/** A search_companies result. */
export interface SearchResult
  extends Pick<
    CompanyDetails,
    'cui' | 'denumire' | 'forma_juridica' | 'judet' | 'localitate' | 'caen_code' | 'cifra_afaceri' | 'numar_salariati'
  > {
  lat: number; // 0 when the company is not placed on the map
  lon: number;
}

export interface CaenItem {
  section_code: string;
  section_name: string;
  division_code: string;
  division_name: string;
}

export interface FilterState {
  judet: string;
  localitate: string;
  sector: number | null;
  caenRevision: 2 | 3;
  caenSection: string; // a section of caenRevision
  caenDivision: string;
  caenCode: string;
  legalForms: string[];
  minTurnover: number;
  employeeRange: string; // 'ALL' or a key of EMPLOYEE_BRACKETS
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
