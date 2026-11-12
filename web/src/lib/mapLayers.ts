import type {
  CircleLayerSpecification,
  ExpressionSpecification,
  FilterSpecification,
  HeatmapLayerSpecification,
} from 'maplibre-gl';
import { HEAT_LEVELS, RAW_LEVEL, peakWeight, type HeatScales } from './density';
import { worldSize } from './mercator';
import type { MapTheme } from './types';

/*
 * How the companies are drawn: as a heat of their density, which carries the picture from
 * country to city level and is gone by street level, under a point per location, which
 * starts as a speck and grows into a circle sized and coloured by its number of companies.
 * Everything changes continuously with the zoom, so there is no level at which the map
 * switches from one look to another.
 */

type CirclePaint = NonNullable<CircleLayerSpecification['paint']>;
type HeatPaint = NonNullable<HeatmapLayerSpecification['paint']>;
type RGB = [number, number, number];
type Stops = [zoom: number, value: number][];

// Expressions are built from plain arrays; MapLibre validates them when the layer is added.
const expr = (e: unknown[]) => e as ExpressionSpecification;

const clamp01 = (t: number) => Math.min(Math.max(t, 0), 1);
const lerp = (a: number, b: number, t: number) => a + (b - a) * t;

// The value at a zoom of [zoom, value] stops, as MapLibre interpolates them.
function atZoom(stops: Stops, zoom: number): number {
  if (zoom <= stops[0][0]) return stops[0][1];
  for (let i = 1; i < stops.length; i++) {
    if (zoom <= stops[i][0]) {
      return lerp(stops[i - 1][1], stops[i][1], (zoom - stops[i - 1][0]) / (stops[i][0] - stops[i - 1][0]));
    }
  }
  return stops[stops.length - 1][1];
}

const byZoom = (stops: Stops) => expr(['interpolate', ['linear'], ['zoom'], ...stops.flat()]);

/* ---------------------------------- Colours ---------------------------------- */

/** The classes a location's number of companies falls in, as the legend names them. */
export const DENSITY_CLASSES = [
  { from: 1, label: '1' },
  { from: 2, label: '2–4' },
  { from: 5, label: '5–9' },
  { from: 10, label: '10–24' },
  { from: 25, label: '25+' },
];

interface Palette {
  /** The colour of a point, per density class. */
  points: string[];
  /** The heat's colours, from the sparsest places it shows to the densest. */
  heat: RGB[];
  /** The heat's opacity where it is densest. */
  heatOpacity: number;
  /**
   * How far up the heat's scale the densest place reaches (1 being its end), by zoom. From
   * afar it overshoots, so that every large city glows and not only the capital; inside a
   * city it does not, and on the dark map stays well short: a district-wide patch of the
   * palette's bright end would glare.
   */
  heatGain: Stops;
  /**
   * How far along its colours the heat under the points goes, and at what share of its
   * opacity: the points must stand out against it, so on the dark map, where the dense end
   * is as bright as they are, it stops short of that end.
   */
  under: { span: number; opacity: number };
}

// One ramp per basemap in the app's brand blue (Tailwind's blue, as --color-brand-* in
// index.css): on the light map more companies are darker, on the dark map brighter. The
// points and the heat share it, so a colour means the same density in both. The heat under
// the points stops short of their colours, so that the points, which have no ring, still
// stand out against it.
const PALETTES: Record<MapTheme, Palette> = {
  voyager: {
    // brand-500 .. brand-950
    points: ['#3b82f6', '#2563eb', '#1d4ed8', '#1e40af', '#172554'],
    // brand-200 .. brand-900
    heat: [
      [191, 219, 254],
      [147, 197, 253],
      [96, 165, 250],
      [59, 130, 246],
      [37, 99, 235],
      [29, 78, 216],
      [30, 64, 175],
      [30, 58, 138],
    ],
    heatOpacity: 0.82,
    heatGain: [
      [6, 3],
      [9, 1.6],
      [11, 0.5],
    ],
    under: { span: 0.6, opacity: 0.75 },
  },
  dark: {
    // brand-400 .. brand-50
    points: ['#60a5fa', '#93c5fd', '#bfdbfe', '#dbeafe', '#eff6ff'],
    // brand-950 .. brand-200
    heat: [
      [23, 37, 84],
      [30, 58, 138],
      [30, 64, 175],
      [29, 78, 216],
      [37, 99, 235],
      [59, 130, 246],
      [96, 165, 250],
      [147, 197, 253],
      [191, 219, 254],
    ],
    heatOpacity: 0.9,
    heatGain: [
      [6, 3],
      [8, 1.5],
      [9.5, 0.5],
      [11, 0.25],
    ],
    under: { span: 0.45, opacity: 0.7 },
  },
};

