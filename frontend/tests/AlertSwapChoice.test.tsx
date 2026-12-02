import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it, vi } from 'vitest';
import type { CharacterSheetProjection, Encounter } from '../src/api/types';
import { AlertSwapChoice } from '../src/components/combat/AlertSwapChoice';

vi.mock('../src/components/character/ActionPreviewPanel', () => ({
  ActionPreviewPanel: ({ initialSelection }: { readonly initialSelection?: string }) => <p>Preview of {initialSelection}</p>,
}));

const encounter = { id: 'e', status: 'active', round: 1, turn: 0, alert_swap: true, actors: [
  { id: 'wolf', name: 'Wolf', player: false, initiative: 17, initiative_die: 15 },
  { id: 'me', name: 'Mira', player: true, initiative: 10, initiative_die: 7 },
  { id: 'hound', name: 'Hound', player: false, ally: true, initiative: 3, initiative_die: 1 },
  { id: 'dazed', name: 'Dazed hound', player: false, ally: true, incapacitated: true, initiative: 2, initiative_die: 1 },
], budget: { action: true, bonus_action: true, movement: 30 } } as unknown as Encounter;

it('offers each able ally and keeping the order, and previews the one chosen', async () => {
  render(<AlertSwapChoice campaignId="c" actorId="a" sheet={{} as CharacterSheetProjection} encounter={encounter} />);
  expect(screen.getByRole('status')).toHaveTextContent('You rolled Initiative 10. Alert lets you swap your Initiative with a willing ally before the first turn, or keep the rolled order.');
  expect(screen.queryByRole('button', { name: /Wolf|Dazed/ })).not.toBeInTheDocument();
  expect(screen.getByRole('button', { name: 'Preview keeping the order' })).toBeInTheDocument();
  await userEvent.click(screen.getByRole('button', { name: 'Preview swapping with Hound (3)' }));
  expect(screen.getByText('Preview of combat-alert-swap:hound')).toBeInTheDocument();
  expect(screen.queryByRole('button', { name: /Preview/ })).not.toBeInTheDocument();
});
