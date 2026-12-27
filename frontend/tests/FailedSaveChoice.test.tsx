import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it, vi } from 'vitest';
import type { CharacterSheetProjection, Encounter, RollWindow } from '../src/api/types';
import { EncounterCombatView } from '../src/components/combat/EncounterCombatView';

vi.mock('../src/components/character/ActionPreviewPanel', () => ({
  ActionPreviewPanel: ({ initialSelection }: { readonly initialSelection?: string }) => <p>Preview of {initialSelection}</p>,
}));

const roll: RollWindow = { action: 'hide', options: ['accept'], check: { total: 7, outcome: 'failure' } };
const encounter = { id: 'e', status: 'active', round: 1, turn: 0, actors: [{ id: 'hero', name: 'Mira', player: true, initiative: 2, initiative_die: 2, roll }, { id: 'wolf', name: 'Wolf', player: false, initiative: 1, initiative_die: 1 }], budget: { action: false, bonus_action: true, movement: 30 } } as unknown as Encounter;
const save = { ability: 'wisdom', total: 4, text: 'Your Wisdom saving throw against Mummy failed: total 4.', choices: [{ kind: 'failed-save-choice', entry_id: 'disciplined-survivor', label: 'Reroll it with Disciplined Survivor (1 Focus Point)' }, { kind: 'failed-save-choice', entry_id: 'accept', label: 'Accept the failure' }] };
const view = (sheet: Partial<CharacterSheetProjection>) => render(<QueryClientProvider client={new QueryClient()}><EncounterCombatView campaignId="c" actorId="hero" sheet={sheet as CharacterSheetProjection} encounter={encounter} entries={[]} /></QueryClientProvider>);

it('puts a failed save before every other choice of the fight and previews the answer chosen', async () => {
  view({ failed_save: save });
  expect(screen.getByRole('status')).toHaveTextContent('Your Wisdom saving throw against Mummy failed: total 4. Choose what you do about it; everything else waits.');
  expect(screen.queryByRole('region', { name: 'Failed roll choice' })).not.toBeInTheDocument();
  expect(screen.queryByRole('button', { name: 'Choose combat action' })).not.toBeInTheDocument();
  expect(screen.getAllByRole('button').map(button => button.textContent)).toEqual(['Reroll it with Disciplined Survivor (1 Focus Point)', 'Accept the failure']);
  await userEvent.click(screen.getByRole('button', { name: /Disciplined Survivor/ }));
  expect(screen.getByText('Preview of failed-save-choice:disciplined-survivor')).toBeInTheDocument();
  expect(screen.queryByRole('button', { name: 'Accept the failure' })).not.toBeInTheDocument();
});

it('shows the choice that waited before once no save waits', () => {
  view({});
  expect(screen.queryByRole('region', { name: 'Failed saving throw choice' })).not.toBeInTheDocument();
  expect(screen.getByRole('region', { name: 'Failed roll choice' })).toBeInTheDocument();
});
