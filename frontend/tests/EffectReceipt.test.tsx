import { render, screen } from '@testing-library/react';
import { expect, it } from 'vitest';
import type { EffectReceipt as Receipt } from '../src/api/types';
import { EffectReceipt } from '../src/components/character/EffectReceipt';

const faith = { id: 'faith-id', spell: 'shield-of-faith', started_at: 28800, expires_at: 29400 };
const detect = { id: 'detect-id', spell: 'detect-magic', started_at: 28860, expires_at: 29460 };
const base: Receipt = { rules_version: 'srd-5.2.1', kind: 'wait-minute', reason: 'One minute of quiet downtime elapsed.', time_before: 28800, time_after: 28860, slots_before: 1, slots_after: 1, hp_before: 10, hp_after: 10, hit_dice_before: 1, hit_dice_after: 1, source_ids: [] };

it('names the previous and current concentration spells', () => {
  render(<EffectReceipt receipt={{ ...base, before: { ...faith, spell_label: 'Shield of Faith' }, after: { ...detect, spell_label: 'Detect Magic' } }} />);
  const saved = screen.getByRole('region', { name: 'Saved caster effect receipt' });
  expect(saved).toHaveTextContent('Previous effect: Shield of Faith (expires at Day 1, 08:10:00).');
  expect(saved).toHaveTextContent('Concentration: Detect Magic until Day 1, 08:11:00.');
});

// An older API sends no spell_label: the lines show the ID in title case.
it('shows a title-cased spell ID when the server sends no name', () => {
  render(<EffectReceipt receipt={{ ...base, before: faith, after: detect }} />);
  const saved = screen.getByRole('region', { name: 'Saved caster effect receipt' });
  expect(saved).toHaveTextContent('Previous effect: Shield of Faith (expires at');
  expect(saved).toHaveTextContent('Concentration: Detect Magic until');
});

it('lists the Hit Dice a Short Rest rolled and its completion', () => {
  render(<EffectReceipt receipt={{ ...base, kind: 'rest-short', time_after: 32400, healing_dice: [5, 9], recharge: { event: 'short-rest-completed', action_id: 'a', completed_at: 32400 } }} />);
  const saved = screen.getByRole('region', { name: 'Saved caster effect receipt' });
  expect(saved).toHaveTextContent('Hit Dice rolled: 5, 9.');
  expect(saved).toHaveTextContent('Rest completed at Day 1, 09:00:00; no feature use recovered.');
});

it('shows the Rage uses a rest recovered', () => {
  render(<EffectReceipt receipt={{ ...base, kind: 'rest-long', time_after: 32400, recharge: { event: 'long-rest-completed', action_id: 'a', completed_at: 32400 }, rage: { before: 1, after: 4 } }} />);
  expect(screen.getByRole('region', { name: 'Saved caster effect receipt' })).toHaveTextContent('Rest completed at Day 1, 09:00:00; Rage uses 1 → 4.');
});

it('lists the class uses and spell slots a rest recovered', () => {
  render(<EffectReceipt receipt={{ ...base, kind: 'rest-long', time_after: 32400, recharge: { event: 'long-rest-completed', action_id: 'a', completed_at: 32400 }, recovered: [{ id: 'second-wind', label: 'Second Wind', before: 1, after: 4 }, { id: 'spell-slot-1', label: 'Level 1 spell slots', before: 0, after: 4 }] }} />);
  const saved = screen.getByRole('region', { name: 'Saved caster effect receipt' });
  expect(saved).toHaveTextContent('Rest completed at Day 1, 09:00:00; class uses recovered.');
  expect(saved).toHaveTextContent('Recovered: Second Wind 1 → 4; Level 1 spell slots 0 → 4.');
});

it('shows the Focus Points and Wholeness of Body uses a rest recovered', () => {
  render(<EffectReceipt receipt={{ ...base, kind: 'rest-long', time_after: 32400, recharge: { event: 'long-rest-completed', action_id: 'a', completed_at: 32400 }, focus: { before: 2, after: 6 }, wholeness_of_body: { before: 1, after: 3 } }} />);
  expect(screen.getByRole('region', { name: 'Saved caster effect receipt' })).toHaveTextContent('Rest completed at Day 1, 09:00:00; Focus Points 2 → 6; Wholeness of Body uses 1 → 3.');
});
