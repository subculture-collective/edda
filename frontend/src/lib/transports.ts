import type { LoadSelection, SheetTransports, SheetVessel } from '../api/types';

export const isLoadAction = (kind: string) => kind === 'animal-load' || kind === 'vehicle-hitch';

/** The saved arrangement an edit starts from, without records no longer listed. */
export function currentLoad(transports: SheetTransports | undefined, id: string): LoadSelection {
  const carrier = [...transports?.animals ?? [], ...transports?.vehicles ?? []].find(entry => entry.id === id);
  const owned = new Set(transports?.gear.map(item => item.item_id));
  const animals = new Set(transports?.animals.map(animal => animal.id));
  return {
    items: carrier?.cargo.map(entry => entry.item_id).filter(item => owned.has(item)) ?? [],
    animals: carrier?.animals.filter(animal => animals.has(animal)) ?? [],
  };
}

const berths = {
  unknown: 'berth unknown',
  'at-sea': 'at sea',
  berthed: 'berthed',
  'berthed-abundant': 'berthed with abundant supplies and labor',
};

export function vesselStatus(vessel: SheetVessel): string {
  const threshold = vessel.damage_threshold ? `damage threshold ${vessel.damage_threshold}` : 'no damage threshold';
  return `${vessel.hit_points}/${vessel.hit_points_maximum} HP · ${threshold} · ${berths[vessel.berth]}`;
}
