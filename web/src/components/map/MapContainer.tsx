import React, { useMemo } from 'react';
import { Map as GlMap, useControl } from 'react-map-gl/maplibre';
import { MapLibreOverlay, type MapLibreOverlayProps } from '@deck.gl/maplibre';
import { ScatterplotLayer } from '@deck.gl/layers';
import { HeatmapLayer } from '@deck.gl/aggregation-layers';
import * as maplibregl from 'maplibre-gl';
import type { CompactCompanyPoint, MapViewState } from '../../lib/types';
import {
  getDensityColor,
  calculatePointRadius,
  calculateHeatmapOpacity,
  HEATMAP_COLOR_RANGE_LIGHT,
  HEATMAP_COLOR_RANGE_DARK,
  formatRON,
} from '../../lib/colors';

export type MapTheme = 'voyager' | 'positron' | 'dark';
export type LayerMode = 'hybrid' | 'points';

interface MapContainerProps {
  viewState: MapViewState;
  onViewStateChange: (vs: MapViewState) => void;
  points: CompactCompanyPoint[];
  activeCuis: Set<number> | null;
  layerMode: LayerMode;
  mapTheme?: MapTheme;
  onPointClick: (lat: number, lon: number, cui: number) => void;
}

const MAP_STYLES: Record<MapTheme, string> = {
  voyager: 'https://basemaps.cartocdn.com/gl/voyager-gl-style/style.json',
  positron: 'https://basemaps.cartocdn.com/gl/positron-gl-style/style.json',
  dark: 'https://basemaps.cartocdn.com/gl/dark-matter-gl-style/style.json',
};

function DeckGLOverlay(props: MapLibreOverlayProps) {
  const overlay = useControl<MapLibreOverlay>(() => new MapLibreOverlay(props));
  overlay.setProps(props);
  return null;
}

