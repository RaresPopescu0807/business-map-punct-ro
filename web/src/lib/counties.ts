export interface CountyInfo {
  name: string;
  code: string;
  lat: number;
  lon: number;
  zoom: number;
}

export const ROMANIAN_COUNTIES: CountyInfo[] = [
  { name: 'Bucureşti', code: 'B', lat: 44.4323, lon: 26.1063, zoom: 11 },
  { name: 'Cluj', code: 'CJ', lat: 46.7712, lon: 23.6236, zoom: 10 },
  { name: 'Timiş', code: 'TM', lat: 45.7538, lon: 21.2257, zoom: 10 },
  { name: 'Iaşi', code: 'IS', lat: 47.1585, lon: 27.6014, zoom: 10 },
  { name: 'Constanţa', code: 'CT', lat: 44.1807, lon: 28.6343, zoom: 10 },
  { name: 'Braşov', code: 'BV', lat: 45.6579, lon: 25.6012, zoom: 10 },
  { name: 'Prahova', code: 'PH', lat: 44.9367, lon: 26.0129, zoom: 10 },
  { name: 'Bihor', code: 'BH', lat: 47.0465, lon: 21.9189, zoom: 10 },
  { name: 'Dolj', code: 'DJ', lat: 44.3302, lon: 23.7949, zoom: 10 },
  { name: 'Sibiu', code: 'SB', lat: 45.7983, lon: 24.1256, zoom: 10 },
  { name: 'Argeş', code: 'AG', lat: 44.8565, lon: 24.8692, zoom: 10 },
  { name: 'Arad', code: 'AR', lat: 46.1866, lon: 21.3123, zoom: 10 },
  { name: 'Bacău', code: 'BC', lat: 46.5670, lon: 26.9146, zoom: 10 },
  { name: 'Galaţi', code: 'GL', lat: 45.4353, lon: 28.0080, zoom: 10 },
  { name: 'Mureş', code: 'MS', lat: 46.5425, lon: 24.5575, zoom: 10 },
  { name: 'Suceava', code: 'SV', lat: 47.6514, lon: 26.2556, zoom: 10 },
  { name: 'Maramureş', code: 'MM', lat: 47.6597, lon: 23.5795, zoom: 10 },
  { name: 'Ilfov', code: 'IF', lat: 44.5381, lon: 26.1158, zoom: 10 },
  { name: 'Alba', code: 'AB', lat: 46.0733, lon: 23.5805, zoom: 10 },
  { name: 'Bistriţa-Năsăud', code: 'BN', lat: 47.1332, lon: 24.4989, zoom: 10 },
  { name: 'Botoşani', code: 'BT', lat: 47.7460, lon: 26.6695, zoom: 10 },
  { name: 'Brăila', code: 'BR', lat: 45.2692, lon: 27.9575, zoom: 10 },
  { name: 'Buzău', code: 'BZ', lat: 45.1517, lon: 26.8183, zoom: 10 },
  { name: 'Caraş-Severin', code: 'CS', lat: 45.2996, lon: 21.8844, zoom: 10 },
  { name: 'Călăraşi', code: 'CL', lat: 44.2045, lon: 27.3323, zoom: 10 },
  { name: 'Covasna', code: 'CV', lat: 45.8639, lon: 25.7876, zoom: 10 },
  { name: 'Dâmboviţa', code: 'DB', lat: 44.9254, lon: 25.4567, zoom: 10 },
  { name: 'Giurgiu', code: 'GR', lat: 43.9037, lon: 25.9699, zoom: 10 },
  { name: 'Gorj', code: 'GJ', lat: 45.0382, lon: 23.2748, zoom: 10 },
  { name: 'Harghita', code: 'HR', lat: 46.3603, lon: 25.8018, zoom: 10 },
  { name: 'Hunedoara', code: 'HD', lat: 45.8753, lon: 22.9025, zoom: 10 },
  { name: 'Ialomiţa', code: 'IL', lat: 44.5644, lon: 27.3594, zoom: 10 },
  { name: 'Mehedinţi', code: 'MH', lat: 44.6319, lon: 22.6561, zoom: 10 },
  { name: 'Neamţ', code: 'NT', lat: 46.9283, lon: 26.3709, zoom: 10 },
  { name: 'Olt', code: 'OT', lat: 44.4308, lon: 24.3644, zoom: 10 },
  { name: 'Satu Mare', code: 'SM', lat: 47.7900, lon: 22.8857, zoom: 10 },
  { name: 'Sălaj', code: 'SJ', lat: 47.1852, lon: 23.0569, zoom: 10 },
  { name: 'Teleorman', code: 'TR', lat: 43.9747, lon: 25.3339, zoom: 10 },
  { name: 'Tulcea', code: 'TL', lat: 45.1789, lon: 28.8037, zoom: 10 },
  { name: 'Vaslui', code: 'VS', lat: 46.6383, lon: 27.7278, zoom: 10 },
  { name: 'Vâlcea', code: 'VL', lat: 45.0997, lon: 24.3693, zoom: 10 },
  { name: 'Vrancea', code: 'VN', lat: 45.6960, lon: 27.1831, zoom: 10 },
];

// Bucharest's six sectors, which the county dropdown lists under Bucureşti.
// Coordinates are approximate sector centres, for the map to fly to.
export interface SectorInfo {
  sector: number;
  lat: number;
  lon: number;
  zoom: number;
}

export const BUCHAREST_SECTORS: SectorInfo[] = [
  { sector: 1, lat: 44.4800, lon: 26.0700, zoom: 12 },
  { sector: 2, lat: 44.4520, lon: 26.1400, zoom: 12.5 },
  { sector: 3, lat: 44.4180, lon: 26.1550, zoom: 12.5 },
  { sector: 4, lat: 44.3800, lon: 26.1100, zoom: 12.5 },
  { sector: 5, lat: 44.4000, lon: 26.0550, zoom: 12.5 },
  { sector: 6, lat: 44.4380, lon: 26.0250, zoom: 12.5 },
];
