import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, expect, it, vi } from 'vitest';
import { apiFetch } from '../src/api/client';
import type { CheckReceipt as Receipt, Encounter } from '../src/api/types';
import { CheckReceipt } from '../src/components/character/CheckReceipt';
import { CreatureBetweenControl } from '../src/components/character/CreatureBetweenControl';
import { EncounterSummary } from '../src/components/combat/EncounterSummary';

vi.mock('../src/api/client', () => ({ apiFetch: vi.fn() }));
beforeEach(() => vi.mocked(apiFetch).mockReset());

const check: Receipt = {
  rules_version: 'srd-5.2.1', kind: 'ability-check', ability: 'strength', mode: 'ordinary',
  dice: [{ sides: 20, value: 14, kept: true }], modifier: { value: 0, derivation: [] }, total: 14, outcome: 'unknown', source_ids: [],
};

it('shows a rerolled 1 only when the server recorded one', async () => {
  const { rerender } = render(<CheckReceipt receipt={{ ...check, luck: { rolled: 1, new: 14 } }} />);
  await userEvent.click(screen.getByText(/check: 14/));
  expect(screen.getByText('Luck: 1 rerolled to 14')).toBeVisible();
  rerender(<CheckReceipt receipt={check} />);
  expect(screen.queryByText(/Luck/)).not.toBeInTheDocument();
});

it('shows Luck on an Initiative roll', () => {
  render(<EncounterSummary encounter={{
    id: 'e', status: 'active', round: 1, turn: 0, budget: { action: true, bonus_action: true, movement: 30 },
    actors: [{ id: 'me', name: 'Pip', player: true, initiative: 16, initiative_die: 14, initiative_roll: { mode: 'ordinary', dice: [{ sides: 20, value: 14, kept: true }], luck: { rolled: 1, new: 14 }, source_ids: [] } }],
  } as unknown as Encounter} />);
  expect(screen.getByText('Pip rolled Initiative: d20 14. Luck: 1 rerolled to 14.')).toBeInTheDocument();
});

const scene = {
  actor_id: 'a', name: 'Pip', location_id: 'l', between_revision: 'r1', between_creatures: [
    { id: 'bear', name: 'Bruin', foe: false, sizes: ['large'] },
    { id: 'bones', name: 'Bones', foe: true, sizes: ['medium'] },
  ],
};
const control = () => render(<QueryClientProvider client={new QueryClient()}><CreatureBetweenControl campaignId="c" actorId="a" /></QueryClientProvider>);

it('saves the reviewed creature ruling', async () => {
  vi.mocked(apiFetch).mockResolvedValue(scene);
  control();
  await userEvent.selectOptions(await screen.findByLabelText('Creature between Pip and its foes'), 'bear');
  await userEvent.click(screen.getByLabelText('Bones'));
  await userEvent.click(screen.getByRole('button', { name: 'Review creature ruling' }));
  expect(screen.getByText('Bruin (large), and nothing else, stands between Pip and Bones.')).toBeInTheDocument();
  expect(vi.mocked(apiFetch).mock.calls.filter(([, options]) => options?.method === 'POST')).toEqual([]);
  await userEvent.click(screen.getByRole('button', { name: 'Confirm creature ruling' }));
  expect(await screen.findByRole('status')).toHaveTextContent('Ruling saved.');
  expect(vi.mocked(apiFetch).mock.calls.filter(([, options]) => options?.method === 'POST')).toEqual([
    [expect.stringContaining('/rulings/creature-between'), { method: 'POST', body: { actor_id: 'a', location_id: 'l', revision: 'r1', creature_id: 'bear', foe_ids: ['bones'] } }],
  ]);
});

it('hides the control when the scene offers no such ruling', async () => {
  vi.mocked(apiFetch).mockResolvedValue({ ...scene, between_revision: undefined });
  control();
  await vi.waitFor(() => expect(apiFetch).toHaveBeenCalled());
  expect(screen.queryByText('Creature in the way')).not.toBeInTheDocument();
});
