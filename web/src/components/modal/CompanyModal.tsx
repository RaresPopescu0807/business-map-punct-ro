import React, { useState, useEffect, useRef } from 'react';
import {
  X, Building2, MapPin, Calendar, TrendingUp, Users, DollarSign,
  FileText, ChevronLeft, ChevronRight, ChevronDown, Landmark, ShieldCheck, Scale, type LucideIcon
} from 'lucide-react';

import { ANAF_FLAGS, type CompanyDetails } from '../../lib/types';
import { formatRON } from '../../lib/format';
import { CompanyHistory } from './CompanyHistory';

// Legal forms of self-employed people, whose badge has its own colour.
const INDEPENDENT_FORMS = ['PFA', 'II', 'IF', 'PF'];

// The badge of ANAF's status, the most serious first; null without ANAF.
function anafStatus(flags: number): { label: string; badge: string; dot: string } | null {
  if (!(flags & ANAF_FLAGS.found)) return null;
  const warning = { badge: 'bg-amber-500/20 text-amber-200 border-amber-500/30', dot: 'bg-amber-400' };
  if (flags & ANAF_FLAGS.struckOff) return { label: 'Radiată', badge: 'bg-rose-500/20 text-rose-200 border-rose-500/30', dot: 'bg-rose-400' };
  if (flags & ANAF_FLAGS.inactive) return { label: 'Inactiv fiscal', ...warning };
  if (flags & ANAF_FLAGS.suspended) return { label: 'Activitate suspendată', ...warning };
  if (flags & ANAF_FLAGS.windingUp) return { label: 'În dizolvare', ...warning };
  return { label: 'Activă', badge: 'bg-white/10 text-slate-200 border-white/15', dot: 'bg-emerald-400' };
}

// The index step places from index in a list of count, wrapping around at both ends.
function wrapIndex(index: number, step: number, count: number): number {
  return (index + step + count) % count;
}

interface CompanyModalProps {
  companies: CompanyDetails[] | null;
  selectedCui?: number | null;
  // The years the map shows, oldest first.
  years: number[];
  onClose: () => void;
}

