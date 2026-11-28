import type { ActionPreview } from '../../api/types';

// srd521.BlessMaxRecipients. The server revalidates every selection.
const maximum = 3;

// One cast takes one to three of the preview's offered creatures.
export function BlessRecipients({ targets, selected, disabled, onChange }: {
  readonly targets: ActionPreview['targets'];
  readonly selected: readonly string[];
  readonly disabled: boolean;
  readonly onChange: (selected: string[]) => void;
}) {
  return <fieldset className="space-y-1">
    <legend>Bless recipients (one to three)</legend>
    {targets.map(option => {
      const checked = selected.includes(option.id);
      return <label key={option.id} className="flex min-h-11 items-center gap-3">
        <input type="checkbox" className="size-5 shrink-0" checked={checked} disabled={disabled || (!checked && selected.length >= maximum)} onChange={() => onChange(checked ? selected.filter(id => id !== option.id) : [...selected, option.id])} />
        <span className="min-w-0 wrap-break-word">{option.label}{option.distance_feet !== undefined && ` · ${option.distance_feet} ft / reach ${option.reach_feet} ft`}</span>
      </label>;
    })}
  </fieldset>;
}
