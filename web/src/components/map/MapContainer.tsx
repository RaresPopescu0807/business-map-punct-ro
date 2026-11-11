import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Map as GlMap, useControl } from 'react-map-gl/maplibre';
import { MapLibreOverlay, type MapLibreOverlayProps } from '@deck.gl/maplibre';
import { ScatterplotLayer } from '@deck.gl/layers';
import { HeatmapLayer } from '@deck.gl/aggregation-layers';
import type { PickingInfo } from '@deck.gl/core';
import * as maplibregl from 'maplibre-gl';
import type { CompanyDetails, MapTheme, MapViewState } from '../../lib/types';
import type { MapLocation } from '../../lib/locations';
import {
  getDensityColor,
  calculatePointRadius,
  calculateHeatmapOpacity,
  HEATMAP_COLOR_RANGE_LIGHT,
  HEATMAP_COLOR_RANGE_DARK,
} from '../../lib/colors';
import { formatRON } from '../../lib/format';
import { useMapStyle } from '../../lib/mapStyles';

interface MapContainerProps {
  viewState: MapViewState;
  onViewStateChange: (vs: MapViewState) => void;
  /** How much of the map's left side is covered (by the sidebar); the view is centred on the rest. */
  leftInset: number;
  /** The locations to draw: all of them, or those matching the filter with their matching count. */
  locations: MapLocation[];
  isFiltered: boolean;
  /** Whether the density heatmap is drawn under the points (it fades out as the map zooms in). */
  showHeatmap: boolean;
  mapTheme?: MapTheme;
  onPointClick: (location: MapLocation) => void;
  /** Loads the companies at a location for the tooltip, largest turnover first. */
  loadPreview: (location: MapLocation) => Promise<CompanyDetails[]>;
}

// How long the pointer must rest on a location before its companies are loaded.
const HOVER_DELAY_MS = 250;

// The map stays on Romania: zooming out stops at about the country with its neighbours'
// borders, and panning stops once Romania's border is BORDER_MARGIN_PX inside the edge of
// the uncovered map. When the whole country fits, it stays centred.
export const MIN_ZOOM = 6;
export const MAX_ZOOM = 18;
const ROMANIA_BOUNDS = { west: 20.26, east: 29.76, south: 43.62, north: 48.27 };
const BORDER_MARGIN_PX = 60;
// MapLibre's world size in pixels at zoom 0.
const TILE_SIZE = 512;

const clamp = (value: number, min: number, max: number) => Math.min(Math.max(value, min), max);

// Web Mercator coordinates in [0, 1], y growing southwards, and back.
const mercatorX = (lon: number) => (lon + 180) / 360;
const mercatorY = (lat: number) => (1 - Math.log(Math.tan(Math.PI / 4 + (lat * Math.PI) / 360)) / Math.PI) / 2;
const lonOf = (x: number) => x * 360 - 180;
const latOf = (y: number) => (360 / Math.PI) * Math.atan(Math.exp(Math.PI * (1 - 2 * y))) - 90;

// The centre coordinate within [min, max] that keeps a view of halfSpan within the bounds,
// or the middle of the bounds when the view is wider than they are.
function clampCentre(centre: number, min: number, max: number, halfSpan: number): number {
  const lo = min + halfSpan;
  const hi = max - halfSpan;
  return lo > hi ? (min + max) / 2 : clamp(centre, lo, hi);
}

// The view moved back onto Romania, for a visible map of width x height pixels.
function keepOnRomania(vs: MapViewState, width: number, height: number): MapViewState {
  const zoom = clamp(vs.zoom, MIN_ZOOM, MAX_ZOOM);
  if (width <= 0 || height <= 0) return { ...vs, zoom };

  const worldSize = TILE_SIZE * 2 ** zoom;
  const margin = BORDER_MARGIN_PX / worldSize;
  const x = clampCentre(
    mercatorX(vs.longitude),
    mercatorX(ROMANIA_BOUNDS.west) - margin,
    mercatorX(ROMANIA_BOUNDS.east) + margin,
    width / 2 / worldSize,
  );
  const y = clampCentre(
    mercatorY(vs.latitude),
    mercatorY(ROMANIA_BOUNDS.north) - margin,
    mercatorY(ROMANIA_BOUNDS.south) + margin,
    height / 2 / worldSize,
  );
  return { ...vs, zoom, longitude: lonOf(x), latitude: latOf(y) };
}