export const CompanyModal: React.FC<CompanyModalProps> = ({
  companies,
  selectedCui,
  years,
  onClose
}) => {
  const [currentIndex, setCurrentIndex] = useState<number>(0);
  const [showAllList, setShowAllList] = useState<boolean>(false);
  const activeItemRef = useRef<HTMLButtonElement>(null);
  // Whether the press that ends in a click on the backdrop began there too: a drag that
  // selects the modal's text and ends outside it does not close it.
  const pressedOnBackdrop = useRef(false);

  useEffect(() => {
    if (companies && companies.length > 0) {
      if (selectedCui) {
        const idx = companies.findIndex((c) => c.cui === selectedCui);
        setCurrentIndex(idx >= 0 ? idx : 0);
      } else {
        setCurrentIndex(0);
      }
      setShowAllList(false);
    }
  }, [companies, selectedCui]);

  // Opening the company list brings the current company into view.
  useEffect(() => {
    if (showAllList) activeItemRef.current?.scrollIntoView({ block: 'nearest' });
  }, [showAllList]);

  // Keyboard navigation: Left/Right arrows to flip companies, Escape to close the list, then the modal
  useEffect(() => {
    if (!companies || companies.length === 0) return;

    const handleKeyDown = (e: KeyboardEvent) => {
      // Shift+arrows and the like move a text selection.
      if (e.shiftKey || e.ctrlKey || e.metaKey || e.altKey) return;
      if (e.key === 'ArrowRight') {
        setCurrentIndex((prev) => wrapIndex(prev, 1, companies.length));
      } else if (e.key === 'ArrowLeft') {
        setCurrentIndex((prev) => wrapIndex(prev, -1, companies.length));
      } else if (e.key === 'Escape') {
        if (showAllList) setShowAllList(false);
        else onClose();
      }
    };

    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [companies, onClose, showAllList]);

  if (!companies || companies.length === 0) return null;

  const company = companies[currentIndex] || companies[0];
  const isIndependent = INDEPENDENT_FORMS.includes(company.forma_juridica.toUpperCase());
  const status = anafStatus(company.anaf_flags);
  const hasMultiple = companies.length > 1;

  const step = (e: React.MouseEvent, delta: number) => {
    e.stopPropagation();
    setCurrentIndex((prev) => wrapIndex(prev, delta, companies.length));
  };

  // No backdrop blur: re-blurring the map's WebGL canvas on every repaint makes it flicker.
  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center p-2 sm:p-6 short:p-2 bg-slate-900/70 animate-in fade-in duration-150"
      onPointerDown={(e) => {
        pressedOnBackdrop.current = e.target === e.currentTarget;
      }}
      onClick={(e) => {
        if (e.target === e.currentTarget && pressedOnBackdrop.current) onClose();
      }}
    >
      {/* On short screens (a phone sideways) all of it scrolls, not only the details */}
      <div className="relative w-full max-w-2xl max-h-full bg-white rounded-2xl shadow-2xl border border-slate-100 overflow-hidden short:overflow-y-auto overscroll-contain flex flex-col select-text">
        {/* Click-away layer while the company list is open: dims the details and closes the list */}
        {showAllList && (
          <div
            className="absolute inset-0 z-10 bg-slate-950/40"
            onClick={() => setShowAllList(false)}
          />
        )}

        {/* Multi-company Location Switcher Bar, with the company list dropping down over the details */}
        {hasMultiple && (
          <div className="relative z-20 flex-shrink-0">
            <div className="bg-slate-950 text-white px-4 sm:px-5 py-2.5 flex items-center justify-between gap-2 border-b border-slate-800 text-xs">
              <div className="flex items-center gap-2 min-w-0">
                <span className="flex h-2 w-2 relative flex-shrink-0">
                  <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-blue-400 opacity-75"></span>
                  <span className="relative inline-flex rounded-full h-2 w-2 bg-blue-500"></span>
                </span>
                <span className="font-semibold text-slate-200 truncate">
                  {companies.length} companii<span className="hidden sm:inline"> la această adresă</span>
                </span>
                <span className="text-slate-400 font-mono text-[11px] tabular-nums whitespace-nowrap">
                  ({currentIndex + 1}/{companies.length})
                </span>
              </div>
  
              <div className="flex items-center gap-1.5 flex-shrink-0">
                <button
                  onClick={(e) => step(e, -1)}
                  className="w-8 h-7 flex items-center justify-center rounded-lg bg-slate-800 hover:bg-slate-700 active:bg-blue-600 active:scale-95 text-slate-200 hover:text-white transition-all cursor-pointer"
                  title="Compania anterioară (Săgeată Stânga)"
                >
                  <ChevronLeft className="w-4 h-4" />
                </button>
                <button
                  onClick={(e) => step(e, 1)}
                  className="w-8 h-7 flex items-center justify-center rounded-lg bg-slate-800 hover:bg-slate-700 active:bg-blue-600 active:scale-95 text-slate-200 hover:text-white transition-all cursor-pointer"
                  title="Compania următoare (Săgeată Dreapta)"
                >
                  <ChevronRight className="w-4 h-4" />
                </button>
                <button
                  onClick={() => setShowAllList(!showAllList)}
                  className={`ml-1 px-2.5 h-7 rounded-lg text-[11px] font-medium flex items-center gap-1 transition-colors cursor-pointer ${
                    showAllList ? 'bg-blue-600 text-white' : 'bg-slate-800 hover:bg-slate-700 text-slate-300'
                  }`}
                >
                  <span>Toate</span>
                  <ChevronDown className={`w-3.5 h-3.5 transform transition-transform ${showAllList ? 'rotate-180' : ''}`} />
                </button>
              </div>
            </div>
            {/* Company list: overlays the details instead of pushing them down */}
            {showAllList && (
              <div className="absolute top-full left-0 right-0 max-h-[min(20rem,60vh)] overflow-y-auto overscroll-contain bg-slate-900 border-b border-slate-800 shadow-2xl p-2 divide-y divide-slate-800/80 text-xs">
                {companies.map((c, idx) => (
                  <button
                    key={c.cui}
                    ref={idx === currentIndex ? activeItemRef : undefined}
                    onClick={() => {
                      setCurrentIndex(idx);
                      setShowAllList(false);
                    }}
                    className={`w-full text-left p-2 rounded-lg flex items-center justify-between hover:bg-slate-800/80 transition-colors ${
                      idx === currentIndex ? 'bg-blue-600/25 text-white border border-blue-500/40' : 'text-slate-300'
                    }`}
                  >
                    <div className="truncate pr-3">
                      <span className="font-semibold block truncate text-slate-100">{c.denumire}</span>
                      <span className="text-[10px] text-slate-400">CUI: {c.cui} · {c.forma_juridica}</span>
                    </div>
                    <div className="text-right flex-shrink-0">
                      <span className="font-mono text-emerald-400 font-semibold block text-[11px]">
                        {c.cifra_afaceri > 0 ? formatRON(c.cifra_afaceri) : '0 RON'}
                      </span>
                      <span className="text-[10px] text-slate-400">{c.numar_salariati} salariați</span>
                    </div>
                  </button>
                ))}
              </div>
            )}
          </div>
        )}

        {/* Header */}
        <div className="flex-shrink-0 p-4 sm:p-6 short:p-4 bg-gradient-to-r from-slate-900 to-slate-800 text-white flex items-start justify-between min-h-[96px] short:min-h-0">
          <div className="space-y-1.5 pr-3 sm:pr-6 flex-1 min-w-0">
            <div className="flex flex-wrap items-center gap-x-2 gap-y-1.5">
              <span className={`px-2.5 py-0.5 text-xs font-bold rounded-full ${
                isIndependent ? 'bg-emerald-500/20 text-emerald-300 border border-emerald-500/30' : 'bg-blue-500/20 text-blue-300 border border-blue-500/30'
              }`}>
                {company.forma_juridica}
              </span>
              {status && (
                <span className={`inline-flex items-center gap-1.5 px-2.5 py-0.5 text-xs font-semibold rounded-full border ${status.badge}`}>
                  <span className={`w-1.5 h-1.5 rounded-full ${status.dot}`} />
                  {status.label}
                </span>
              )}
              <span className="text-xs text-slate-400 font-mono">CUI: {company.cui}</span>
            </div>
            <h2 className="text-lg font-bold leading-snug tracking-tight text-white line-clamp-2" title={company.denumire}>
              {company.denumire}
            </h2>
          </div>
          <button
            onClick={onClose}
            title="Închide"
            className="-mt-1 -mr-1 p-2 text-slate-400 hover:text-white rounded-lg hover:bg-slate-700/50 transition-colors flex-shrink-0"
          >
            <X className="w-5 h-5" />
          </button>
        </div>

        {/* Content with fixed height to prevent vertical jitter; shrinks (and scrolls) on short screens */}
        <div className="p-4 sm:p-6 space-y-4 h-[460px] min-h-0 overflow-y-auto short:h-auto short:flex-none short:overflow-visible text-slate-700 text-sm overscroll-contain">
          {/* Address & Registration */}
          <div className="grid grid-cols-1 gap-3 p-3.5 bg-slate-50 rounded-xl border border-slate-100">
            {/* Today's seat, also in a past year, when the company may have been elsewhere */}
            <Detail icon={MapPin} label="Adresă Sediu (actuală)">
              <span className="font-medium text-slate-800">{company.adresa_completa || `${company.localitate}, Jud. ${company.judet}`}</span>
            </Detail>

            {company.domiciliu_fiscal && (
              <Detail icon={Landmark} label="Domiciliu Fiscal">
                <span className="font-medium text-slate-800">{company.domiciliu_fiscal}</span>
                {(company.anaf_flags & ANAF_FLAGS.placedAtFiscalDomicile) !== 0 && (
                  <span className="mt-1 flex items-center gap-1 text-[11px] font-medium text-brand-700">
                    <MapPin className="w-3 h-3" />
                    Poziționată pe hartă după domiciliul fiscal
                  </span>
                )}
              </Detail>
            )}

            <div className="grid grid-cols-2 gap-4 pt-3 border-t border-slate-200/60">
              <Detail icon={Building2} label="Nr. Înregistrare">
                <span className="font-semibold text-slate-800">{company.nr_reg_com || 'N/A'}</span>
              </Detail>
              {company.data_inmatriculare && (
                <Detail icon={Calendar} label="Dată Înființare">
                  <span className="font-semibold text-slate-800">
                    {new Date(company.data_inmatriculare).toLocaleDateString('ro-RO')}
                  </span>
                </Detail>
              )}
            </div>
          </div>

          {status && <TaxpayerStatus company={company} />}

          {/* CAEN Activity */}
          {company.caen_code && (
            <Detail icon={FileText} label={`Domeniu de Activitate (CAEN ${company.caen_code})`} className={CARD_CLASS}>
              <CaenNames company={company} />
            </Detail>
          )}

          {/* Financials Section */}
          <div>
            <div className="flex items-center justify-between gap-2 mb-3">
              <span className="text-xs font-bold uppercase tracking-wider text-slate-500">
                Indicatori Financiari ({company.an_financiar || 2025})
              </span>
              <span className="text-xs text-emerald-600 bg-emerald-50 px-2 py-0.5 rounded font-medium whitespace-nowrap">
                Bilanț ANAF Validat
              </span>
            </div>

            <Financials company={company} />
          </div>

          <CompanyHistory cui={company.cui} shownYear={company.an_financiar} years={years} />
        </div>

        {/* Footer */}
        <div className="flex-shrink-0 px-4 sm:px-6 py-3 sm:py-3.5 short:py-2 bg-slate-50 border-t border-slate-100 flex items-center justify-between text-xs text-slate-500">
          <span>Surse: ONRC & ANAF (date publice)</span>
          <button
            onClick={onClose}
            className="px-3.5 py-1.5 bg-slate-900 text-white rounded-lg font-medium hover:bg-slate-800 transition-colors"
          >
            Închide
          </button>
        </div>
      </div>
    </div>
  );
};

