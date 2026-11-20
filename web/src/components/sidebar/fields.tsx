import React from 'react';
import type { LucideIcon } from 'lucide-react';

// The look of the sidebar's selects and text inputs.
export const CONTROL_CLASS =
  'w-full px-3 py-2 bg-slate-50 border border-slate-200 rounded-lg text-sm text-slate-800 placeholder-slate-400 focus:outline-none focus:ring-2 focus:ring-brand-500';

// Selects draw their own chevron (select-chevron in index.css), inset from the right edge
// like the text, instead of the browser's arrow at the very edge.
export const SELECT_CLASS = `${CONTROL_CLASS} appearance-none pr-9 cursor-pointer select-chevron`;

/** The title of a group of filters. */
export const FilterHeading: React.FC<{ icon: LucideIcon; children: React.ReactNode }> = ({ icon: Icon, children }) => (
  <div className="flex items-center gap-2 text-xs font-bold uppercase tracking-wider text-slate-500">
    <Icon className="w-3.5 h-3.5 text-slate-400" />
    {children}
  </div>
);

/** A filter control with its label above it. */
export const Field: React.FC<{ label: string; className?: string; children: React.ReactNode }> = ({
  label,
  className,
  children,
}) => (
  <div className={className}>
    <label className="block text-xs font-medium text-slate-600 mb-1">{label}</label>
    {children}
  </div>
);

/** One of a set of choices, such as an employee range. */
export const OptionButton: React.FC<{
  selected: boolean;
  onClick: () => void;
  className?: string;
  children: React.ReactNode;
}> = ({ selected, onClick, className = '', children }) => (
  <button
    onClick={onClick}
    className={`${className} p-1.5 text-[11px] font-medium rounded-md border text-center transition-all ${
      selected ? 'bg-brand-50 border-brand-300 text-brand-700 font-bold' : 'bg-white border-slate-200 text-slate-600 hover:bg-slate-50'
    }`}
  >
    {children}
  </button>
);

// The track of Slider and RangeSlider, filled between the fractions from and to (0 to 1). It
// is inset by half a handle, as the browser draws the handles' centres.
const SliderTrack: React.FC<{ from: number; to: number }> = ({ from, to }) => (
  <div className="absolute inset-x-2 top-1/2 -translate-y-1/2 h-1.5 rounded-full bg-slate-200">
    <div className="absolute h-full rounded-full bg-brand-600" style={{ left: `${100 * from}%`, right: `${100 - 100 * to}%` }} />
  </div>
);

/** A slider with one handle, from 0 to max in steps of step, filled up to the handle. */
export const Slider: React.FC<{
  max: number;
  step: number;
  value: number;
  onChange: (value: number) => void;
  label: string;
}> = ({ max, step, value, onChange, label }) => (
  <div className="relative h-5">
    <SliderTrack from={0} to={value / max} />
    <input
      type="range"
      aria-label={label}
      min={0}
      max={max}
      step={step}
      value={value}
      onChange={(e) => onChange(Number(e.target.value))}
      // Alone on its track, it answers the pointer on all of it, not only on its handle.
      className="range-handle pointer-events-auto cursor-pointer"
    />
  </div>
);

/** The marks under a slider, each at its fraction (0 to 1) of the track. */
export const SliderMarks: React.FC<{ marks: { at: number; label: string }[] }> = ({ marks }) => (
  <div className="relative h-3 mx-2 mt-0.5 text-[10px] text-slate-400 whitespace-nowrap">
    {marks.map((mark) => (
      <span
        key={mark.label}
        className="absolute -translate-x-1/2 first:translate-x-0 last:-translate-x-full"
        style={{ left: `${100 * mark.at}%` }}
      >
        {mark.label}
      </span>
    ))}
  </div>
);

/**
 * A slider with two handles that pick a window of positions 0 to last, both ends included:
 * the handles can meet. The look of its handles is .range-handle in index.css.
 */
export const RangeSlider: React.FC<{
  last: number;
  low: number;
  high: number;
  onChange: (low: number, high: number) => void;
  label: string;
}> = ({ last, low, high, onChange, label }) => (
  <div className="relative h-5">
    <SliderTrack from={low / last} to={high / last} />
    <input
      type="range"
      aria-label={`${label}: minim`}
      min={0}
      max={last}
      value={low}
      onChange={(e) => onChange(Math.min(Number(e.target.value), high), high)}
      // Where the handles meet on the right half, the low one is on top, so it can be dragged
      // back left; elsewhere the high one is.
      className={`range-handle ${low > last / 2 ? 'z-10' : ''}`}
    />
    <input
      type="range"
      aria-label={`${label}: maxim`}
      min={0}
      max={last}
      value={high}
      onChange={(e) => onChange(low, Math.max(Number(e.target.value), low))}
      className="range-handle"
    />
  </div>
);
