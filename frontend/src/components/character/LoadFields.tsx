import type { LoadSelection, SheetTransports } from '../../api/types';

/** The whole load or hitch being previewed: choosing nothing unloads or unhitches. */
export function LoadFields({ kind, carrierId, transports, selection, disabled, onChange }: {
  readonly kind: 'animal-load' | 'vehicle-hitch';
  readonly carrierId: string;
  readonly transports: SheetTransports;
  readonly selection: LoadSelection;
  readonly disabled: boolean;
  readonly onChange: (selection: LoadSelection) => void;
}) {
  const carriers = [...transports.animals, ...transports.vehicles];
  const nameOf = (id: string) => carriers.find(entry => entry.id === id)?.name ?? 'another carrier';
  const toggle = (list: string[], id: string) => list.includes(id) ? list.filter(entry => entry !== id) : [...list, id];
  const box = (key: string, label: string, checked: boolean, blocked: string, change: () => void) => <label key={key} className="flex min-h-11 items-start gap-2 py-2">
    <input type="checkbox" checked={checked} disabled={disabled || (!!blocked && !checked)} onChange={change} className="mt-1 size-5 shrink-0" />
    <span className="min-w-0 wrap-break-word">{label}{blocked && <small className="block text-pewter">{blocked}</small>}</span>
  </label>;
  return <>
    {kind === 'vehicle-hitch' && <fieldset className="min-w-0 text-sm">
      <legend>Hitched team</legend>
      {transports.animals.map(animal => box(animal.id, `${animal.name} (${animal.row}) · carries up to ${animal.capacity}`, selection.animals.includes(animal.id),
        animal.hitched_to && animal.hitched_to !== carrierId ? `Hitched to ${nameOf(animal.hitched_to)}.` : animal.cargo.length ? 'Carries a pack load.' : '',
        () => onChange({ ...selection, animals: toggle(selection.animals, animal.id) })))}
    </fieldset>}
    <fieldset className="min-w-0 text-sm">
      <legend>{kind === 'vehicle-hitch' ? 'Cargo' : 'Pack load'}</legend>
      {transports.gear.map(item => box(item.item_id, `${item.quantity} × ${item.name}${item.weight ? ` · ${item.weight}` : ''}`, selection.items.includes(item.item_id),
        item.unavailable ?? (item.loaded_on && item.loaded_on !== carrierId ? `Loaded on ${nameOf(item.loaded_on)}.` : ''),
        () => onChange({ ...selection, items: toggle(selection.items, item.item_id) })))}
    </fieldset>
    <p className="text-sm text-pewter">Check everything that should be loaded, then preview. Unchecking everything unloads or unhitches.</p>
  </>;
}
