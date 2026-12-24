import { render, screen } from '@testing-library/react';
import { expect, it } from 'vitest';
import type { Encounter } from '../src/api/types';
import { EncounterSummary } from '../src/components/combat/EncounterSummary';

const encounter = {
  id: 'e', status: 'active', round: 1, turn: 0, budget: { action: true, bonus_action: true, movement: 30 },
  actors: [{ id: 'me', name: 'Pip', player: true, initiative: 16, initiative_die: 14 }, { id: 'bram', name: 'Bram', player: false, initiative: 9, initiative_die: 8 }],
} as unknown as Encounter;

it('says whom each wall keeps apart', () => {
  render(<EncounterSummary encounter={{ ...encounter, walls: [
    { cast_id: '1', label: 'Forcecage', shut: ['bram'], around: true },
    { cast_id: '2', label: 'Wall of Ice', shut: ['bram'], hp: 7 },
    { cast_id: '3', label: 'Wall of Stone', shut: ['me'], open: true },
  ] }} />);
  expect(screen.getByText('Forcecage: inside it: Bram.')).toBeVisible();
  expect(screen.getByText('Wall of Ice: on its far side: Bram. The part that is being broken has 7 Hit Points left.')).toBeVisible();
  expect(screen.getByText('Wall of Stone: a part is broken, so creatures can go through.')).toBeVisible();
});
