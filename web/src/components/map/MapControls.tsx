import React from 'react';
import { Plus, Minus, RotateCcw, Flame, Menu } from 'lucide-react';

import type { MapTheme } from '../../lib/types';

// The basemaps, each with the colour of its button when selected.
const MAP_THEMES: { theme: MapTheme; label: string; title: string; selectedClass: string }[] = [
  { theme: 'voyager', label: 'Luminos', title: 'Hartă luminoasă colorată (străzi, orașe, relief)', selectedClass: 'bg-brand-600' },
  { theme: 'dark', label: 'Întunecat', title: 'Hartă întunecată contrast ridicat', selectedClass: 'bg-slate-900' },
];

const UNSELECTED_CLASS = 'text-slate-600 hover:text-slate-900 hover:bg-slate-100';
const PANEL_CLASS = 'bg-white/95 backdrop-blur-md rounded-xl shadow-lg border border-slate-200';
const VIEW_BUTTON_CLASS = 'flex-1 py-1.5 text-slate-700 hover:bg-slate-100 transition-colors flex items-center justify-center';

interface MapControlsProps {
  showHeatmap: boolean;
  onShowHeatmapChange: (show: boolean) => void;
  mapTheme: MapTheme;
  onMapThemeChange: (theme: MapTheme) => void;
  onZoomIn: () => void;
  onZoomOut: () => void;
  onResetView: () => void;
  onToggleSidebar: () => void;
  isSidebarOpen: boolean;
}

export const MapControls: React.FC<MapControlsProps> = ({
  showHeatmap,
  onShowHeatmapChange,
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
          className="fixed top-4 left-4 z-30 w-11 h-11 flex items-center justify-center bg-white/95 backdrop-blur-md rounded-xl shadow-lg border border-slate-200 text-slate-700 hover:text-slate-900 hover:bg-white transition-all"
        >
          <Menu className="w-5 h-5" />
        </button>
      )}

      {/* Floating Control Bar (Top Right; on phones under the search bar, which takes the top) */}
      <div className="fixed top-[68px] sm:top-4 right-4 z-30 flex flex-col gap-2">
        {/* Heatmap Toggle */}
        <button
          role="switch"
          aria-checked={showHeatmap}
          onClick={() => onShowHeatmapChange(!showHeatmap)}
          title="Arată densitatea firmelor ca heatmap (dispare treptat la zoom)"
          className={`${PANEL_CLASS} flex items-center justify-between gap-3 px-3 py-2 text-xs font-bold text-slate-700 hover:bg-white transition-colors`}
        >
          <span className="flex items-center gap-1.5">
            <Flame className={`w-3.5 h-3.5 ${showHeatmap ? 'text-orange-500' : 'text-slate-400'}`} />
            Heatmap
          </span>
          <span
            className={`relative inline-flex h-4 w-7 flex-shrink-0 rounded-full transition-colors ${
              showHeatmap ? 'bg-brand-600' : 'bg-slate-300'
            }`}
          >
            <span
              className={`absolute top-0.5 left-0.5 h-3 w-3 rounded-full bg-white shadow-sm transition-transform ${
                showHeatmap ? 'translate-x-3' : ''
              }`}
            />
          </span>
        </button>

        {/* Basemap Style Switcher */}
        <div className={`${PANEL_CLASS} flex p-1 text-[11px] font-semibold`}>
          {MAP_THEMES.map(({ theme, label, title, selectedClass }) => (
            <button
              key={theme}
              onClick={() => onMapThemeChange(theme)}
              title={title}
              className={`flex-1 px-3 sm:px-4 py-1.5 rounded-lg transition-all ${
                mapTheme === theme ? `${selectedClass} text-white shadow-xs` : UNSELECTED_CLASS
              }`}
            >
              {label}
            </button>
          ))}
        </div>

        {/* Zoom & Reset Controls: zoom out, reset, zoom in */}
        <div className={`${PANEL_CLASS} flex divide-x divide-slate-100 overflow-hidden`}>
          <button onClick={onZoomOut} title="Depărtează" className={VIEW_BUTTON_CLASS}>
            <Minus className="w-3.5 h-3.5" />
          </button>
          <button onClick={onResetView} title="Resetează la nivel național" className={VIEW_BUTTON_CLASS}>
            <RotateCcw className="w-3.5 h-3.5" />
          </button>
          <button onClick={onZoomIn} title="Apropie" className={VIEW_BUTTON_CLASS}>
            <Plus className="w-3.5 h-3.5" />
          </button>
        </div>
      </div>
    </>
  );
};
