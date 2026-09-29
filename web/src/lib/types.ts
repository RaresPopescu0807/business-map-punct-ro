export interface CompactCompanyPoint {
  cui: number;
  lon: number;
  lat: number;
  caen: string;
  formaJuridica: string;
  turnover: number;
  employees: number;
}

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
  has_financials: boolean;
  cifra_afaceri: number;
  profit_net: number;
  pierdere_neta: number;
  numar_salariati: number;
  an_financiar: number;
  dist_meters?: number;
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
  hasFinancialsOnly: boolean;
  minTurnover: number;
  maxTurnover: number;
  minEmployees: number;
  maxEmployees: number;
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