const TaxpayerStatus: React.FC<{ company: CompanyDetails }> = ({ company }) => {
  const flags = company.anaf_flags;
  const labels = [
    { text: flags & ANAF_FLAGS.vat ? 'Plătitor TVA' : 'Neplătitor TVA', highlight: (flags & ANAF_FLAGS.vat) !== 0 },
    ...(flags & ANAF_FLAGS.eFactura ? [{ text: 'RO e-Factura', highlight: false }] : []),
    ...(flags & ANAF_FLAGS.vatOnCollection ? [{ text: 'TVA la încasare', highlight: false }] : []),
    ...(flags & ANAF_FLAGS.foreignCapital ? [{ text: 'Capital străin', highlight: false }] : []),
    ...(flags & ANAF_FLAGS.stateCapital ? [{ text: 'Capital de stat', highlight: false }] : []),
  ];
  const checkedOn = company.anaf_verificat_la && ` la ${new Date(company.anaf_verificat_la).toLocaleDateString('ro-RO')}`;
  return (
    <Detail icon={ShieldCheck} label={`Stare Fiscală ANAF${checkedOn}`} className={CARD_CLASS}>
      <div className="mt-1.5 flex flex-wrap gap-1.5">
        {labels.map((label) => (
          <span
            key={label.text}
            className={`px-2 py-0.5 text-[11px] font-semibold rounded-md border ${
              label.highlight ? 'bg-brand-50 text-brand-700 border-brand-200' : 'bg-white text-slate-600 border-slate-200'
            }`}
          >
            {label.text}
          </span>
        ))}
      </div>
    </Detail>
  );
};

