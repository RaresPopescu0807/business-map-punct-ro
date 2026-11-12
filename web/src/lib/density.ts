import type { Feature, FeatureCollection, MultiPoint } from 'geojson';
import type { MapLocation } from './locations';
import { mercatorX, mercatorY, worldSize } from './mercator';

/**
 * What the map draws, built from the locations to show:
 *
 * - the points: every location, grouped by its number of companies;
 * - the heat cells: the locations summed over a grid, at several resolutions. Country-wide
 *   there are thousands of locations under every pixel, far more than a heatmap can add up
 *   precisely, so below RAW_LEVEL the heat is drawn from cells of about a pixel instead;
 * - the heat scales: how much heat the densest place holds at each size of neighbourhood,
 *   which is what the heat's colours are normalised to (see heatIntensity in mapLayers).
 *
 * Both kinds of feature live in one GeoJSON source and are told apart by `lvl`: the zoom
 * a heat cell is drawn from, or RAW_LEVEL for a point.
 */
export interface MapData {
  geojson: FeatureCollection<MultiPoint, DensityProperties>;
  scales: HeatScales;
  pick: PickIndex;
  /** The number of locations, which decides how prominent each one is drawn. */
  count: number;
}

export interface DensityProperties {
  lvl: number;
  /** The weight in the heat. */
  w: number;
  /** The number of companies at each of the feature's points; only points have it. */
  n?: number;
}

/** The zooms the heat cells are built for; each level is drawn until the next one starts. */
export const HEAT_LEVELS = [6, 8, 10];
/** From this zoom on, the heat is drawn from the points themselves. */
export const RAW_LEVEL = 12;

// A heat cell's size, in pixels at the zoom its level is built for (and so four times that
// just before the next level takes over, still well within the heat's radius).
const CELL_PX = 1.5;
// Cell weights are rounded to steps of this ratio, so that cells can share features.
const WEIGHT_STEP = 1.06;

/**
 * A location's weight in the heat. It grows slower than its number of companies: an
 * address where a thousand companies are registered is hot, but not a thousand times
 * hotter than the shop next door, or it would be the only thing the heat shows.
 */
export const heatWeight = (n: number) => n ** 0.6;

/**
 * The heat of the densest place, for neighbourhoods of growing size: peak[i] is the most
 * weight found in any square of side size[i] (in Mercator units, the world being 1 wide).
 */
export interface HeatScales {
  size: number[];
  peak: number[];
}

/** The peak weight within a square of the given side, interpolated between the scales. */
export function peakWeight(scales: HeatScales, side: number): number {
  const { size, peak } = scales;
  if (size.length === 0) return 1;
  if (side <= size[0]) return peak[0];
  for (let i = 1; i < size.length; i++) {
    if (side <= size[i]) {
      const t = Math.log(side / size[i - 1]) / Math.log(size[i] / size[i - 1]);
      return peak[i - 1] * (peak[i] / peak[i - 1]) ** t;
    }
  }
  return peak[peak.length - 1];
}

// The locations summed over a grid: for each cell with locations its position in the grid,
// its weight and the weighted sum of its locations' coordinates.
interface Grid {
  count: number;
  cx: Int32Array;
  cy: Int32Array;
  w: Float64Array;
  lon: Float64Array;
  lat: Float64Array;
}

// Grid coordinates are below 2^20, so a cell's two fit in one number.
const cellKey = (cx: number, cy: number) => cx * 1048576 + cy;

function emptyGrid(capacity: number): Grid {
  return {
    count: 0,
    cx: new Int32Array(capacity),
    cy: new Int32Array(capacity),
    w: new Float64Array(capacity),
    lon: new Float64Array(capacity),
    lat: new Float64Array(capacity),
  };
}

function addToGrid(grid: Grid, slots: Map<number, number>, cx: number, cy: number, w: number, lon: number, lat: number) {
  const key = cellKey(cx, cy);
  let slot = slots.get(key);
  if (slot === undefined) {
    slot = grid.count++;
    slots.set(key, slot);
    grid.cx[slot] = cx;
    grid.cy[slot] = cy;
  }
  grid.w[slot] += w;
  grid.lon[slot] += lon;
  grid.lat[slot] += lat;
}

