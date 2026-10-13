import React from 'react';
import { Plus, Minus, RotateCcw, Flame, CircleDot, Menu } from 'lucide-react';

import type { MapTheme, LayerMode } from './MapContainer';

interface MapControlsProps {
  layerMode: LayerMode;
  onLayerModeChange: (mode: LayerMode) => void;
  mapTheme: MapTheme;
  onMapThemeChange: (theme: MapTheme) => void;
  onZoomIn: () => void;
  onZoomOut: () => void;
  onResetView: () => void;
  onToggleSidebar: () => void;
  isSidebarOpen: boolean;
}

export const MapControls: React.FC<MapControlsProps> = ({
  layerMode,
  onLayerModeChange,
  mapTheme,
  onMapThemeChange,
  onZoomIn,
  onZoomOut,
  onResetView,
  onToggleSidebar,
  isSidebarOpen,
}) => {
  return (
    <>
      {/* Toggle Sidebar Button (Top Left when closed) */}
      {!isSidebarOpen && (
        <button
          onClick={onToggleSidebar}
          title="Deschide panou filtre"
          className="fixed top-4 left-4 z-30 p-2.5 bg-white/95 backdrop-blur-md rounded-xl shadow-lg border border-slate-200 text-slate-700 hover:text-slate-900 hover:bg-white transition-all"
        >
          <Menu className="w-5 h-5" />
        </button>
      )}

      {/* Floating Control Bar (Top Right) */}
      <div className="fixed top-4 right-4 z-30 flex flex-col gap-2">
        {/* Layer Mode Switcher */}
        <div className="flex bg-white/95 backdrop-blur-md p-1 rounded-xl shadow-lg border border-slate-200">
          <button
            onClick={() => onLayerModeChange('hybrid')}
            title="Vizualizare hibridă: puncte cu heatmap adaptiv la nivelul de zoom"
            className={`flex items-center gap-1.5 px-3 py-1.5 text-xs font-bold rounded-lg transition-all ${
              layerMode === 'hybrid'
                ? 'bg-slate-900 text-white shadow-xs'
                : 'text-slate-600 hover:text-slate-900 hover:bg-slate-100'
            }`}
          >
            <Flame className="w-3.5 h-3.5 text-blue-400" />
            <span>Hibrid</span>
          </button>
          <button
            onClick={() => onLayerModeChange('points')}
            title="Vizualizare doar puncte individuale"
            className={`flex items-center gap-1.5 px-3 py-1.5 text-xs font-bold rounded-lg transition-all ${
              layerMode === 'points'
                ? 'bg-slate-900 text-white shadow-xs'
                : 'text-slate-600 hover:text-slate-900 hover:bg-slate-100'
            }`}
          >
            <CircleDot className="w-3.5 h-3.5" />
            <span>Puncte</span>
          </button>
        </div>

        {/* Basemap Style Switcher */}
        <div className="flex bg-white/95 backdrop-blur-md p-1 rounded-xl shadow-lg border border-slate-200 text-[11px] font-semibold">
          <button
            onClick={() => onMapThemeChange('voyager')}
            title="Hartă colorată detaliată (străzi, orașe, relief)"
            className={`px-2.5 py-1 rounded-lg transition-all ${
              mapTheme === 'voyager'
                ? 'bg-emerald-600 text-white shadow-xs'
                : 'text-slate-600 hover:text-slate-900 hover:bg-slate-100'
            }`}
          >
            Străzi
          </button>
          <button
            onClick={() => onMapThemeChange('positron')}
            title="Hartă luminoasă minimalistă"
            className={`px-2.5 py-1 rounded-lg transition-all ${
              mapTheme === 'positron'
                ? 'bg-slate-900 text-white shadow-xs'
                : 'text-slate-600 hover:text-slate-900 hover:bg-slate-100'
            }`}
          >
            Luminos
          </button>
          <button
            onClick={() => onMapThemeChange('dark')}
            title="Hartă întunecată contrast ridicat"
            className={`px-2.5 py-1 rounded-lg transition-all ${
              mapTheme === 'dark'
                ? 'bg-slate-900 text-white shadow-xs'
                : 'text-slate-600 hover:text-slate-900 hover:bg-slate-100'
            }`}
          >
            Întunecat
          </button>
        </div>

        {/* Zoom & Reset Controls */}
        <div className="flex flex-col bg-white/95 backdrop-blur-md rounded-xl shadow-lg border border-slate-200 divide-y divide-slate-100 overflow-hidden">
          <button
            onClick={onZoomIn}
            title="Apropie"
            className="p-2.5 text-slate-700 hover:bg-slate-100 transition-colors flex items-center justify-center"
          >
            <Plus className="w-4 h-4" />
          </button>
          <button
            onClick={onZoomOut}
            title="Depărtează"
            className="p-2.5 text-slate-700 hover:bg-slate-100 transition-colors flex items-center justify-center"
          >
            <Minus className="w-4 h-4" />
          </button>
          <button
            onClick={onResetView}
            title="Resetează la nivel național"
            className="p-2.5 text-slate-700 hover:bg-slate-100 transition-colors flex items-center justify-center"
          >
            <RotateCcw className="w-4 h-4" />
          </button>
        </div>
      </div>
    </>
  );
};