/** The colour of a location with n companies. */
export function pointColor(theme: MapTheme, n: number): string {
  const { points } = PALETTES[theme];
  let colour = points[0];
  DENSITY_CLASSES.forEach(({ from }, i) => {
    if (n >= from) colour = points[i];
  });
  return colour;
}

function pointColorExpression(theme: MapTheme): ExpressionSpecification {
  const { points } = PALETTES[theme];
  const steps = DENSITY_CLASSES.slice(1).flatMap(({ from }, i) => [from, points[i + 1]]);
  return expr(['step', ['get', 'n'], points[0], ...steps]);
}

/* ---------------------------------- Points ---------------------------------- */

// A point's radius in pixels by zoom: of a location with one company, and of one with
// MANY_COMPANIES or more. In between it grows with the logarithm of the number.
const POINT_RADIUS: [zoom: number, one: number, many: number][] = [
  [6, 0.8, 1.6],
  [9, 1, 2],
  [11, 1.25, 2.6],
  [12, 1.5, 3.2],
  [13, 2, 4.4],
  [14, 2.8, 6.2],
  [15, 3.6, 8.5],
  [16, 4.6, 11],
  [18, 6.5, 16],
];
const MANY_COMPANIES = 50;

/**
 * How sparse the locations are, from 0 (the whole country's, or any filter matching as
 * many as a large city has) to 1 (a thousand or less). Specks are right when there are
 * hundreds of thousands of points, but a filter that leaves a thousand would lose them on
 * the map, so the sparser the points, the larger and more solid they are drawn.
 */
export function sparseness(count: number): number {
  return clamp01(Math.log10(150_000 / Math.max(count, 1)) / 2.2);
}

// Sparse points grow up to this many times, wherever they would otherwise be specks.
const SPARSE_GROWTH = 3;
const SPARSE_UNTIL: Stops = [
  [10, 1],
  [15, 0],
];

// How much of the sparseness applies at a zoom: all of it far out, none at street level.
const sparseAt = (zoom: number, sparse: number) => sparse * atZoom(SPARSE_UNTIL, zoom);

function radiusStops(sparse: number): typeof POINT_RADIUS {
  return POINT_RADIUS.map(([zoom, one, many]): (typeof POINT_RADIUS)[number] => {
    const growth = lerp(1, SPARSE_GROWTH, sparseAt(zoom, sparse));
    return [zoom, one * growth, many * growth];
  });
}

/** The radius in pixels of a location's point at a zoom, by its number of companies. */
export function pointRadiusAt(zoom: number, sparse: number): (n: number) => number {
  const stops = radiusStops(sparse);
  const one = atZoom(stops.map(([z, r]): Stops[number] => [z, r]), zoom);
  const many = atZoom(stops.map(([z, , r]): Stops[number] => [z, r]), zoom);
  const logMany = Math.log(MANY_COMPANIES);
  return (n) => one + (many - one) * Math.min(1, Math.log(n) / logMany);
}

// The same radius as a MapLibre expression, grown by `grow` pixels.
function radiusExpression(sparse: number, grow = 0): ExpressionSpecification {
  const size = ['min', 1, ['/', ['ln', ['get', 'n']], Math.log(MANY_COMPANIES)]];
  const stops = radiusStops(sparse).flatMap(([zoom, one, many]) => [zoom, ['+', one + grow, ['*', many - one, size]]]);
  return expr(['interpolate', ['linear'], ['zoom'], ...stops]);
}

// Far out the points are translucent, so that where they pile up shows; by street level
// each is a solid mark.
const POINT_OPACITY: Stops = [
  [6, 0.55],
  [11.5, 0.55],
  [13, 0.8],
  [14.5, 1],
];
const SPARSE_POINT_OPACITY = 0.95;