// The density legend: one dot per number of companies, its size and its colour on light
// and dark basemaps.
const DENSITY_LEGEND = [
  { label: '1', size: 'w-2 h-2', light: 'bg-blue-400/60', dark: 'bg-sky-400/60' },
  { label: '2-4', size: 'w-2.5 h-2.5', light: 'bg-blue-600', dark: 'bg-sky-400' },
  { label: '5-9', size: 'w-3 h-3', light: 'bg-blue-800', dark: 'bg-sky-300' },
  { label: '10+', size: 'w-3.5 h-3.5', light: 'bg-slate-900', dark: 'bg-white' },
];

function DeckGLOverlay(props: MapLibreOverlayProps) {
  const overlay = useControl<MapLibreOverlay>(() => new MapLibreOverlay(props));
  overlay.setProps(props);
  return null;
}

export const MapContainer: React.FC<MapContainerProps> = ({
  viewState,
  onViewStateChange,
  leftInset,
  locations,
  isFiltered,
  showHeatmap,
  mapTheme = 'voyager',
  onPointClick,
  loadPreview,
}) => {
  const isDark = mapTheme === 'dark';
  const mapStyle = useMapStyle(mapTheme);

  // Tooltip: the hovered location right away, its companies once loaded.
  const [hover, setHover] = useState<{ location: MapLocation; x: number; y: number } | null>(null);
  const [preview, setPreview] = useState<{ key: number; companies: CompanyDetails[] } | null>(null);
  const hoveredKey = useRef<number | null>(null);
  const containerRef = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState({ width: 0, height: 0 });
  const hoverTimer = useRef<number | undefined>(undefined);

  // The map's size, which decides how far it can pan.
  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;
    const observer = new ResizeObserver(([entry]) => {
      setSize({ width: entry.contentRect.width, height: entry.contentRect.height });
    });
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  // A new filter changes what the tooltip shows.
  useEffect(() => {
    hoveredKey.current = null;
    setPreview(null);
  }, [loadPreview]);

  const handleHover = useCallback((info: PickingInfo) => {
    const location = info.object as MapLocation | undefined;
    if (!location) {
      hoveredKey.current = null;
      window.clearTimeout(hoverTimer.current);
      setHover(null);
      return;
    }
    setHover({ location, x: info.x, y: info.y });
    if (hoveredKey.current === location.key) return;
    hoveredKey.current = location.key;
    window.clearTimeout(hoverTimer.current);
    hoverTimer.current = window.setTimeout(async () => {
      try {
        const companies = await loadPreview(location);
        // The pointer may have moved on while the companies were loading.
        if (hoveredKey.current === location.key) setPreview({ key: location.key, companies });
      } catch (err) {
        console.error('Hover preview error:', err);
      }
    }, HOVER_DELAY_MS);
  }, [loadPreview]);

  useEffect(() => () => window.clearTimeout(hoverTimer.current), []);

  // Deck.gl layers: the heatmap in the background (when shown) and the points in the foreground
  const layers = useMemo(() => {
    const deckLayers = [];

    // 1. Heatmap layer (when shown, and fading out as the map zooms in)
    if (showHeatmap) {
      const heatmapOpacity = calculateHeatmapOpacity(viewState.zoom);
      if (heatmapOpacity > 0.01) {
        deckLayers.push(
          new HeatmapLayer({
            id: 'business-heatmap',
            data: locations,
            getPosition: (d: MapLocation) => [d.lon, d.lat],
            getWeight: (d: MapLocation) => d.n, // Represents density of companies
            radiusPixels: 40, // Expanded radius to create broad, smooth heat zones
            intensity: 1.5,   // Higher intensity for vibrant coloration
            threshold: 0.03,  // Smooth edges with wider coverage
            colorRange: isDark ? HEATMAP_COLOR_RANGE_DARK : HEATMAP_COLOR_RANGE_LIGHT,
            opacity: heatmapOpacity,
          })
        );
      }
    }

    // 2. Scatterplot layer (always rendered on top, always pickable and clickable)
    deckLayers.push(
      new ScatterplotLayer({
        id: 'business-points',
        data: locations,
        getPosition: (d: MapLocation) => [d.lon, d.lat],
        getFillColor: (d: MapLocation) => getDensityColor(d.n, mapTheme),
        updateTriggers: {
          getFillColor: [mapTheme],
        },
        getRadius: calculatePointRadius(viewState.zoom),
        radiusMinPixels: 1,
        radiusMaxPixels: 4,
        pickable: true,
        autoHighlight: true,
        highlightColor: isDark ? [255, 255, 255, 240] : [15, 23, 42, 220],
        onHover: handleHover,
        onClick: (info) => {
          if (info.object) {
            onPointClick(info.object as MapLocation);
          }
        },
      })
    );

    return deckLayers;
  }, [locations, showHeatmap, viewState.zoom, mapTheme, isDark, onPointClick, handleHover]);

  const top = hover && preview?.key === hover.location.key ? preview.companies[0] : undefined;

  // Programmatic views (zoom buttons, county fly-to) are kept on Romania too, not just gestures.
  const visibleWidth = size.width - leftInset;
  const shownView = keepOnRomania(viewState, visibleWidth, size.height);

  return (
    <div ref={containerRef} className="relative w-full h-full">
      <GlMap
        mapLib={maplibregl}
        {...shownView}
        padding={{ top: 0, bottom: 0, left: leftInset, right: 0 }}
        onMove={(evt) => onViewStateChange(keepOnRomania(evt.viewState, visibleWidth, size.height))}
        minZoom={MIN_ZOOM}
        maxZoom={MAX_ZOOM}
        renderWorldCopies={false}
        mapStyle={mapStyle}
        style={{ width: '100%', height: '100%' }}
        attributionControl={false}
      >
        <DeckGLOverlay
          layers={layers}
          getCursor={({ isHovering }: { isHovering: boolean }) => (isHovering ? 'pointer' : 'default')}
        />
      </GlMap>

      {hover && (
        <div className="pointer-events-none absolute z-20" style={{ left: hover.x + 12, top: hover.y + 12 }}>
          <div className="px-3 py-2 bg-slate-900/95 text-white rounded-lg shadow-xl text-xs space-y-1 font-sans border border-slate-700 max-w-xs">
            {top ? (
              <>
                <div className="flex items-center gap-2">
                  <span className="px-1.5 py-0.5 text-[10px] font-bold rounded bg-slate-700">{top.forma_juridica}</span>
                  <span className="text-slate-400 font-mono">CUI: {top.cui}</span>
                </div>
                <div className="font-semibold">{top.denumire}</div>
                {top.cifra_afaceri > 0
                  ? <div className="font-bold text-emerald-400">{formatRON(top.cifra_afaceri)}</div>
                  : <div className="text-slate-400">Fără cifră de afaceri</div>}
                {top.numar_salariati > 0 && <div className="text-slate-300">{top.numar_salariati} angajați</div>}
              </>
            ) : (
              <div className="text-slate-400">Se încarcă...</div>
            )}
            {hover.location.n > 1 && (
              <div className="flex items-center gap-1.5 text-blue-300 font-semibold bg-blue-950/70 px-2 py-0.5 rounded border border-blue-800/60">
                <span>🏢</span>
                <span>
                  {hover.location.n} companii {isFiltered ? 'filtrate ' : ''}la această adresă
                </span>
              </div>
            )}
            <div className="text-[10px] text-slate-400 pt-0.5 border-t border-slate-800">Click pentru detalii complete</div>
          </div>
        </div>
      )}

      {/* Density legend */}
      <div className="absolute bottom-6 right-4 z-20 hidden sm:flex items-center gap-3 px-3 py-1.5 bg-white/90 dark:bg-slate-900/90 backdrop-blur-md rounded-xl border border-slate-200/80 dark:border-slate-800 shadow-lg text-[11px] text-slate-600 dark:text-slate-300 pointer-events-auto">
        <span className="font-semibold text-slate-700 dark:text-slate-200">Firme / punct:</span>
        {DENSITY_LEGEND.map((entry) => (
          <div key={entry.label} className="flex items-center gap-1.5">
            <span className={`${entry.size} rounded-full inline-block ${isDark ? entry.dark : entry.light}`} />
            <span>{entry.label}</span>
          </div>
        ))}
      </div>
    </div>
  );
};
