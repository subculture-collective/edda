import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, expect, it, vi } from 'vitest';
import type { CharacterSheetProjection, Encounter } from '../src/api/types';
import { ReactionChoice } from '../src/components/combat/ReactionChoice';

vi.mock('../src/components/character/ActionPreviewPanel', () => ({
  ActionPreviewPanel: ({ initialSelection }: { readonly initialSelection?: string }) => <p>Preview of {initialSelection}</p>,
}));

const attack = { weapon: 'Longbow', outcome: 'hit', total: 18, damage: 7, damage_type: 'piercing', target: 'Mara' };
const show = (pending: object) => {
  const encounter = { id: 'e', status: 'active', round: 1, turn: 0, actors: [{ id: 'bones', name: 'Bones' }], reaction: { available: true, pending: { target_id: 'bones', ...pending } } } as unknown as Encounter;
  const sheet = { capabilities: [], resources: [] } as unknown as CharacterSheetProjection;
  render(<QueryClientProvider client={new QueryClient()}><ReactionChoice campaignId="c" actorId="a" sheet={sheet} encounter={encounter} /></QueryClientProvider>);
};

beforeEach(() => vi.stubGlobal('fetch', vi.fn(async () => Response.json([]))));

it('offers the Gloves of Missile Snaring alone when nothing else can answer', async () => {
  show({ snare: true, deflect: { attack, index: 0, feature: 'gloves-of-missile-snaring' } });
  expect(screen.getByRole('status')).toHaveTextContent('You may use your Gloves of Missile Snaring to lower it by 1d10 plus your Dexterity modifier, spending your reaction, or decline and take it.');
  expect(screen.queryByRole('button', { name: 'Preview Deflect Attacks' })).not.toBeInTheDocument();
  await userEvent.click(screen.getByRole('button', { name: 'Preview Gloves of Missile Snaring' }));
  expect(screen.getByText('Preview of combat-snare-missile')).toBeInTheDocument();
});

it('offers the gloves beside another answer to the hit', () => {
  show({ snare: true, deflect: { attack, index: 0 } });
  expect(screen.getByRole('button', { name: 'Preview Deflect Attacks' })).toBeInTheDocument();
  expect(screen.getByRole('button', { name: 'Preview Gloves of Missile Snaring' })).toBeInTheDocument();
});

it('offers the Arrow-Catching Shield for a hit on a companion', async () => {
  show({ familiar_ward: { attack, index: 0, ally_id: 'mara', arrow_shield: true } });
  expect(screen.getByRole('status')).toHaveTextContent("Bones's Longbow hit on Mara (total 18) for 7 piercing damage, which is waiting. You may use your Arrow-Catching Shield");
  expect(screen.queryByRole('button', { name: 'Preview Resistance for your familiar' })).not.toBeInTheDocument();
  await userEvent.click(screen.getByRole('button', { name: 'Preview Arrow-Catching Shield' }));
  expect(screen.getByText('Preview of combat-catch-arrow')).toBeInTheDocument();
});
