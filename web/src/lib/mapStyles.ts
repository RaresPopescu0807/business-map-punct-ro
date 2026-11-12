import { useEffect, useState } from 'react';
import type {
  ExpressionSpecification,
  FillLayerSpecification,
  HillshadeLayerSpecification,
  LayerSpecification,
  StyleSpecification,
} from 'maplibre-gl';
import type { MapTheme } from './types';

const STYLE_URLS: Record<MapTheme, string> = {
  voyager: 'https://basemaps.cartocdn.com/gl/voyager-gl-style/style.json',
  dark: 'https://basemaps.cartocdn.com/gl/dark-matter-gl-style/style.json',
};

type PaintOverrides = [RegExp, Record<string, unknown>][];

// The opacity of an area fill rising with the zoom: [zoom, opacity] pairs.
function fadeIn(...stops: [number, number][]): ExpressionSpecification {
  return ['interpolate', ['linear'], ['zoom'], ...stops.flat()] as ExpressionSpecification;
}

/*
 * The green of the map. Carto draws every green kind of land in one layer that starts at
 * zoom 7, so zooming in from the country a green Carpathians appears from nowhere; and its
 * tiles hold more of the meadows at each zoom until zoom 11, so the green then spreads in
 * steps until it covers most of Transylvania. Here each kind has its layer and its own
 * opacity by zoom, and none starts at a zoom: whatever appears, fades in.
 */
type GreenKind = 'protectedAreas' | 'openLand' | 'woods' | 'parks';

// The kinds of area of the tiles' landuse layer that each layer draws.
const GREEN_KINDS: Record<GreenKind, string[]> = {
  protectedAreas: ['national_park', 'nature_reserve'],
  openLand: ['meadow', 'grass', 'grassland', 'scrub', 'heath'],
  woods: ['wood', 'forest'],
  parks: ['park', 'garden', 'recreation_ground', 'village_green', 'allotments', 'golf_course', 'cemetery', 'stadium'],
};

// Carto's layers the green ones stand in for: each is replaced by those listed, bottom to
// top. The parks go where Carto draws cemeteries and stadiums: over the residential areas.
const GREEN_LAYERS: Record<string, GreenKind[]> = {
  landcover: ['protectedAreas', 'openLand', 'woods'],
  park_national_park: [],
  park_nature_reserve: [],
  landuse: ['parks'],
};
// The one whose source the green layers share.
const GREEN_TEMPLATE = 'landcover';

type GreenPaint = Record<GreenKind, NonNullable<FillLayerSpecification['paint']>>;

/*
 * - The woods are the relief of the map: they cover the mountains, so they are there from
 *   the country level, as a faint tint that slowly gains strength.
 * - Open land (meadows, grass) is as wide as the woods where the tiles have all of it, and
 *   they only do from zoom 11: it fades in after that, paler than the woods, so that the
 *   two can be told apart and the villages among the meadows are not islands in a green sea.
 * - Protected areas lie over the woods and have the outlines of an administration, not of
 *   the land: they are a hint of a tint, the same at every zoom.
 * - Parks are the green of the cities, where they are landmarks.
 */
const GREEN: Record<MapTheme, GreenPaint> = {
  voyager: {
    protectedAreas: { 'fill-color': '#96cc70', 'fill-opacity': 0.07 },
    openLand: { 'fill-color': '#a9d27c', 'fill-opacity': fadeIn([10.5, 0], [12, 0.12], [14, 0.2]) },
    woods: { 'fill-color': '#96cc70', 'fill-opacity': fadeIn([6, 0.11], [8, 0.13], [11, 0.25], [14, 0.4]) },
    parks: { 'fill-color': '#86c865', 'fill-opacity': fadeIn([8, 0.15], [11, 0.3], [14, 0.45]) },
  },
  dark: {
    protectedAreas: { 'fill-color': '#346842', 'fill-opacity': 0.08 },
    openLand: { 'fill-color': '#2f5a3e', 'fill-opacity': fadeIn([10.5, 0], [12, 0.14], [14, 0.22]) },
    woods: { 'fill-color': '#346842', 'fill-opacity': fadeIn([6, 0.17], [8, 0.22], [11, 0.32], [14, 0.45]) },
    parks: { 'fill-color': '#3a7449', 'fill-opacity': fadeIn([8, 0.25], [11, 0.35], [14, 0.5]) },
  },
};

