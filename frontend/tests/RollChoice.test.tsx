import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it, vi } from 'vitest';
import type { CharacterSheetProjection, Encounter, RollWindow } from '../src/api/types';
import { RollChoice } from '../src/components/combat/RollChoice';

vi.mock('../src/components/character/ActionPreviewPanel', () => ({
  ActionPreviewPanel: ({ initialSelection }: { readonly initialSelection?: string }) => <p>Preview of {initialSelection}</p>,
}));

const encounter = { id: 'e', status: 'active', round: 1, turn: 0, actors: [{ id: 'wolf', name: 'Wolf', player: false, initiative: 1, initiative_die: 1 }], budget: { action: false, bonus_action: true, movement: 30 } } as unknown as Encounter;

it('offers the choices on a missed attack and previews the one chosen without spending anything', async () => {
  const roll: RollWindow = { action: 'weapon-attack', options: ['stroke-of-luck', 'accept'], target_id: 'wolf', attack: { weapon: 'Dagger', outcome: 'miss', total: 11, die: 2 } };
  render(<RollChoice campaignId="c" actorId="a" sheet={{} as CharacterSheetProjection} encounter={encounter} roll={roll} />);
  expect(screen.getByRole('status')).toHaveTextContent('Your Dagger attack against Wolf missed (total 11). Choose a feature that acts on the miss, or accept it');
  expect(screen.getByRole('button', { name: 'Accept the failure' })).toBeInTheDocument();
  await userEvent.click(screen.getByRole('button', { name: 'Turn the d20 into a 20 with Stroke of Luck' }));
  expect(screen.getByText('Preview of combat-roll-choice:stroke-of-luck')).toBeInTheDocument();
  expect(screen.queryByRole('button', { name: 'Accept the failure' })).not.toBeInTheDocument();
});

it('names a failed Hide check and never a hidden number', () => {
  const roll: RollWindow = { action: 'hide', options: ['tactical-mind', 'accept'], check: { total: 7, outcome: 'failure', skill: 'stealth' } };
  render(<RollChoice campaignId="c" actorId="a" sheet={{} as CharacterSheetProjection} encounter={encounter} roll={roll} />);
  expect(screen.getByRole('status')).toHaveTextContent('Your Hide check failed (total 7).');
  expect(screen.getByRole('button', { name: 'Add 1d10 with Tactical Mind' })).toBeInTheDocument();
});

it('names a failed Sleight of Hand check and a failed landing', () => {
  const failed = (action: RollWindow['action']): RollWindow => ({ action, options: ['tactical-mind', 'accept'], check: { total: 9, outcome: 'failure' } });
  const { rerender } = render(<RollChoice campaignId="c" actorId="a" sheet={{} as CharacterSheetProjection} encounter={encounter} roll={failed('sleight')} />);
  expect(screen.getByRole('status')).toHaveTextContent('Your Sleight of Hand check failed (total 9).');
  rerender(<RollChoice campaignId="c" actorId="a" sheet={{} as CharacterSheetProjection} encounter={encounter} roll={failed('landing')} />);
  expect(screen.getByRole('status')).toHaveTextContent('Your landing check failed (total 9).');
});

it('offers Peerless Aim after a miss', () => {
  const roll: RollWindow = { action: 'weapon-attack', options: ['boon-of-combat-prowess', 'accept'], target_id: 'wolf', attack: { weapon: 'Dagger', outcome: 'miss', total: 11, die: 2 } };
  render(<RollChoice campaignId="c" actorId="a" sheet={{} as CharacterSheetProjection} encounter={encounter} roll={roll} />);
  expect(screen.getByRole('button', { name: 'Hit instead with Peerless Aim' })).toBeInTheDocument();
});
