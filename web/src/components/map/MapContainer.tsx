import React, { useMemo } from 'react';
import DeckGL from '@deck.gl/react';
import { ScatterplotLayer } from '@deck.gl/layers';
import { HeatmapLayer } from '@deck.gl/aggregation-layers';
import { Map } from 'react-map-gl/maplibre';
import * as maplibregl from 'maplibre-gl';
import type { CompactCompanyPoint, MapViewState } from '../../lib/types';
import { getCompanyColor, formatRON } from '../../lib/colors';

interface MapContainerProps {
  viewState: MapViewState;
  onViewStateChange: (vs: MapViewState) => void;
  points: CompactCompanyPoint[];
  activeCuis: Set<number> | null;
  layerMode: 'points' | 'heatmap';
  onPointClick: (lat: number, lon: number, cui: number) => void;
}

const MAP_STYLE = 'https://basemaps.cartocdn.com/gl/positron-gl-style/style.json';

export const MapContainer: React.FC<MapContainerProps> = ({
  viewState,
  onViewStateChange,
  points,
  activeCuis,
  layerMode,
  onPointClick,
}) => {
  // Filter points if an active filter set is present
  const visiblePoints = useMemo(() => {
    if (!activeCuis) return points;
    return points.filter((p) => activeCuis.has(p.cui));
  }, [points, activeCuis]);

  // Deck.gl layers
  const layers = useMemo(() => {
    if (layerMode === 'heatmap') {
      return [
        new HeatmapLayer({
          id: 'business-heatmap',
          data: visiblePoints,
          getPosition: (d: CompactCompanyPoint) => [d.lon, d.lat],
          getWeight: (d: CompactCompanyPoint) => Math.max(1, Math.log10(Math.max(1, d.turnover))),
          radiusPixels: 40,
          intensity: 1.5,
          threshold: 0.05,
          colorRange: [
            [254, 240, 217],
            [253, 204, 138],
            [252, 141, 89],
            [227, 74, 51],
            [179, 0, 0],
          ],
        }),
      ];
    }

    return [
      new ScatterplotLayer({
        id: 'business-points',
        data: visiblePoints,
        getPosition: (d: CompactCompanyPoint) => [d.lon, d.lat],
        getFillColor: (d: CompactCompanyPoint) => getCompanyColor(d.formaJuridica),
        getRadius: () => {
          // Dynamic scale: larger points at higher zooms or higher revenue
          if (viewState.zoom > 13) return 18;
          if (viewState.zoom > 10) return 35;
          if (viewState.zoom > 7) return 120;
          return 350;
        },
        radiusMinPixels: 2,
        radiusMaxPixels: 14,
        pickable: true,
        onClick: (info) => {
          if (info.object) {
            const p = info.object as CompactCompanyPoint;
            onPointClick(p.lat, p.lon, p.cui);
          }
        },
      }),
    ];
  }, [visiblePoints, layerMode, viewState.zoom, onPointClick]);

  return (
    <div className="relative w-full h-full bg-slate-100">
      <DeckGL
        viewState={viewState}
        onViewStateChange={(e: any) => onViewStateChange(e.viewState)}
        controller={{ dragRotate: false }}
        layers={layers}
        getTooltip={({ object }: any) => {
          if (!object) return null;
          const p = object as CompactCompanyPoint;
          return {
            html: `
              <div class="px-3 py-2 bg-slate-900/95 text-white rounded-lg shadow-xl text-xs space-y-1 font-sans border border-slate-700">
                <div class="flex items-center gap-2">
                  <span class="px-1.5 py-0.5 text-[10px] font-bold rounded bg-slate-700">${p.formaJuridica}</span>
                  <span class="text-slate-400 font-mono">CUI: ${p.cui}</span>
                </div>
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
      >
        <Map
          mapLib={maplibregl}
          reuseMaps
          mapStyle={MAP_STYLE}
          attributionControl={false}
        />
      </DeckGL>
    </div>
  );
};