// The points are plain discs, with no ring: only the one under the pointer has one.
export function pointsPaint(theme: MapTheme, sparse: number): CirclePaint {
  return {
    'circle-radius': radiusExpression(sparse),
    'circle-color': pointColorExpression(theme),
    'circle-opacity': byZoom(
      POINT_OPACITY.map(([zoom, opacity]): Stops[number] => [
        zoom,
        lerp(opacity, Math.max(opacity, SPARSE_POINT_OPACITY), sparseAt(zoom, sparse)),
      ]),
    ),
    'circle-stroke-width': 0,
  };
}

/** The point under the pointer, drawn again on top: a little larger and solid, with no ring. */
export function hoverPaint(theme: MapTheme, sparse: number): CirclePaint {
  return {
    'circle-radius': radiusExpression(sparse, 2),
    'circle-color': pointColorExpression(theme),
    'circle-stroke-width': 0,
  };
}

/** The radius in pixels of a density class's dot in the legend: its point at street level. */
export function legendRadius(from: number): number {
  return pointRadiusAt(15, 0)(from);
}

/* ----------------------------------- Heat ----------------------------------- */

// The heat's radius in pixels: tight around towns from afar, wider as the map closes in
// and the locations spread apart.
const HEAT_RADIUS: Stops = [
  [6, 9],
  [8, 12],
  [10, 16],
  [12, 22],
  [14, 30],
  [15.5, 36],
];

// The heat's share of its opacity: full until city level, then handing over to the points.
const HEAT_FADE: Stops = [
  [9, 1],
  [10.5, 0.85],
  [12.5, 0.65],
  [13.5, 0.5],
  [14.5, 0.25],
  [15.5, 0],
];
/** The zoom from which there is no heat. */
export const HEAT_MAX_ZOOM = HEAT_FADE[HEAT_FADE.length - 1][0];

/*
 * The heat is drawn twice. Until the points of a city centre can be told apart it lies
 * over them: there are more points than pixels there, a solid patch whatever its colour,
 * and it is the heat that shows how dense the patch is, while the sparse places, where the
 * heat is faint, keep their points. Closer in it lies under the points (and under the
 * roads), as the ground they stand on. Between HEAT_OVER_UNTIL's zooms one takes over
 * from the other. Sparse points never pile up, so the sparser they are, the more of the
 * heat lies under them at every zoom.
 */
export type HeatPart = 'over' | 'under';
const HEAT_OVER_UNTIL: Stops = [
  [11.5, 1],
  [13, 0],
];

// The share of the heat that lies over the points at a zoom.
const heatOverAt = (zoom: number, sparse: number) => atZoom(HEAT_OVER_UNTIL, zoom) * (1 - sparse);

// The opacity of a part of the heat by zoom.
function heatOpacity(part: HeatPart, sparse: number): ExpressionSpecification {
  const zooms = [...new Set([...HEAT_FADE, ...HEAT_OVER_UNTIL].map(([zoom]) => zoom))].sort((a, b) => a - b);
  return byZoom(
    zooms.map((zoom): Stops[number] => {
      const over = heatOverAt(zoom, sparse);
      return [zoom, atZoom(HEAT_FADE, zoom) * (part === 'over' ? over : 1 - over)];
    }),
  );
}

// MapLibre's heat kernel: a location adds GAUSS * weight * intensity at its centre, and
// over an area as much as it would add to a square of KERNEL_SIDE radii at that level.
const GAUSS = 0.3989422804014327;
const KERNEL_SIDE = Math.sqrt(Math.PI / 4.5);

// The colours span densities HEAT_RANGE apart, on a logarithmic scale: villages, towns and
// city centres differ by orders of magnitude, and a linear scale would show only the last.
const HEAT_RANGE = 50;
// The least weight the densest place is taken to have, so that a filter matching a few
// scattered companies gives each a modest glow and not the colours of a city centre.
const MIN_PEAK = 8;

// The density, of 0..1, drawn in the colour at position t of 0..1 along the palette.
const densityAt = (t: number) => (HEAT_RANGE ** t - 1) / (HEAT_RANGE - 1);

