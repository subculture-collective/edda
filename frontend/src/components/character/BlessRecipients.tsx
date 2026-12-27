import type { ActionPreview } from '../../api/types';

// srd521.BlessMaxRecipients. The server revalidates every selection.
const maximum = 3;

// One cast takes one to limit of the preview's offered creatures: Bless's
// three by default.
export function BlessRecipients({ targets, selected, disabled, onChange, limit = maximum, legend = 'Bless recipients (one to three)' }: {
  readonly limit?: number;
  readonly legend?: string;
  readonly targets: ActionPreview['targets'];
  readonly selected: readonly string[];
  readonly disabled: boolean;
  readonly onChange: (selected: string[]) => void;
}) {
  return <fieldset className="space-y-1">
    <legend>{legend}</legend>
    {targets.map(option => {
      const checked = selected.includes(option.id);
      return <label key={option.id} className="flex min-h-11 items-center gap-3">
        <input type="checkbox" className="size-5 shrink-0" checked={checked} disabled={disabled || !!option.unavailable_reason || (!checked && selected.length >= limit)} onChange={() => onChange(checked ? selected.filter(id => id !== option.id) : [...selected, option.id])} />
        <span className="min-w-0 wrap-break-word">{option.label}{option.distance_feet !== undefined && ` · ${option.distance_feet} ft${option.reach_feet === undefined ? '' : ` / reach ${option.reach_feet} ft`}`}{option.unavailable_reason && ` · ${option.unavailable_reason}`}</span>
      </label>;
    })}
  </fieldset>;
}
