export function formatRON(amount: number): string {
  if (amount == null || isNaN(amount)) return '0 RON';
  if (amount < 0) return '-' + formatRON(-amount);
  if (amount >= 1_000_000_000) {
    return (amount / 1_000_000_000).toFixed(2) + ' Miliarde RON';
  }
  if (amount >= 1_000_000) {
    return (amount / 1_000_000).toFixed(2) + ' Milioane RON';
  }
  if (amount >= 1_000) {
    return (amount / 1_000).toFixed(0) + ' Mii RON';
  }
  return amount.toLocaleString('ro-RO') + ' RON';
}

// Years, with runs of them joined: [2021, 2022, 2024] -> "2021–2022, 2024".
export function formatYears(years: number[]): string {
  const runs: string[] = [];
  for (let i = 0; i < years.length; i++) {
    const start = years[i];
    while (years[i + 1] === years[i] + 1) i++;
    runs.push(start === years[i] ? `${start}` : `${start}–${years[i]}`);
  }
  return runs.join(', ');
}

// A company's other names with their years: "ALFA SRL (2021–2022) · BETA SRL".
export function formatOtherNames(names: { denumire: string; ani: number[] }[]): string {
  return names.map((name) => (name.ani.length > 0 ? `${name.denumire} (${formatYears(name.ani)})` : name.denumire)).join(' · ');
}

// A short form for chart axes: 8,7 mld, 371 mil, 120 mii, 950.
export function formatCompact(amount: number): string {
  if (amount < 0) return '-' + formatCompact(-amount);
  const units: [number, string][] = [[1e9, ' mld'], [1e6, ' mil'], [1e3, ' mii']];
  for (const [size, unit] of units) {
    if (amount >= size) {
      return (amount / size).toLocaleString('ro-RO', { maximumFractionDigits: amount >= 10 * size ? 0 : 1 }) + unit;
    }
  }
  return amount.toLocaleString('ro-RO');
}