// The heat's colour at position t along the palette, opaque.
function heatColorAt(heat: RGB[], t: number): RGB {
  const at = clamp01(t) * (heat.length - 1);
  const i = Math.min(Math.floor(at), heat.length - 2);
  return heat[i].map((channel, c) => Math.round(lerp(channel, heat[i + 1][c], at - i))) as RGB;
}

// Its opacity there: none at the sparse end, rising quickly, then levelling off.
const heatAlphaAt = (t: number, max: number) => max * (1 - (1 - clamp01(t)) ** 2.2);

// The colour of a part of the heat at position t of 0..1 along its scale.
function heatRgba(palette: Palette, part: HeatPart, t: number): string {
  const { span, opacity } = part === 'under' ? palette.under : { span: 1, opacity: 1 };
  const [r, g, b] = heatColorAt(palette.heat, t * span);
  return `rgba(${r}, ${g}, ${b}, ${heatAlphaAt(t, palette.heatOpacity * opacity).toFixed(3)})`;
}

const HEAT_COLOR_STOPS = 16;

function heatColorExpression(palette: Palette, part: HeatPart): ExpressionSpecification {
  const stops = [];
  for (let i = 0; i <= HEAT_COLOR_STOPS; i++) {
    const t = i / HEAT_COLOR_STOPS;
    stops.push(densityAt(t), heatRgba(palette, part, t));
  }
  return expr(['interpolate', ['linear'], ['heatmap-density'], ...stops]);
}

/**
 * The heat's intensity by zoom, which sets what density its hottest colour stands for:
 * that of the densest place among the locations shown, at the size of neighbourhood the
 * heat blurs over at that zoom. So the scale follows the data (a filter's hottest place is
 * as hot as the whole country's was) but not the view: panning or zooming never recolours
 * a place, and a city keeps its heat when its neighbours leave the screen.
 */
function heatIntensity(scales: HeatScales, gain: Stops): ExpressionSpecification {
  const stops: Stops = [];
  for (let zoom = HEAT_LEVELS[0] - 1; zoom <= HEAT_MAX_ZOOM + 0.5; zoom += 0.5) {
    const side = (KERNEL_SIDE * atZoom(HEAT_RADIUS, zoom)) / worldSize(zoom);
    const peak = Math.max(peakWeight(scales, side), MIN_PEAK);
    stops.push([zoom, atZoom(gain, zoom) / (GAUSS * peak)]);
  }
  return byZoom(stops);
}

export function heatPaint(
  theme: MapTheme,
  scales: HeatScales,
  part: HeatPart,
  sparse: number,
  shown: boolean,
): HeatPaint {
  const palette = PALETTES[theme];
  return {
    'heatmap-weight': expr(['get', 'w']),
    'heatmap-radius': byZoom(HEAT_RADIUS),
    'heatmap-intensity': heatIntensity(scales, palette.heatGain),
    'heatmap-color': heatColorExpression(palette, part),
    'heatmap-opacity': shown ? heatOpacity(part, sparse) : 0,
  };
}

/** The part of the heat that is drawn, or mostly drawn, at a zoom. */
export function heatPartAt(zoom: number, sparse: number): HeatPart {
  return heatOverAt(zoom, sparse) >= 0.5 ? 'over' : 'under';
}

/** The colours of a part of the heat as a CSS gradient, sparse to dense, for the legend. */
export function heatGradient(theme: MapTheme, part: HeatPart): string {
  const palette = PALETTES[theme];
  const stops = [0.1, 0.25, 0.4, 0.55, 0.7, 0.85, 1].map((t) => heatRgba(palette, part, t));
  return `linear-gradient(to right, ${stops.join(', ')})`;
}

/* ---------------------------------- Layers ---------------------------------- */

/** The features drawn as points. */
export const POINTS_FILTER: FilterSpecification = ['==', ['get', 'lvl'], RAW_LEVEL];

/** The features drawn as heat: the cells of the level for the zoom, or the points. */
export const HEAT_FILTER = [
  '==',
  ['get', 'lvl'],
  ['step', ['zoom'], HEAT_LEVELS[0], ...HEAT_LEVELS.slice(1).flatMap((zoom) => [zoom, zoom]), RAW_LEVEL, RAW_LEVEL],
] as unknown as FilterSpecification;
