import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Layer, Map as GlMap, Source, type MapLayerMouseEvent, type MapStyleDataEvent } from 'react-map-gl/maplibre';
import * as maplibregl from 'maplibre-gl';
import type { AttributionControlOptions } from 'maplibre-gl';
import type { Feature, FeatureCollection } from 'geojson';
import type { CompanyDetails, MapTheme, MapViewState } from '../../lib/types';
import type { MapLocation } from '../../lib/locations';
import { buildMapData, pickLocation } from '../../lib/density';
import {
  DENSITY_CLASSES,
  HEAT_FILTER,
  HEAT_MAX_ZOOM,
  POINTS_FILTER,
  heatGradient,
  heatPaint,
  heatPartAt,
  hoverPaint,
  legendRadius,
  pointColor,
  pointRadiusAt,
  pointsPaint,
  sparseness,
} from '../../lib/mapLayers';
import { latOf, lonOf, mercatorX, mercatorY, worldSize } from '../../lib/mercator';
import { formatOtherNames, formatRON } from '../../lib/format';
import { useMapStyle } from '../../lib/mapStyles';

interface MapContainerProps {
  viewState: MapViewState;
  onViewStateChange: (vs: MapViewState) => void;
  /** How much of the map's left side is covered (by the sidebar); the view is centred on the rest. */
  leftInset: number;
  /** The locations to draw: all of them, or those matching the filter with their matching count. */
  locations: MapLocation[];
  isFiltered: boolean;
  /** Whether the density heat is drawn with the points (it fades out as the map zooms in). */
  showHeatmap: boolean;
  mapTheme?: MapTheme;
  onPointClick: (location: MapLocation) => void;
  /** A name of a commune, town, city or village clicked on the basemap: its OSM name and point. */
  onPlaceLabelClick: (name: string, lon: number, lat: number) => void;
  /** Loads the companies at a location for the tooltip, largest turnover first. */
  loadPreview: (location: MapLocation) => Promise<CompanyDetails[]>;
}

// How long the pointer must rest on a location before its companies are loaded.
const HOVER_DELAY_MS = 250;
// Whether there is a pointer that hovers (no on phones and tablets).
const CAN_HOVER = window.matchMedia('(hover: hover)').matches;

// The map stays on Romania: zooming out stops once the whole country fits the uncovered
// map with BORDER_MARGIN_PX around it, and panning stops once Romania's border is that far
// inside its edge. When the whole country fits, it stays centred. MIN_ZOOM is the floor
// for small screens, where the country is wider than the map.
export const MIN_ZOOM = 6;
export const MAX_ZOOM = 18;
const ROMANIA_BOUNDS = { west: 20.26, east: 29.76, south: 43.62, north: 48.27 };
const BORDER_MARGIN_PX = 24;

const clamp = (value: number, min: number, max: number) => Math.min(Math.max(value, min), max);

// The least zoom at which the whole of Romania, with its margin, fills a visible map of
// width x height pixels.
function fitZoom(width: number, height: number): number {
  const spanX = (mercatorX(ROMANIA_BOUNDS.east) - mercatorX(ROMANIA_BOUNDS.west)) * worldSize(0);
  const spanY = (mercatorY(ROMANIA_BOUNDS.south) - mercatorY(ROMANIA_BOUNDS.north)) * worldSize(0);
  const scale = Math.min((width - 2 * BORDER_MARGIN_PX) / spanX, (height - 2 * BORDER_MARGIN_PX) / spanY);
  return clamp(Math.log2(Math.max(scale, 1e-9)), MIN_ZOOM, MAX_ZOOM);
}

// The centre coordinate within [min, max] that keeps a view of halfSpan within the bounds,
// or the middle of the bounds when the view is wider than they are.
function clampCentre(centre: number, min: number, max: number, halfSpan: number): number {
  const lo = min + halfSpan;
  const hi = max - halfSpan;
  return lo > hi ? (min + max) / 2 : clamp(centre, lo, hi);
}

