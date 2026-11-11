export function formatRON(amount: number): string {
  if (amount == null || isNaN(amount)) return '0 RON';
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
