import React, { useState, useEffect } from 'react';
import { 
  X, Building2, MapPin, Calendar, TrendingUp, Users, DollarSign, 
  FileText, ChevronLeft, ChevronRight, ChevronDown 
} from 'lucide-react';

import type { CompanyDetails } from '../../lib/types';
import { formatRON } from '../../lib/colors';

interface CompanyModalProps {
  companies: CompanyDetails[] | null;
  selectedCui?: number | null;
  onClose: () => void;
}

export const CompanyModal: React.FC<CompanyModalProps> = ({ 
  companies, 
  selectedCui, 
  onClose 
}) => {
  if (!companies || companies.length === 0) return null;

  const [currentIndex, setCurrentIndex] = useState<number>(0);
  const [showAllList, setShowAllList] = useState<boolean>(false);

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

  // Keyboard navigation: Left/Right arrows to flip companies, Escape to close
  useEffect(() => {
    if (!companies || companies.length === 0) return;

    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'ArrowRight') {
        setCurrentIndex((prev) => (prev < companies.length - 1 ? prev + 1 : 0));
      } else if (e.key === 'ArrowLeft') {
        setCurrentIndex((prev) => (prev > 0 ? prev - 1 : companies.length - 1));
      } else if (e.key === 'Escape') {
        onClose();
      }
    };

    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [companies, onClose]);

  const company = companies[currentIndex] || companies[0];
  const isIndependent = ['PFA', 'II', 'IF', 'PF'].includes(company.forma_juridica.toUpperCase());
  const hasMultiple = companies.length > 1;

  const handlePrev = (e: React.MouseEvent) => {
    e.stopPropagation();
    setCurrentIndex((prev) => (prev > 0 ? prev - 1 : companies.length - 1));
  };

  const handleNext = (e: React.MouseEvent) => {
    e.stopPropagation();
    setCurrentIndex((prev) => (prev < companies.length - 1 ? prev + 1 : 0));
  };

  return (
    <div 
      className="fixed inset-0 z-50 flex items-start justify-center pt-10 sm:pt-16 p-4 bg-slate-900/60 backdrop-blur-sm animate-in fade-in duration-150 overflow-y-auto"
      onClick={onClose}
    >
      <div 
        className="relative w-full max-w-lg bg-white rounded-2xl shadow-2xl border border-slate-100 overflow-hidden flex flex-col"
        onClick={(e) => e.stopPropagation()}
      >
        {/* Multi-company Location Switcher Bar */}
        {hasMultiple && (
          <div className="bg-slate-950 text-white px-4 sm:px-5 py-2.5 flex items-center justify-between border-b border-slate-800 text-xs select-none">
            <div className="flex items-center gap-2 min-w-0">
              <span className="flex h-2 w-2 relative flex-shrink-0">
                <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-blue-400 opacity-75"></span>
                <span className="relative inline-flex rounded-full h-2 w-2 bg-blue-500"></span>
              </span>
              <span className="font-semibold text-slate-200 truncate">
                {companies.length} companii la această adresă
              </span>
              <span className="text-slate-400 font-mono text-[11px] tabular-nums whitespace-nowrap">
                ({currentIndex + 1}/{companies.length})
              </span>
            </div>

            <div className="flex items-center gap-1.5 flex-shrink-0">
              <button
                onClick={handlePrev}
                className="w-8 h-7 flex items-center justify-center rounded-lg bg-slate-800 hover:bg-slate-700 active:bg-blue-600 active:scale-95 text-slate-200 hover:text-white transition-all cursor-pointer"
                title="Compania anterioară (Săgeată Stânga)"
              >
                <ChevronLeft className="w-4 h-4" />
              </button>
              <button
                onClick={handleNext}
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
        )}

        {/* Multi-company Collapsible List */}
        {hasMultiple && showAllList && (
          <div className="max-h-52 overflow-y-auto bg-slate-900 border-b border-slate-800 p-2 divide-y divide-slate-800/80 text-xs">
            {companies.map((c, idx) => (
              <button
                key={c.cui}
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

        {/* Header */}
        <div className="p-5 sm:p-6 bg-gradient-to-r from-slate-900 to-slate-800 text-white flex items-start justify-between min-h-[96px]">
          <div className="space-y-1.5 pr-6 flex-1 min-w-0">
            <div className="flex items-center gap-2">
              <span className={`px-2.5 py-0.5 text-xs font-bold rounded-full ${
                isIndependent ? 'bg-emerald-500/20 text-emerald-300 border border-emerald-500/30' : 'bg-blue-500/20 text-blue-300 border border-blue-500/30'
              }`}>
                {company.forma_juridica}
              </span>
              <span className="text-xs text-slate-400 font-mono">CUI: {company.cui}</span>
            </div>
            <h2 className="text-lg font-bold leading-snug tracking-tight text-white line-clamp-2" title={company.denumire}>
              {company.denumire}
            </h2>
          </div>
          <button
            onClick={onClose}
            className="p-1.5 text-slate-400 hover:text-white rounded-lg hover:bg-slate-700/50 transition-colors flex-shrink-0"
          >
            <X className="w-5 h-5" />
          </button>
        </div>

        {/* Content with fixed height to prevent vertical jitter */}
        <div className="p-6 space-y-4 h-[380px] sm:h-[400px] overflow-y-auto text-slate-700 text-sm overscroll-contain">
          {/* Address & Registration */}
          <div className="grid grid-cols-1 gap-3 p-3.5 bg-slate-50 rounded-xl border border-slate-100">
            <div className="flex items-start gap-2.5">
              <MapPin className="w-4 h-4 text-slate-400 mt-0.5 flex-shrink-0" />
              <div>
                <span className="text-xs text-slate-500 block font-medium">Adresă Sediu</span>
                <span className="font-medium text-slate-800">{company.adresa_completa || `${company.localitate}, Jud. ${company.judet}`}</span>
              </div>
            </div>

            <div className="flex items-center gap-6 pt-2 border-t border-slate-200/60">
              <div className="flex items-center gap-2">
                <Building2 className="w-4 h-4 text-slate-400" />
                <div>
                  <span className="text-xs text-slate-500 block font-medium">Nr. Înregistrare</span>
                  <span className="font-semibold text-slate-800">{company.nr_reg_com || 'N/A'}</span>
                </div>
              </div>
              {company.data_inmatriculare && (
                <div className="flex items-center gap-2">
                  <Calendar className="w-4 h-4 text-slate-400" />
                  <div>
                    <span className="text-xs text-slate-500 block font-medium">Dată Înființare</span>
                    <span className="font-semibold text-slate-800">
                      {new Date(company.data_inmatriculare).toLocaleDateString('ro-RO')}
                    </span>
                  </div>
                </div>
              )}
            </div>
          </div>

          {/* CAEN Activity */}
          {company.caen_code && (
            <div className="p-3.5 bg-slate-50 rounded-xl border border-slate-100 flex items-start gap-2.5">
              <FileText className="w-4 h-4 text-slate-400 mt-0.5 flex-shrink-0" />
              <div>
                <span className="text-xs text-slate-500 block font-medium">Domeniu de Activitate (CAEN {company.caen_code})</span>
                <span className="font-medium text-slate-800">{company.caen_name || 'Cod CAEN ' + company.caen_code}</span>
              </div>
            </div>
          )}

          {/* Financials Section */}
          <div>
            <div className="flex items-center justify-between mb-3">
              <span className="text-xs font-bold uppercase tracking-wider text-slate-500">
                Indicatori Financiari ({company.an_financiar || 2025})
              </span>
              {company.has_financials && (
                <span className="text-xs text-emerald-600 bg-emerald-50 px-2 py-0.5 rounded font-medium">
                  Bilanț ANAF Validat
                </span>
              )}
            </div>

            {company.has_financials ? (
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
              </div>
            ) : (
              <div className="p-4 bg-amber-50/80 rounded-xl border border-amber-200 text-amber-900 text-xs space-y-1">
                <span className="font-bold block">Fără Bilanț Anual Depus</span>
                <p className="text-amber-800 leading-relaxed">
                  {isIndependent 
                    ? 'Persoanele Fizice Autorizate (PFA, II, IF) organizează contabilitate în partidă simplă și depun Declarația Unică (Formular 212). Datele lor financiare sunt protejate prin secretul fiscal și nu sunt publicate de ANAF.'
                    : 'Această companie este înregistrată la ONRC, însă nu a înregistrat bilanț contabil la ANAF pentru anul fiscal raportat.'}
                </p>
              </div>
            )}
          </div>
        </div>

        {/* Footer */}
        <div className="px-6 py-3.5 bg-slate-50 border-t border-slate-100 flex items-center justify-between text-xs text-slate-500">
          <span>Surse: ONRC & ANAF (date deschise)</span>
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
