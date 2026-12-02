import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it, vi } from 'vitest';
import type { CharacterSheetProjection, Encounter, SavageWindow } from '../src/api/types';
import { SavageChoice } from '../src/components/combat/SavageChoice';

vi.mock('../src/components/character/ActionPreviewPanel', () => ({
  ActionPreviewPanel: ({ initialSelection }: { readonly initialSelection?: string }) => <p>Preview of {initialSelection}</p>,
}));

const savage: SavageWindow = { target_id: 'wolf', entry: 'sword', weapon: 'Greatsword', attack: { weapon: 'Greatsword', outcome: 'hit', total: 20, damage_modifier: 3, savage_attacker: { rolls: [{ dice: [3, 3], raw: [1, 2] }, { dice: [6, 4] }], chosen: 0 } } };
const encounter = { id: 'e', status: 'active', round: 1, turn: 0, actors: [{ id: 'wolf', name: 'Wolf', player: false, initiative: 1, initiative_die: 1 }], budget: { action: false, bonus_action: true, movement: 30 } } as unknown as Encounter;

it('offers each roll and previews the one chosen without spending anything', async () => {
  render(<SavageChoice campaignId="c" actorId="a" sheet={{} as CharacterSheetProjection} encounter={encounter} savage={savage} />);
  expect(screen.getByRole('status')).toHaveTextContent('Greatsword hit Wolf (total 20). Savage Attacker rolled the weapon\'s damage dice twice: 3 + 3 and 6 + 4. Choose the roll to use; no damage has applied yet.');
  expect(screen.getByRole('button', { name: 'Preview the first roll (3 + 3)' })).toBeInTheDocument();
  await userEvent.click(screen.getByRole('button', { name: 'Preview the second roll (6 + 4)' }));
  expect(screen.getByText('Preview of combat-damage-choice:second')).toBeInTheDocument();
  expect(screen.queryByRole('button', { name: /Preview the/ })).not.toBeInTheDocument();
});
