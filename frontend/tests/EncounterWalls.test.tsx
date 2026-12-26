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

it('says who is up in the air and whose weapon lies on the ground', () => {
  const [pip, bram] = encounter.actors;
  render(<EncounterSummary encounter={{ ...encounter, actors: [{ ...pip, height_feet: 20 }, { ...bram, wrested: { label: 'Shortsword', feet: 30 } }] }} />);
  expect(screen.getByText('Pip: 20 feet up in the air')).toBeVisible();
  expect(screen.getByText('Bram: its Shortsword lies 30 feet beyond it')).toBeVisible();
  expect(screen.queryByText(/Bram: .* up in the air/)).toBeNull();
});

it('says who is down in a fissure', () => {
  const [pip, bram] = encounter.actors;
  render(<EncounterSummary encounter={{ ...encounter, actors: [pip, { ...bram, depth_feet: 40 }] }} />);
  expect(screen.getByText('Bram: 40 feet down in a fissure')).toBeVisible();
  expect(screen.queryByText(/Pip: .* fissure/)).toBeNull();
});

it('leaves out the conditions an Antimagic Field suppresses', () => {
  const [pip, bram] = encounter.actors;
  const instances = [{ id: '1', condition: 'blinded', quelled: true }, { id: '2', condition: 'prone' }];
  render(<EncounterSummary encounter={{ ...encounter, actors: [{ ...pip, quelled: true }, { ...bram, quelled: true, instances }] }} />);
  expect(screen.getByText('Inside the Antimagic Field: Pip, Bram')).toBeVisible();
  expect(screen.getByText('Bram: Prone')).toBeVisible();
});
