import { render, screen } from '@testing-library/react';
import { expect, it } from 'vitest';
import type { FallReceipt as Fall, SaveDamageReceipt as Save } from '../src/api/types';
import { FallReceipt } from '../src/components/character/FallReceipt';
import { SaveDamageReceipt } from '../src/components/character/SaveDamageReceipt';

const fall: Fall = { rules_version: 'srd-5.2.1', height_feet: 40, landing: 'solid', dice_count: 4, dice: [], rolled: 0, halved: false, damage: 0, damage_type: 'bludgeoning', hp_before: 9, hp_after: 9, prone_before: false, prone_after: false, source_ids: [] };

it.each([['Ring of Feather Falling', { ring: 'Ring of Feather Falling' }], ['Feather Fall', { feather_fall: true }]])('shows a fall %s softened without dice', (name, soft) => {
  render(<FallReceipt receipt={{ ...fall, ...soft }} />);
  expect(screen.getByText(`${name}: down 60 feet each round and landed without damage.`)).toBeInTheDocument();
  expect(screen.queryByText(/4d6/)).not.toBeInTheDocument();
});

it('shows the charge a Ring of Evasion spent on a failed save', () => {
  const receipt: Save = { rules_version: 'srd-5.2.1', ability: 'dexterity', dc: 15, outcome: 'success', damage_type: 'fire', die_sides: 6, dice: [6, 3], rolled: 9, evasion: false, save_damage: 4, damage: 4, hp_before: 20, hp_after: 16, ring: { item: 'Ring of Evasion', charge: { conserved: false }, before: 3, after: 2 }, source_ids: [] };
  render(<SaveDamageReceipt receipt={receipt} />);
  expect(screen.getByText('Reaction: the Ring of Evasion turned the failed save into a success. Charges 3 → 2.')).toBeInTheDocument();
});

it('shows the d20 Heroic Inspiration rerolled on a failed save', () => {
  const check = { total: 17, outcome: 'success', dice: [], source_ids: [] } as unknown as NonNullable<Save['check']>;
  const receipt: Save = { rules_version: 'srd-5.2.1', ability: 'dexterity', dc: 15, outcome: 'success', damage_type: 'fire', die_sides: 6, dice: [6, 3], rolled: 9, evasion: false, save_damage: 4, damage: 4, hp_before: 20, hp_after: 16, heroic: { original: { ...check, total: 5 }, new_d20: 14 }, source_ids: [] };
  render(<SaveDamageReceipt receipt={receipt} />);
  expect(screen.getByText('Heroic Inspiration: the d20 of the failed save (total 5) was rerolled as 14; the total above stands.')).toBeInTheDocument();
});
