import React from 'react';
import { Landmark } from 'lucide-react';
import type { FilterState } from '../../lib/types';
import { Field, FilterHeading, OptionButton } from './fields';

// The legal form buttons, each for the register's codes (forma_juridica) it stands for. SRLs
// are 99% of the companies: the map has the companies that file a balance sheet, which sole
// traders and family businesses (PFA, II, IF) do not. "Altele" lists the remaining codes of
// the data, 2021-2025; a code a later register brings matches no button.
const LEGAL_FORM_GROUPS = [
  { label: 'SRL', forms: ['SRL'] },
  { label: 'SA', forms: ['SA'] },
  { label: 'Cooperative', forms: ['CA', 'SC', 'SCE', 'OCR', 'OCM', 'OCC', 'OC2'] },
  { label: 'Altele', forms: ['SNC', 'SCS', 'RA', 'INCD', 'GIE', 'GEIE', 'SE', 'AF', 'ALT', 'PFA', 'PF', 'II', 'IF', 'N/A', ''] },
];

type LegalFormGroup = (typeof LEGAL_FORM_GROUPS)[number];

interface FilterLegalProps {
  filters: FilterState;
  onChange: (patch: Partial<FilterState>) => void;
}

/** The legal form, and ANAF's VAT, activity and ownership flags. */
export const FilterLegal: React.FC<FilterLegalProps> = ({ filters, onChange }) => {
  const { legalForms, vatOnly, nonVatOnly, activeOnly, foreignCapital } = filters;

  // No group chosen means all of them.
  const isChosen = (group: LegalFormGroup) => group.forms.every((form) => legalForms.includes(form));
  const toggleGroup = (group: LegalFormGroup) => {
    const chosen = LEGAL_FORM_GROUPS.filter((g) => (g === group ? !isChosen(g) : isChosen(g)));
    onChange({ legalForms: chosen.flatMap((g) => g.forms) });
  };

  return (
    <div className="space-y-4">
      <FilterHeading icon={Landmark}>Formă Juridică & Statut</FilterHeading>

      <Field label="Formă Juridică">
        {/* One line: each button as wide as its label, and the rest of the line shared. */}
        <div className="flex gap-1">
          {LEGAL_FORM_GROUPS.map((group) => (
            <OptionButton key={group.label} className="flex-auto" selected={isChosen(group)} onClick={() => toggleGroup(group)}>
              {group.label}
            </OptionButton>
          ))}
        </div>
      </Field>

      {/* VAT payers or not: at most one of them is on. */}
      <Field label="TVA (ANAF)">
        <div className="grid grid-cols-2 gap-1">
          <OptionButton selected={vatOnly} onClick={() => onChange({ vatOnly: !vatOnly, nonVatOnly: false })}>
            Plătitori de TVA
          </OptionButton>
          <OptionButton selected={nonVatOnly} onClick={() => onChange({ nonVatOnly: !nonVatOnly, vatOnly: false })}>
            Neplătitori de TVA
          </OptionButton>
        </div>
      </Field>

      <Field label="Stare & Capital">
        <div className="grid grid-cols-2 gap-1">
          <OptionButton selected={activeOnly} onClick={() => onChange({ activeOnly: !activeOnly })}>
            Doar firme active
          </OptionButton>
          <OptionButton selected={foreignCapital} onClick={() => onChange({ foreignCapital: !foreignCapital })}>
            Capital străin
          </OptionButton>
        </div>
      </Field>
    </div>
  );
};
