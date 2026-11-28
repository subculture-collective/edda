import { vesselStatus } from '../../lib/transports';
import type { SheetCarrier, SheetTransports } from '../../api/types';

export function TransportSection({ transports }: { readonly transports: SheetTransports }) {
  const { animals, vehicles, vessels } = transports;
  const nameOf = (id: string) => [...animals, ...vehicles].find(entry => entry.id === id)?.name ?? 'another carrier';
  const carrier = (entry: SheetCarrier) => <li key={entry.id}>
    <p>{entry.name} ({entry.row}){entry.capacity && ` · carrying capacity ${entry.capacity}`}{entry.weight && ` · weighs ${entry.weight}`}</p>
    {entry.hitched_to && <p>Hitched to {nameOf(entry.hitched_to)}.</p>}
    {!!entry.animals.length && <p>Team: {entry.animals.map(nameOf).join(', ')}.</p>}
    {entry.total && <p>{entry.weight ? 'Pulls' : 'Carries'} {entry.total} of {entry.limit}.</p>}
    {!!entry.cargo.length && <p className="text-pewter">{entry.cargo.map(item => `${item.quantity} × ${item.name} (${item.weight})`).join(', ')}</p>}
    {entry.out_of_date && <p role="alert" className="text-ruby">Out of date: {entry.out_of_date} Commit it again.</p>}
  </li>;
  return <section aria-label="Animals and vehicles" className="space-y-2 wrap-break-word">
    <h3 className="font-heading text-gold">Animals and vehicles</h3>
    {!!animals.length && <ul aria-label="Animals" className="space-y-2">{animals.map(carrier)}</ul>}
    {!!vehicles.length && <ul aria-label="Drawn vehicles" className="space-y-2">{vehicles.map(carrier)}</ul>}
    {!!vessels.length && <ul aria-label="Vessels" className="space-y-2">{vessels.map(vessel => <li key={vessel.id}>{vessel.name} ({vessel.row}{vessel.party && ', party'}) · {vesselStatus(vessel)}</li>)}</ul>}
    <p className="text-sm text-pewter">Load, hitch or repair from the action menu. None of these joins an encounter, and no one rides them yet.</p>
  </section>;
}
