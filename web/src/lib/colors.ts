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

export function getDensityColor(
  count: number,
  theme: 'voyager' | 'positron' | 'dark' = 'voyager'
): RGBAColor {
  const isDark = theme === 'dark';

  if (isDark) {
    if (count <= 1) return [56, 189, 248, 110];        // Soft cyan
    if (count <= 4) return [56, 189, 248, 175];        // Medium vibrant cyan
    if (count <= 9) return [125, 211, 252, 225];       // Bright electric cyan
    if (count <= 24) return [224, 242, 254, 245];      // High-intensity ice blue
    return [255, 255, 255, 255];                       // Pure glowing white
  }

  // Light basemaps (voyager, positron)
  if (count <= 1) return [59, 130, 246, 120];          // Soft translucent blue
  if (count <= 4) return [37, 99, 235, 175];          // Medium rich blue
  if (count <= 9) return [29, 78, 216, 220];          // Deep cobalt
  if (count <= 24) return [30, 58, 138, 245];         // Dark navy
  return [15, 23, 42, 255];                            // Solid midnight slate (hotspot)
}

/**
 * Heatmap color ranges matching the exact point palette:
 * Light maps: Rich, vibrant Blue spectrum from clear sky blue to cobalt, navy and deep midnight blue.
 * Dark maps: Cyan spectrum from vivid cyan to glowing electric blue and pure white core.
 */
export const HEATMAP_COLOR_RANGE_LIGHT: [number, number, number][] = [
  [147, 197, 253], // blue-300 (vibrant sky blue, clearly visible on light map tiles)
  [96, 165, 250],  // blue-400
  [59, 130, 246],  // blue-500
  [37, 99, 235],   // blue-600
  [29, 78, 216],   // blue-700
  [23, 37, 84],    // blue-950 (intense midnight navy core for dense clusters)
];

export const HEATMAP_COLOR_RANGE_DARK: [number, number, number][] = [
  [8, 145, 178],   // cyan-600
  [6, 182, 212],   // cyan-500
  [14, 165, 233],  // sky-500
  [56, 189, 248],  // sky-400 (matches cyan point base)
  [125, 211, 252], // sky-300
  [255, 255, 255], // pure glowing core
];

/**
 * Calculates Heatmap opacity based on zoom level.
 * Zoom <= 10.0: 0.85 (punchy, rich visibility across counties and country overview)
 * Zoom 10.0 - 14.0: smooth linear fade out as user zooms into neighborhoods
 * Zoom >= 14.0: 0 (completely fades out to leave rooftop points clean and sharp)
 */
export function calculateHeatmapOpacity(zoom: number): number {
  if (zoom <= 10.0) {
    return 0.85;
  }
  if (zoom >= 14.0) {
    return 0;
  }
  return 0.85 * ((14.0 - zoom) / 4.0);
}

/**
 * Calculates ground meter radius for ScatterplotLayer following the model app (branchenpuls).
 * Zoom <= 10 -> 30m; Zoom >= 15 -> 5m; Linear slope in-between.
 */
export function calculatePointRadius(zoom: number): number {
  if (zoom <= 10) {
    return 30;
  } else if (zoom >= 15) {
    return 5;
  } else {
    // Slope m = (5 - 30) / (15 - 10) = -5; b = 30 - (-5 * 10) = 80
    return -5 * zoom + 80;
  }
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

