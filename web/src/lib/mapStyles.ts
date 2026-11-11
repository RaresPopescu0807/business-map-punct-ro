import { useEffect, useState } from 'react';
import type { StyleSpecification } from 'maplibre-gl';
import type { MapTheme } from './types';

const STYLE_URLS: Record<MapTheme, string> = {
  voyager: 'https://basemaps.cartocdn.com/gl/voyager-gl-style/style.json',
  dark: 'https://basemaps.cartocdn.com/gl/dark-matter-gl-style/style.json',
};

type PaintOverrides = [RegExp, Record<string, unknown>][];

// The opacity of an area fill rising with the zoom: [zoom, opacity] pairs.
function fadeIn(...stops: [number, number][]): unknown[] {
  return ['interpolate', ['linear'], ['zoom'], ...stops.flat()];
}

// Forests and parks cover most of the Carpathians, so their green starts as a faint tint
// at country and region level and only reaches full strength at street level.
const GREEN_AREAS = /^(landcover|landuse|park_national_park|park_nature_reserve)$/;

// Carto's basemaps are muted: Voyager's greens, water, roads and borders are washed out, and
// Dark Matter is nearly all black and grey. These paint properties, for the layers whose id
// matches, give both more colour. Tunnels keep their own colours.
const PAINT: Record<MapTheme, PaintOverrides> = {
  voyager: [
    [/^background$/, { 'background-color': '#f7f1e6' }],
    [GREEN_AREAS, { 'fill-color': '#96cc70', 'fill-opacity': fadeIn([6, 0.08], [8, 0.13], [11, 0.25], [14, 0.42]) }],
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
    [GREEN_AREAS, { 'fill-color': '#346842', 'fill-opacity': fadeIn([6, 0.16], [8, 0.22], [11, 0.32], [14, 0.45]) }],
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
    .then((style) => recolour(style, PAINT[theme]));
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
