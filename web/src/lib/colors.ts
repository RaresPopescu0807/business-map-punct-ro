export type RGBAColor = [number, number, number, number];

export const LEGAL_FORM_COLORS: Record<string, [number, number, number]> = {
  SRL: [0, 102, 204],    // Blue
  PFA: [16, 185, 129],   // Emerald
  SA: [147, 51, 234],    // Purple
  II: [245, 158, 11],    // Amber
  IF: [234, 88, 12],     // Orange
  PF: [20, 184, 166],    // Teal
};

export const DEFAULT_COLOR: [number, number, number] = [100, 116, 139]; // Slate

export function getCompanyColor(formaJuridica: string, opacity: number = 220): RGBAColor {
  const rgb = LEGAL_FORM_COLORS[formaJuridica.toUpperCase()] || DEFAULT_COLOR;
  return [rgb[0], rgb[1], rgb[2], opacity];
}

export function formatRON(amount: number): string {
  if (amount == null || isNaN(amount)) return '0 RON';
  if (amount >= 1_000_000_000) {
    return (amount / 1_000_000_000).toFixed(2) + ' Mld RON';
  }
  if (amount >= 1_000_000) {
    return (amount / 1_000_000).toFixed(2) + ' Mil RON';
  }
  if (amount >= 1_000) {
    return (amount / 1_000).toFixed(0) + ' Mii RON';
  }
  return amount.toLocaleString('ro-RO') + ' RON';
}
