import type { SheetCraftAssistant } from '../../api/types';

/** Helpers for a new project. The server decides how many it takes. */
export function CraftAssistantFields({ assistants, selected, disabled, onChange }: {
  readonly assistants: readonly SheetCraftAssistant[];
  readonly selected: readonly string[];
  readonly disabled: boolean;
  readonly onChange: (selected: string[]) => void;
}) {
  return <fieldset className="min-w-0 text-sm">
    <legend>Assistants (optional)</legend>
    {assistants.map(helper => <label key={helper.id} className="flex min-h-11 items-center gap-2 py-2">
      <input type="checkbox" checked={selected.includes(helper.id)} disabled={disabled} className="size-5 shrink-0"
        onChange={() => onChange(selected.includes(helper.id) ? selected.filter(id => id !== helper.id) : [...selected, helper.id])} />
      <span className="min-w-0 wrap-break-word">{helper.name}</span>
    </label>)}
  </fieldset>;
}

export function CraftDayField({ day, disabled, onChange }: { readonly day: string; readonly disabled: boolean; readonly onChange: (day: string) => void }) {
  return <label className="block text-sm">Campaign day worked (8 hours)
    <input type="text" inputMode="numeric" value={day} disabled={disabled} onChange={event => onChange(event.target.value)} className="block min-h-11 w-full bg-midnight p-2" />
  </label>;
}