const CARD_CLASS = 'p-3.5 bg-slate-50 rounded-xl border border-slate-100';

// An icon, a small label, and what it labels.
const Detail: React.FC<{ icon: LucideIcon; label: string; className?: string; children: React.ReactNode }> = ({
  icon: Icon,
  label,
  className = '',
  children,
}) => (
  <div className={`flex items-start gap-2.5 ${className}`}>
    <Icon className="w-4 h-4 text-slate-400 mt-0.5 flex-shrink-0" />
    <div>
      <span className="text-xs text-slate-500 block font-medium">{label}</span>
      {children}
    </div>
  </div>
);

// A code both CAEN revisions name differently shows both names.
const CaenNames: React.FC<{ company: CompanyDetails }> = ({ company }) => {
  const { caen_name_rev3: rev3Name, caen_name_rev2: rev2Name } = company;
  if (!rev3Name || !rev2Name || rev3Name === rev2Name) {
    return <span className="font-medium text-slate-800">{rev3Name || rev2Name || 'Cod CAEN ' + company.caen_code}</span>;
  }
  return (
    <div className="space-y-1">
      {[
        { revision: 'Rev.3', name: rev3Name },
        { revision: 'Rev.2', name: rev2Name },
      ].map((line) => (
        <p key={line.revision} className="flex items-start gap-1.5 font-medium text-slate-800">
          <span className="flex-shrink-0 mt-[3px] px-1.5 text-[10px] font-semibold leading-4 rounded border bg-white text-slate-500 border-slate-200">
            {line.revision}
          </span>
          <span>{line.name}</span>
        </p>
      ))}
    </div>
  );
};