// The view moved back onto Romania, for a visible map of width x height pixels.
function keepOnRomania(vs: MapViewState, width: number, height: number): MapViewState {
  if (width <= 0 || height <= 0) return { ...vs, zoom: clamp(vs.zoom, MIN_ZOOM, MAX_ZOOM) };
  const zoom = clamp(vs.zoom, fitZoom(width, height), MAX_ZOOM);

  const size = worldSize(zoom);
  const margin = BORDER_MARGIN_PX / size;
  const x = clampCentre(
    mercatorX(vs.longitude),
    mercatorX(ROMANIA_BOUNDS.west) - margin,
    mercatorX(ROMANIA_BOUNDS.east) + margin,
    width / 2 / size,
  );
  const y = clampCentre(
    mercatorY(vs.latitude),
    mercatorY(ROMANIA_BOUNDS.north) - margin,
    mercatorY(ROMANIA_BOUNDS.south) + margin,
    height / 2 / size,
  );
  return { ...vs, zoom, longitude: lonOf(x), latitude: latOf(y) };
}

// The companies' source and layers.
const SOURCE_ID = 'companies';
const HEAT_UNDER_LAYER_ID = 'companies-heat-under';
const HEAT_OVER_LAYER_ID = 'companies-heat-over';
const POINTS_LAYER_ID = 'companies-points';
const HOVER_ID = 'companies-hover';

// The source's tiles stop at this zoom and are stretched beyond it, where they are still
// precise to a fraction of a pixel.
const SOURCE_MAX_ZOOM = 15;

// Where the companies go among the basemap's layers (the layer each is drawn before): the
// heat that lies under the points also under the roads, which stay readable over it, and
// the points (and the heat over them) over everything but the names of places and streets.
const HEAT_BEFORE = 'tunnel_service_case';
const POINTS_BEFORE = 'watername_ocean';

// A point answers the pointer from PICK_SLOP pixels around it, and as if it were at least
// MIN_PICK_RADIUS large: far out the points are specks, too small to aim at.
const MIN_PICK_RADIUS = 2.5;
const PICK_SLOP = 3;

const NO_FEATURES: FeatureCollection = { type: 'FeatureCollection', features: [] };

// The basemap's names of places are the symbol layers of its 'places' source layer; those of
// kind 'locality' are communes, towns, cities and villages (not countries, counties or
// neighbourhoods), which can be clicked to filter by them.
const PLACES_SOURCE_LAYER = 'places';
const LOCALITY = 'locality';

// The locality name under the pointer: its OSM name (the map writes the English one where
// there is one) and point.
function placeLabelAt(evt: MapLayerMouseEvent, layers: string[]): { name: string; lon: number; lat: number } | null {
  if (layers.length === 0) return null;
  for (const feature of evt.target.queryRenderedFeatures(evt.point, { layers })) {
    const name = feature.properties?.name;
    if (feature.properties?.kind === LOCALITY && typeof name === 'string' && feature.geometry.type === 'Point') {
      const [lon, lat] = feature.geometry.coordinates;
      return { name, lon, lat };
    }
  }
  return null;
}

// The credits of the map's data (OpenStreetMap, CARTO, Mapterhorn): MapLibre gathers them
// from the style's sources and shows them bottom right, as a line under the legend on wide
// maps and behind an (i) button on narrow ones. Their looks are in index.css.
const CREDITS: AttributionControlOptions = {};