// The style with its green layers replaced by ours, or as it is if it has no layer to
// model them on.
function regreen(style: StyleSpecification, paint: GreenPaint): StyleSpecification {
  const template = style.layers.find((layer) => layer.id === GREEN_TEMPLATE);
  if (!template || template.type !== 'fill') return style;

  const greenLayer = (kind: GreenKind): LayerSpecification => {
    // Not the template's minzoom: the layer is drawn at every zoom.
    const { minzoom: _minzoom, ...shared } = template;
    return {
      ...shared,
      id: `green_${kind}`,
      filter: ['in', ['get', 'kind'], ['literal', GREEN_KINDS[kind]]],
      paint: paint[kind],
    };
  };
  return {
    ...style,
    layers: style.layers.flatMap((layer) => GREEN_LAYERS[layer.id]?.map(greenLayer) ?? [layer]),
  };
}

/*
 * The relief of the map: the shading of the land's slopes, as lit from the north-west.
 * Carto's basemaps have none; it is drawn from Mapterhorn's elevation tiles, which are free
 * to use with attribution. Should they fail to load, the map is the same without it.
 */
const RELIEF_SOURCE = 'relief';
const RELIEF_TILES = {
  type: 'raster-dem',
  tiles: ['https://tiles.mapterhorn.com/{z}/{x}/{y}.webp'],
  encoding: 'terrarium',
  // The tiles are 512 pixels wide and drawn at twice that: soft shading does not need
  // their full detail, and a view then takes a quarter of the tiles (some 0.8 MB, not
  // 1.7 MB, for the whole country).
  tileSize: 1024,
  // The most detailed tiles there are of Romania; closer in, they are stretched.
  maxzoom: 12,
  attribution: "<a href='https://mapterhorn.com/attribution'>© Mapterhorn</a>",
} as const;

// The relief lies over the land and its green, and under the water, roads and borders:
// it is drawn before this layer.
const RELIEF_BEFORE = 'waterway';

/*
 * The relief is strongest from afar, where it is the Carpathians that give the country its
 * shape, and fades towards street level, where the elevation is too coarse for the streets
 * and would only smudge them.
 */
const RELIEF_STRENGTH = fadeIn([6, 0.3], [9, 0.32], [12, 0.25], [14, 0.12], [16, 0]);

// Igor's method shades the slopes and leaves flat land untouched, so the plains keep their
// colour and the companies on them their contrast. The light keeps to the map's north-west
// however the map is turned.
const RELIEF: Record<MapTheme, NonNullable<HillshadeLayerSpecification['paint']>> = {
  voyager: {
    'hillshade-method': 'igor',
    'hillshade-illumination-anchor': 'map',
    'hillshade-shadow-color': '#7a6a58',
    'hillshade-highlight-color': '#ffffff',
    'hillshade-exaggeration': RELIEF_STRENGTH,
  },
  dark: {
    'hillshade-method': 'igor',
    'hillshade-illumination-anchor': 'map',
    'hillshade-shadow-color': '#000000',
    'hillshade-highlight-color': '#6b7f9e',
    'hillshade-exaggeration': RELIEF_STRENGTH,
  },
};

// The style with the relief, or as it is if it lacks the layer the relief goes under.
function withRelief(style: StyleSpecification, paint: (typeof RELIEF)[MapTheme]): StyleSpecification {
  if (!style.layers.some((layer) => layer.id === RELIEF_BEFORE)) return style;
  const relief: LayerSpecification = { id: 'relief', type: 'hillshade', source: RELIEF_SOURCE, paint };
  return {
    ...style,
    sources: { ...style.sources, [RELIEF_SOURCE]: { ...RELIEF_TILES, tiles: [...RELIEF_TILES.tiles] } },
    layers: style.layers.flatMap((layer) => (layer.id === RELIEF_BEFORE ? [relief, layer] : [layer])),
  };
}

