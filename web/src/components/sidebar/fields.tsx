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