// The finest grid, of the last heat level.
function finestGrid(locations: MapLocation[]): Grid {
  const cellsPerWorld = worldSize(HEAT_LEVELS[HEAT_LEVELS.length - 1]) / CELL_PX;
  const grid = emptyGrid(locations.length);
  const slots = new Map<number, number>();
  for (const { lon, lat, n } of locations) {
    const w = heatWeight(n);
    const cx = Math.floor(mercatorX(lon) * cellsPerWorld);
    const cy = Math.floor(mercatorY(lat) * cellsPerWorld);
    addToGrid(grid, slots, cx, cy, w, w * lon, w * lat);
  }
  return grid;
}

// The grid with cells twice the size.
function coarser(fine: Grid): Grid {
  const grid = emptyGrid(fine.count);
  const slots = new Map<number, number>();
  for (let i = 0; i < fine.count; i++) {
    addToGrid(grid, slots, fine.cx[i] >> 1, fine.cy[i] >> 1, fine.w[i], fine.lon[i], fine.lat[i]);
  }
  return grid;
}

function maxWeight(grid: Grid): number {
  let max = 0;
  for (let i = 0; i < grid.count; i++) max = Math.max(max, grid.w[i]);
  return max;
}

type DensityFeature = Feature<MultiPoint, DensityProperties>;

// A grid's cells as features of the level: each cell a point at the centre of gravity of
// its locations (so the grid itself never shows), cells of about the same weight together.
function cellFeatures(grid: Grid, lvl: number): DensityFeature[] {
  const byWeight = new Map<number, number[][]>();
  for (let i = 0; i < grid.count; i++) {
    const step = Math.round(Math.log(grid.w[i]) / Math.log(WEIGHT_STEP));
    let coordinates = byWeight.get(step);
    if (!coordinates) byWeight.set(step, (coordinates = []));
    coordinates.push([grid.lon[i] / grid.w[i], grid.lat[i] / grid.w[i]]);
  }
  return Array.from(byWeight, ([step, coordinates]): DensityFeature => ({
    type: 'Feature',
    properties: { lvl, w: WEIGHT_STEP ** step },
    geometry: { type: 'MultiPoint', coordinates },
  }));
}

// The locations as features, those with as many companies together, most companies first:
// the map draws them in this order, so a small point is never hidden under a large one.
function pointFeatures(locations: MapLocation[]): DensityFeature[] {
  const byCount = new Map<number, number[][]>();
  for (const { lon, lat, n } of locations) {
    let coordinates = byCount.get(n);
    if (!coordinates) byCount.set(n, (coordinates = []));
    coordinates.push([lon, lat]);
  }
  return Array.from(byCount)
    .sort(([a], [b]) => b - a)
    .map(([n, coordinates]): DensityFeature => ({
      type: 'Feature',
      properties: { lvl: RAW_LEVEL, w: heatWeight(n), n },
      geometry: { type: 'MultiPoint', coordinates },
    }));
}

// The widest neighbourhood the heat scales cover, in pixels at HEAT_LEVELS' first zoom:
// more than the heat's radius there.
const WIDEST_SCALE_PX = 16;

export function buildMapData(locations: MapLocation[]): MapData {
  const features = pointFeatures(locations);
  const scales: HeatScales = { size: [], peak: [] };

  if (locations.length > 0) {
    // Below the finest grid, the densest place is the busiest single location.
    const finestZoom = HEAT_LEVELS[HEAT_LEVELS.length - 1];
    let cellSize = CELL_PX / worldSize(finestZoom);
    scales.size.push(cellSize / 8);
    scales.peak.push(locations.reduce((max, { n }) => Math.max(max, heatWeight(n)), 0));

    // Each grid twice as coarse as the one before; every other one is a heat level.
    let grid = finestGrid(locations);
    const widest = WIDEST_SCALE_PX / worldSize(HEAT_LEVELS[0]);
    for (let zoom = finestZoom; ; zoom--) {
      scales.size.push(cellSize);
      scales.peak.push(maxWeight(grid));
      if (HEAT_LEVELS.includes(zoom)) features.push(...cellFeatures(grid, zoom));
      if (cellSize >= widest) break;
      grid = coarser(grid);
      cellSize *= 2;
    }
  }

  return {
    geojson: { type: 'FeatureCollection', features },
    scales,
    pick: buildPickIndex(locations),
    count: locations.length,
  };
}