// The credits' links open in a new tab, so that following one does not close the map.
function openCreditInNewTab(evt: React.MouseEvent) {
  const link = (evt.target as Element).closest<HTMLAnchorElement>('.maplibregl-ctrl-attrib a');
  if (!link) return;
  evt.preventDefault();
  window.open(link.href, '_blank', 'noopener');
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
  onPlaceLabelClick,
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

  const handleHover = useCallback((location: MapLocation | null, x = 0, y = 0) => {
    if (!location) {
      hoveredKey.current = null;
      window.clearTimeout(hoverTimer.current);
      setHover(null);
      return;
    }
    setHover({ location, x, y });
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

  // What the map draws of the locations, and how: see lib/density and lib/mapLayers.
  const mapData = useMemo(() => buildMapData(locations), [locations]);
  const sparse = sparseness(mapData.count);
  const [heatUnder, heatOver] = useMemo(
    () => [
      heatPaint(mapTheme, mapData.scales, 'under', sparse, showHeatmap),
      heatPaint(mapTheme, mapData.scales, 'over', sparse, showHeatmap),
    ],
    [mapTheme, mapData, sparse, showHeatmap],
  );
  const points = useMemo(() => pointsPaint(mapTheme, sparse), [mapTheme, sparse]);
  const hovered = useMemo(() => hoverPaint(mapTheme, sparse), [mapTheme, sparse]);

  // The location under the pointer.
  const locationAt = useCallback((evt: MapLayerMouseEvent) => {
    const zoom = evt.target.getZoom();
    return pickLocation(
      mapData.pick,
      mercatorX(evt.lngLat.lng),
      mercatorY(evt.lngLat.lat),
      zoom,
      pointRadiusAt(zoom, sparse),
      MIN_PICK_RADIUS,
      PICK_SLOP,
    );
  }, [mapData, sparse]);

  // The basemap layers the companies are drawn before, once the map's style has them: until
  // it does (and if a style lacks them), the companies go on top.
  const [before, setBefore] = useState<{ heat?: string; points?: string }>({});
  const [placeLayers, setPlaceLayers] = useState<string[]>([]);
  const findBasemapLayers = useCallback((evt: MapStyleDataEvent) => {
    const heat = evt.target.getLayer(HEAT_BEFORE) ? HEAT_BEFORE : undefined;
    const points = evt.target.getLayer(POINTS_BEFORE) ? POINTS_BEFORE : undefined;
    setBefore((prev) => (prev.heat === heat && prev.points === points ? prev : { heat, points }));
    const layers = evt.target
      .getStyle()
      .layers.filter((layer) => layer.type === 'symbol' && layer['source-layer'] === PLACES_SOURCE_LAYER)
      .map((layer) => layer.id);
    setPlaceLayers((prev) => (prev.join() === layers.join() ? prev : layers));
  }, []);

  // Whether the pointer is on a name of a place, which a click filters by.
  const [onPlaceLabel, setOnPlaceLabel] = useState(false);

  // The hovered location, for the layer that highlights it.
  const hoveredLocation = hover?.location;
  const hoverData = useMemo((): Feature | FeatureCollection => {
    if (!hoveredLocation) return NO_FEATURES;
    return {
      type: 'Feature',
      properties: { n: hoveredLocation.n },
      geometry: { type: 'Point', coordinates: [hoveredLocation.lon, hoveredLocation.lat] },
    };
  }, [hoveredLocation]);

  const top = hover && preview?.key === hover.location.key ? preview.companies[0] : undefined;

  // Programmatic views (zoom buttons, county fly-to) are kept on Romania too, not just gestures.
  const visibleWidth = size.width - leftInset;
  const shownView = keepOnRomania(viewState, visibleWidth, size.height);
  const minZoom = size.height > 0 && visibleWidth > 0 ? fitZoom(visibleWidth, size.height) : MIN_ZOOM;

  // A view that had to be moved back (a zoom-out button press past the limit, a resize)
  // is handed back, so that the next step starts from what is shown.
  const viewMoved =
    Math.abs(shownView.zoom - viewState.zoom) > 1e-6 ||
    Math.abs(shownView.longitude - viewState.longitude) > 1e-9 ||
    Math.abs(shownView.latitude - viewState.latitude) > 1e-9;
  useEffect(() => {
    if (viewMoved) onViewStateChange(shownView);
  });

  return (
    <div
      ref={containerRef}
      className={`relative w-full h-full ${isDark ? 'map-dark' : ''}`}
      onClickCapture={openCreditInNewTab}
    >
      <GlMap
        mapLib={maplibregl}
        {...shownView}
        padding={{ top: 0, bottom: 0, left: leftInset, right: 0 }}
        onMove={(evt) => {
          // The pointer no longer points at what it did.
          handleHover(null);
          onViewStateChange(keepOnRomania(evt.viewState, visibleWidth, size.height));
        }}
        onMouseMove={(evt) => {
          // A tap on a touch screen opens the details at once, without the tooltip.
          if (!CAN_HOVER) return;
          // A name of a place lies over the companies' points.
          const onLabel = placeLabelAt(evt, placeLayers) !== null;
          setOnPlaceLabel(onLabel);
          handleHover(onLabel ? null : locationAt(evt), evt.point.x, evt.point.y);
        }}
        onMouseOut={() => {
          setOnPlaceLabel(false);
          handleHover(null);
        }}
        onClick={(evt) => {
          const label = placeLabelAt(evt, placeLayers);
          if (label) {
            onPlaceLabelClick(label.name, label.lon, label.lat);
            return;
          }
          const location = locationAt(evt);
          if (location) onPointClick(location);
        }}
        cursor={hover || onPlaceLabel ? 'pointer' : 'default'}
        minZoom={minZoom}
        maxZoom={MAX_ZOOM}
        renderWorldCopies={false}
        mapStyle={mapStyle}
        style={{ width: '100%', height: '100%' }}
        attributionControl={CREDITS}
        onStyleData={findBasemapLayers}
      >
        <Source id={SOURCE_ID} type="geojson" data={mapData.geojson} maxzoom={SOURCE_MAX_ZOOM} buffer={0} tolerance={0}>
          <Layer
            id={HEAT_UNDER_LAYER_ID}
            type="heatmap"
            filter={HEAT_FILTER}
            maxzoom={HEAT_MAX_ZOOM}
            paint={heatUnder}
            beforeId={before.heat}
          />
          <Layer
            id={POINTS_LAYER_ID}
            type="circle"
            filter={POINTS_FILTER}
            paint={points}
            beforeId={before.points}
          />
          <Layer
            id={HEAT_OVER_LAYER_ID}
            type="heatmap"
            filter={HEAT_FILTER}
            maxzoom={HEAT_MAX_ZOOM}
            paint={heatOver}
            beforeId={before.points}
          />
        </Source>
        <Source id={HOVER_ID} type="geojson" data={hoverData}>
          <Layer id={HOVER_ID} type="circle" paint={hovered} beforeId={before.points} />
        </Source>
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
                {top.alte_denumiri.length > 0 && (
                  <div className="text-[11px] text-slate-400">{formatOtherNames(top.alte_denumiri)}</div>
                )}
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

      {/* Legend: the heat's scale while there is heat, and the points' classes. It stands
          clear of the map's credits below it. */}
      <div
        className={`absolute bottom-9 right-4 z-20 hidden sm:tall:flex items-center gap-4 px-3 py-2 backdrop-blur-md rounded-xl border shadow-lg text-[11px] pointer-events-auto ${
          isDark ? 'bg-slate-900/90 border-slate-800 text-slate-300' : 'bg-white/90 border-slate-200/80 text-slate-600'
        }`}
      >
        {showHeatmap && shownView.zoom < HEAT_MAX_ZOOM && (
          <div className="flex items-center gap-1.5">
            <span className={`font-semibold mr-0.5 ${isDark ? 'text-slate-200' : 'text-slate-700'}`}>Densitate:</span>
            <span>mică</span>
            <span className="h-2 w-16 rounded-full" style={{ background: heatGradient(mapTheme, heatPartAt(shownView.zoom, sparse)) }} />
            <span>mare</span>
          </div>
        )}
        <div className="flex items-center gap-2.5">
          <span className={`font-semibold ${isDark ? 'text-slate-200' : 'text-slate-700'}`}>Firme / punct:</span>
          {DENSITY_CLASSES.map(({ from, label }) => (
            <div key={label} className="flex items-center gap-1.5">
              <span
                className="rounded-full inline-block"
                style={{ width: 2 * legendRadius(from), height: 2 * legendRadius(from), background: pointColor(mapTheme, from) }}
              />
              <span>{label}</span>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
};