export const MapContainer: React.FC<MapContainerProps> = ({
  viewState,
  onViewStateChange,
  points,
  activeCuis,
  layerMode,
  mapTheme = 'voyager',
  onPointClick,
}) => {
  const currentStyle = MAP_STYLES[mapTheme] || MAP_STYLES.voyager;
  // Filter points if an active filter set is present
  const visiblePoints = useMemo(() => {
    if (!activeCuis) return points;
    return points.filter((p) => activeCuis.has(p.cui));
  }, [points, activeCuis]);

  // Precompute coordinate density (number of companies sharing exact location)
  const coordinateCounts = useMemo(() => {
    const counts = new Map<number, number>();
    for (let i = 0; i < visiblePoints.length; i++) {
      const p = visiblePoints[i];
      // Quantize to exact snapshot precision (6 decimal places) into a safe integer key
      const k = (Math.round(p.lon * 1000000) * 100000000) + Math.round(p.lat * 1000000);
      counts.set(k, (counts.get(k) || 0) + 1);
    }
    return counts;
  }, [visiblePoints]);

  // Deck.gl layers: Hybrid (Heatmap in background + Points in foreground) or Points only
  const layers = useMemo(() => {
    const deckLayers = [];

    // 1. Heatmap layer (active only in 'hybrid' mode when zoom is under 14.0)
    if (layerMode === 'hybrid') {
      const heatmapOpacity = calculateHeatmapOpacity(viewState.zoom);
      if (heatmapOpacity > 0.01) {
        deckLayers.push(
          new HeatmapLayer({
            id: 'business-heatmap',
            data: visiblePoints,
            getPosition: (d: CompactCompanyPoint) => [d.lon, d.lat],
            getWeight: 1, // Represents density of companies
            radiusPixels: 40, // Expanded radius to create broad, smooth heat zones
            intensity: 1.5,   // Higher intensity for vibrant coloration
            threshold: 0.03,  // Smooth edges with wider coverage
            colorRange: mapTheme === 'dark' ? HEATMAP_COLOR_RANGE_DARK : HEATMAP_COLOR_RANGE_LIGHT,
            opacity: heatmapOpacity,
          })
        );
      }
    }

    // 2. Scatterplot layer (always rendered on top, always pickable and clickable)
    deckLayers.push(
      new ScatterplotLayer({
        id: 'business-points',
        data: visiblePoints,
        getPosition: (d: CompactCompanyPoint) => [d.lon, d.lat],
        getFillColor: (d: CompactCompanyPoint) => {
          const k = (Math.round(d.lon * 1000000) * 100000000) + Math.round(d.lat * 1000000);
          const count = coordinateCounts.get(k) || 1;
          return getDensityColor(count, mapTheme);
        },
        updateTriggers: {
          getFillColor: [mapTheme, coordinateCounts],
        },
        getRadius: calculatePointRadius(viewState.zoom),
        radiusMinPixels: 1,
        radiusMaxPixels: 4,
        pickable: true,
        autoHighlight: true,
        highlightColor: mapTheme === 'dark' ? [255, 255, 255, 240] : [15, 23, 42, 220],
        onClick: (info) => {
          if (info.object) {
            const p = info.object as CompactCompanyPoint;
            onPointClick(p.lat, p.lon, p.cui);
          }
        },
      })
    );

    return deckLayers;
  }, [visiblePoints, layerMode, viewState.zoom, mapTheme, coordinateCounts, onPointClick]);

  return (
    <div className="relative w-full h-full">
      <GlMap
        mapLib={maplibregl}
        {...viewState}
        onMove={(evt) => onViewStateChange(evt.viewState)}
        mapStyle={currentStyle}
        style={{ width: '100%', height: '100%' }}
        attributionControl={false}
      >
        <DeckGLOverlay
          layers={layers}
          getCursor={({ isHovering }: any) => (isHovering ? 'pointer' : 'default')}
          getTooltip={({ object }: any) => {
            if (!object) return null;
            const p = object as CompactCompanyPoint;
            const k = (Math.round(p.lon * 1000000) * 100000000) + Math.round(p.lat * 1000000);
            const countAtCoord = coordinateCounts.get(k) || 1;
            return {
              html: `
                <div class="px-3 py-2 bg-slate-900/95 text-white rounded-lg shadow-xl text-xs space-y-1 font-sans border border-slate-700">
                  <div class="flex items-center gap-2">
                    <span class="px-1.5 py-0.5 text-[10px] font-bold rounded bg-slate-700">${p.formaJuridica}</span>
                    <span class="text-slate-400 font-mono">CUI: ${p.cui}</span>
                  </div>
                  ${countAtCoord > 1 ? `
                    <div class="flex items-center gap-1.5 text-blue-300 font-semibold bg-blue-950/70 px-2 py-0.5 rounded border border-blue-800/60">
                      <span>🏢</span>
                      <span>${countAtCoord} companii la această adresă</span>
                    </div>
                  ` : ''}
                  ${p.turnover > 0 ? `<div class="font-bold text-emerald-400">${formatRON(p.turnover)}</div>` : '<div class="text-slate-400">Fără bilanț depus</div>'}
                  ${p.employees > 0 ? `<div class="text-slate-300">${p.employees} angajați</div>` : ''}
                  <div class="text-[10px] text-slate-400 pt-0.5 border-t border-slate-800">Click pentru detalii complete</div>
                </div>
              `,
              style: {
                backgroundColor: 'transparent',
                padding: '0px',
                border: 'none',
              },
            };
          }}
        />
      </GlMap>

      {/* Density legend */}
      <div className="absolute bottom-6 right-4 z-20 hidden sm:flex items-center gap-3 px-3 py-1.5 bg-white/90 dark:bg-slate-900/90 backdrop-blur-md rounded-xl border border-slate-200/80 dark:border-slate-800 shadow-lg text-[11px] text-slate-600 dark:text-slate-300 pointer-events-auto">
          <span className="font-semibold text-slate-700 dark:text-slate-200">Firme / punct:</span>
          <div className="flex items-center gap-1.5">
            <span className={`w-2 h-2 rounded-full inline-block ${mapTheme === 'dark' ? 'bg-sky-400/60' : 'bg-blue-400/60'}`} />
            <span>1</span>
          </div>
          <div className="flex items-center gap-1.5">
            <span className={`w-2.5 h-2.5 rounded-full inline-block ${mapTheme === 'dark' ? 'bg-sky-400' : 'bg-blue-600'}`} />
            <span>2-4</span>
          </div>
          <div className="flex items-center gap-1.5">
            <span className={`w-3 h-3 rounded-full inline-block ${mapTheme === 'dark' ? 'bg-sky-300' : 'bg-blue-800'}`} />
            <span>5-9</span>
          </div>
          <div className="flex items-center gap-1.5">
            <span className={`w-3.5 h-3.5 rounded-full inline-block ${mapTheme === 'dark' ? 'bg-white' : 'bg-slate-900'}`} />
            <span>10+</span>
          </div>
        </div>
      </div>
  );
};