/**
 * The locations in a grid, for finding the one under the pointer: MapLibre can only say
 * which feature is there, and a feature here is every location with as many companies.
 */
export interface PickIndex {
  locations: MapLocation[];
  // Each location's Mercator coordinates.
  x: Float64Array;
  y: Float64Array;
  // The grid: cols x rows cells from (minX, minY); the locations of cell c are
  // order[start[c]] .. order[start[c + 1] - 1].
  minX: number;
  minY: number;
  cols: number;
  rows: number;
  start: Int32Array;
  order: Int32Array;
}

// The pick grid's cells per world width: a cell is a pixel at zoom 6.
const PICK_CELLS = worldSize(6);

function buildPickIndex(locations: MapLocation[]): PickIndex {
  const count = locations.length;
  const x = new Float64Array(count);
  const y = new Float64Array(count);
  let minX = Infinity;
  let minY = Infinity;
  let maxX = -Infinity;
  let maxY = -Infinity;
  for (let i = 0; i < count; i++) {
    x[i] = mercatorX(locations[i].lon);
    y[i] = mercatorY(locations[i].lat);
    minX = Math.min(minX, x[i]);
    maxX = Math.max(maxX, x[i]);
    minY = Math.min(minY, y[i]);
    maxY = Math.max(maxY, y[i]);
  }
  if (count === 0) minX = minY = maxX = maxY = 0;

  const cols = Math.floor((maxX - minX) * PICK_CELLS) + 1;
  const rows = Math.floor((maxY - minY) * PICK_CELLS) + 1;
  const cellOf = (i: number) =>
    Math.floor((y[i] - minY) * PICK_CELLS) * cols + Math.floor((x[i] - minX) * PICK_CELLS);

  // A counting sort of the locations by cell.
  const start = new Int32Array(cols * rows + 1);
  for (let i = 0; i < count; i++) start[cellOf(i) + 1]++;
  for (let c = 0; c < cols * rows; c++) start[c + 1] += start[c];
  const next = start.slice(0, cols * rows);
  const order = new Int32Array(count);
  for (let i = 0; i < count; i++) order[next[cellOf(i)]++] = i;

  return { locations, x, y, minX, minY, cols, rows, start, order };
}

/**
 * The location drawn under a point of the map (in Mercator coordinates) at a zoom, or
 * null: the nearest of those whose circle, of radiusOf(n) pixels and never taken for less
 * than minRadius, is within slop pixels.
 */
export function pickLocation(
  index: PickIndex,
  mx: number,
  my: number,
  zoom: number,
  radiusOf: (n: number) => number,
  minRadius: number,
  slop: number,
): MapLocation | null {
  const { locations, x, y, minX, minY, cols, rows, start, order } = index;
  const size = worldSize(zoom);
  const reach = (Math.max(radiusOf(Infinity), minRadius) + slop) / size;
  const col0 = Math.max(0, Math.floor((mx - reach - minX) * PICK_CELLS));
  const col1 = Math.min(cols - 1, Math.floor((mx + reach - minX) * PICK_CELLS));
  const row0 = Math.max(0, Math.floor((my - reach - minY) * PICK_CELLS));
  const row1 = Math.min(rows - 1, Math.floor((my + reach - minY) * PICK_CELLS));

  let best: MapLocation | null = null;
  let bestDistance = Infinity;
  for (let row = row0; row <= row1; row++) {
    for (let col = col0; col <= col1; col++) {
      const cell = row * cols + col;
      for (let k = start[cell]; k < start[cell + 1]; k++) {
        const i = order[k];
        const distance = Math.hypot(x[i] - mx, y[i] - my) * size;
        if (distance >= bestDistance) continue;
        if (distance <= Math.max(radiusOf(locations[i].n), minRadius) + slop) {
          best = locations[i];
          bestDistance = distance;
        }
      }
    }
  }
  return best;
}
