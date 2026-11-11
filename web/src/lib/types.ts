export interface CompanyDetails {
  cui: number;
  denumire: string;
  forma_juridica: string;
  nr_reg_com: string;
  data_inmatriculare: string;
  caen_code: string;
  caen_name: string;
  adresa_completa: string;
  judet: string;
  localitate: string;
  cifra_afaceri: number;
  profit_net: number;
  pierdere_neta: number;
  numar_salariati: number;
  an_financiar: number;
  dist_meters?: number;
}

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
  code: string;
  section_code: string;
  section_name: string;
  division_code: string;
  division_name: string;
  group_code: string;
  group_name: string;
  name_ro: string;
}

export interface FilterState {
  judet: string;
  localitate: string;
  sector: number | null;
  caenSection: string;
  caenDivision: string;
  caenCode: string;
  legalForms: string[];
  minTurnover: number;
  employeeRange: string; // 'ALL' or a key of EMPLOYEE_BRACKETS
  profitOnly: boolean;
  lossOnly: boolean;
}

export interface MapViewState {
  longitude: number;
  latitude: number;
  zoom: number;
  pitch: number;
  bearing: number;
}

export type MapTheme = 'voyager' | 'dark';
