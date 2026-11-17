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
export const OptionButton: React.FC<{ selected: boolean; onClick: () => void; children: React.ReactNode }> = ({
  selected,
  onClick,
  children,
}) => (
  <button
    onClick={onClick}
    className={`p-1.5 text-[11px] font-medium rounded-md border text-center transition-all ${
      selected ? 'bg-brand-50 border-brand-300 text-brand-700 font-bold' : 'bg-white border-slate-200 text-slate-600 hover:bg-slate-50'
    }`}
  >
    {children}
  </button>
);

/** A filter that is on or off; onClass colours it when on. */
export const ToggleButton: React.FC<{ on: boolean; onClass: string; onClick: () => void; children: React.ReactNode }> = ({
  on,
  onClass,
  onClick,
  children,
}) => (
  <button
    onClick={onClick}
    className={`flex-1 py-1.5 px-2.5 text-xs font-bold rounded-lg border transition-all ${
      on ? `${onClass} text-white shadow-sm` : 'bg-white text-slate-600 border-slate-200 hover:bg-slate-50'
    }`}
  >
    {children}
  </button>
);