// Carto's basemaps are muted: Voyager's water, roads and borders are washed out, and Dark
// Matter is nearly all black and grey. These paint properties, for the layers whose id
// matches, give both more colour (the greens have theirs above). Tunnels keep their own
// colours.
const PAINT: Record<MapTheme, PaintOverrides> = {
  voyager: [
    [/^background$/, { 'background-color': '#f7f1e6' }],
    [/^landuse_residential$/, { 'fill-color': 'rgba(238, 222, 196, 0.6)' }],
    [/^water$/, { 'fill-color': '#86c1e8' }],
    [/^water_shadow$/, { 'fill-color': '#9ccdee' }],
    [/^waterway$/, { 'line-color': '#86c1e8' }],
    [/^(road|bridge)_(mot|trunk)_fill/, { 'line-color': '#ffc457' }],
    [/^(road|bridge)_(mot|trunk)_case/, { 'line-color': '#e0962a' }],
    [/^(road|bridge)_(pri|sec)_fill/, { 'line-color': '#fff09c' }],
    [/^(road|bridge)_(pri|sec)_case/, { 'line-color': '#e8c66e' }],
    [/^boundary_country_inner$/, { 'line-color': '#b4788f' }],
    [/^boundary_(county|state)$/, { 'line-color': '#d3a3b1' }],
    [/^place_(hamlet|suburbs|villages|town|city|capital)/, { 'text-color': '#223d5c' }],
  ],
  dark: [
    [/^background$/, { 'background-color': '#11151d' }],
    [/^landuse_residential$/, { 'fill-color': 'rgba(44, 49, 64, 0.55)' }],
    [/^water$/, { 'fill-color': '#163a5c' }],
    [/^water_shadow$/, { 'fill-color': '#122f4b' }],
    [/^waterway$/, { 'line-color': '#24557f' }],
    [/^(road|bridge)_(mot|trunk)_fill/, { 'line-color': '#b27a2c' }],
    [/^(road|bridge)_(mot|trunk)_case/, { 'line-color': '#5a3d16' }],
    [/^(road|bridge)_(pri|sec)_fill/, { 'line-color': '#6a6d7f' }],
    [/^(road|bridge)_(pri|sec)_case/, { 'line-color': '#2b2e3a' }],
    [/^boundary_country_inner$/, { 'line-color': '#9a7392' }],
    [/^boundary_(county|state)$/, { 'line-color': '#55485f' }],
    [/^place_(town|city|capital)/, { 'text-color': '#dde3f0' }],
    [/^place_(hamlet|suburbs|villages)/, { 'text-color': '#b4bccb' }],
  ],
};

function recolour(style: StyleSpecification, overrides: PaintOverrides): StyleSpecification {
  return {
    ...style,
    layers: style.layers.map((layer) => {
      const paint = overrides.filter(([pattern]) => pattern.test(layer.id)).map(([, p]) => p);
      if (paint.length === 0) return layer;
      return { ...layer, paint: Object.assign({}, 'paint' in layer ? layer.paint : {}, ...paint) } as typeof layer;
    }),
  };
}

// The recoloured styles, loaded once and shared.
const loading: Partial<Record<MapTheme, Promise<StyleSpecification>>> = {};

function loadStyle(theme: MapTheme): Promise<StyleSpecification> {
  loading[theme] ??= fetch(STYLE_URLS[theme])
    .then((res) => {
      if (!res.ok) throw new Error(`${theme} style: HTTP ${res.status}`);
      return res.json() as Promise<StyleSpecification>;
    })
    .then((style) => withRelief(recolour(regreen(style, GREEN[theme]), PAINT[theme]), RELIEF[theme]));
  return loading[theme];
}

/**
 * The recoloured basemap style of a theme: undefined while it loads (so the map doesn't
 * first draw the plain one), or its plain URL if it fails to load. Both themes are loaded
 * up front, so switching between them is immediate.
 */
export function useMapStyle(theme: MapTheme): string | StyleSpecification | undefined {
  const [styles, setStyles] = useState<Partial<Record<MapTheme, StyleSpecification | 'failed'>>>({});

  useEffect(() => {
    let active = true;
    for (const t of Object.keys(STYLE_URLS) as MapTheme[]) {
      loadStyle(t).then(
        (style) => active && setStyles((prev) => ({ ...prev, [t]: style })),
        (err) => {
          console.warn(`Falling back to the plain ${t} basemap:`, err);
          delete loading[t];
          if (active) setStyles((prev) => ({ ...prev, [t]: 'failed' }));
        },
      );
    }
    return () => {
      active = false;
    };
  }, []);

  const style = styles[theme];
  return style === 'failed' ? STYLE_URLS[theme] : style;
}