// The financial indicators of a company: every company on the map filed a statement.
const Financials: React.FC<{ company: CompanyDetails }> = ({ company }) => {
  return (
    <div className="grid grid-cols-2 gap-3">
      <div className="p-3 bg-blue-50/60 rounded-xl border border-blue-100">
        <div className="flex items-center gap-1.5 text-blue-700 text-xs font-semibold mb-1">
          <DollarSign className="w-3.5 h-3.5" />
          Cifră de Afaceri
        </div>
        <div className="text-base font-bold text-slate-900">{formatRON(company.cifra_afaceri)}</div>
      </div>

      <div className="p-3 bg-slate-50 rounded-xl border border-slate-200">
        <div className="flex items-center gap-1.5 text-slate-700 text-xs font-semibold mb-1">
          <Users className="w-3.5 h-3.5" />
          Număr Salariați
        </div>
        <div className="text-base font-bold text-slate-900">{company.numar_salariati}</div>
      </div>

      <div className={`p-3 rounded-xl border col-span-2 ${
        company.profit_net > 0
          ? 'bg-emerald-50/60 border-emerald-100'
          : company.pierdere_neta > 0
          ? 'bg-rose-50/60 border-rose-100'
          : 'bg-slate-50 border-slate-100'
      }`}>
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-1.5 text-xs font-semibold text-slate-600">
            <TrendingUp className="w-3.5 h-3.5" />
            Rezultat Financiar Net
          </div>
          {company.profit_net > 0 && (
            <span className="text-xs font-bold text-emerald-700 bg-emerald-100/80 px-2 py-0.5 rounded">
              Profit: +{formatRON(company.profit_net)}
            </span>
          )}
          {company.pierdere_neta > 0 && (
            <span className="text-xs font-bold text-rose-700 bg-rose-100/80 px-2 py-0.5 rounded">
              Pierdere: -{formatRON(company.pierdere_neta)}
            </span>
          )}
          {company.profit_net === 0 && company.pierdere_neta === 0 && (
            <span className="text-xs font-medium text-slate-500">0 RON / Echilibru</span>
          )}
        </div>
      </div>

      <div className="p-3 rounded-xl border col-span-2 bg-slate-50 border-slate-100">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-1.5 text-xs font-semibold text-slate-600">
            <Landmark className="w-3.5 h-3.5" />
            Datorii
          </div>
          <span className="text-xs font-bold text-slate-800">{formatRON(company.datorii)}</span>
        </div>
        {company.capitaluri_negative && (
          <span className="mt-1.5 inline-block text-[11px] font-semibold text-rose-700 bg-rose-100/80 px-2 py-0.5 rounded">
            Capitaluri proprii negative
          </span>
        )}
      </div>

      <BalanceSheet company={company} />
    </div>
  );
};

// The balance sheet of the company's latest statement, when the popup shows that year.
const BalanceSheet: React.FC<{ company: CompanyDetails }> = ({ company }) => {
  const lines = [
    { label: 'Active imobilizate', value: company.active_imobilizate },
    { label: 'Active circulante', value: company.active_circulante },
    { label: 'Capitaluri proprii', value: company.capitaluri_proprii },
    { label: 'Venituri totale', value: company.venituri_totale },
    { label: 'Cheltuieli totale', value: company.cheltuieli_totale },
  ];
  if (lines.every((line) => line.value == null)) return null;
  return (
    <div className="p-3 rounded-xl border col-span-2 bg-white border-slate-200">
      <div className="flex items-center gap-1.5 text-xs font-semibold text-slate-600 mb-1.5">
        <Scale className="w-3.5 h-3.5" />
        Bilanț
      </div>
      <dl className="space-y-1">
        {lines.map((line) => (
          <div key={line.label} className="flex justify-between text-xs">
            <dt className="text-slate-500">{line.label}</dt>
            <dd className={`font-semibold ${(line.value ?? 0) < 0 ? 'text-rose-700' : 'text-slate-800'}`}>
              {formatRON(line.value ?? 0)}
            </dd>
          </div>
        ))}
      </dl>
    </div>
  );
};
