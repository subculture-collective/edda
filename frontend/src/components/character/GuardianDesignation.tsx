import type { ActionPreview } from '../../api/types';

// Zero or more of the offered creatures may be left unaffected, only at the
// cast. A choice the server refuses stays listed, disabled, with its reason.
export function GuardianDesignation({ targets, selected, disabled, onChange }: {
  readonly targets: ActionPreview['targets'];
  readonly selected: readonly string[];
  readonly disabled: boolean;
  readonly onChange: (selected: string[]) => void;
}) {
  return <fieldset className="space-y-1">
    <legend>Creatures Spirit Guardians leaves unaffected (optional; cannot change later)</legend>
    {targets.map(option => {
      const checked = selected.includes(option.id);
      return <label key={option.id} className="flex min-h-11 items-center gap-3">
        <input type="checkbox" className="size-5 shrink-0" checked={checked} disabled={disabled || !!option.unavailable_reason} onChange={() => onChange(checked ? selected.filter(id => id !== option.id) : [...selected, option.id])} />
        <span className="min-w-0 wrap-break-word">{option.label}{option.distance_feet !== undefined && ` · ${option.distance_feet} ft`}{option.unavailable_reason && ` · ${option.unavailable_reason}`}</span>
      </label>;
    })}
  </fieldset>;
}
