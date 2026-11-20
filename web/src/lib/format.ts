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
