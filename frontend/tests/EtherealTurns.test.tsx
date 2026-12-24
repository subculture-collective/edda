import { render, screen } from '@testing-library/react';
import { expect, it } from 'vitest';
import type { Encounter } from '../src/api/types';
import { EncounterSummary } from '../src/components/combat/EncounterSummary';

const encounter = {
  id: 'e', status: 'active', round: 1, turn: 0, budget: { action: true, bonus_action: true, movement: 30 },
  actors: [{ id: 'me', name: 'Pip', player: true, initiative: 16, initiative_die: 14 }],
} as unknown as Encounter;

it('counts the turns Time Stop gives', () => {
  const { rerender } = render(<EncounterSummary encounter={{ ...encounter, time_stop: { left: 3 } }} />);
  expect(screen.getByText('Time stops when this turn ends. Turns that follow this one: 3.')).toBeVisible();
  rerender(<EncounterSummary encounter={{ ...encounter, time_stop: { left: 0, running: true } }} />);
  expect(screen.getByText('Time stands still for the others. Turns that follow this one: 0.')).toBeVisible();
  rerender(<EncounterSummary encounter={encounter} />);
  expect(screen.queryByText(/Time st/)).not.toBeInTheDocument();
});

it('says when Blink brought the character back', () => {
  const { rerender } = render(<EncounterSummary encounter={{ ...encounter, budget: { ...encounter.budget, returned: true } }} />);
  expect(screen.getByText(/^Back from the Ethereal Plane/)).toBeVisible();
  rerender(<EncounterSummary encounter={encounter} />);
  expect(screen.queryByText(/Ethereal/)).not.toBeInTheDocument();
});
