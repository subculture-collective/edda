import { render, screen } from '@testing-library/react';
import { expect, it } from 'vitest';
import type { AttackReceipt as Receipt } from '../src/api/types';
import { AttackReceipt } from '../src/components/character/AttackReceipt';

const base: Receipt = { rules_version: 'srd-5.2.1', kind: 'martial-attack', weapon: 'Longsword (one hand)', target_id: 'foe', target: 'Bandit', die: 15, modifier: { value: 5, derivation: [] }, total: 20, outcome: 'hit', damage_dice: [4], damage_modifier: 3, damage: 7, damage_type: 'slashing', source_ids: [] };

it('shows what Sap did on a hit', () => {
  render(<AttackReceipt receipt={{ ...base, mastery: { property: 'sap', weapon: base.weapon, applied: true, effect: 'Bandit has Disadvantage on its next attack roll before the start of your next turn.', source_ids: [] } }} />);
  expect(screen.getByText(/Weapon Mastery \(Sap\): Bandit has Disadvantage/)).toBeInTheDocument();
});

it('names the Disadvantage on an attack against a Dodging target', () => {
  render(<AttackReceipt receipt={{ ...base, disadvantage: ['target is Dodging'] }} />);
  expect(screen.getByText('Disadvantage: target is Dodging')).toBeInTheDocument();
  expect(screen.queryByText(/Weapon Mastery/)).not.toBeInTheDocument();
});

it('shows a Graze miss, Divine Strike and Cunning Strike', () => {
  render(<AttackReceipt receipt={{ ...base, outcome: 'miss', damage: 0, mastery: { property: 'graze', weapon: 'Greatsword', applied: true, effect: 'Graze: the miss still deals 3 slashing damage.', damage: 3, damage_type: 'slashing', source_ids: [] }, divine_strike: { dice: [5], damage: 5, damage_type: 'radiant', taken: 5 }, cunning_strike: { effect: 'trip', forgone: 1, dc: 13, applied: true, note: 'Cunning Strike (Trip): Wolf has the Prone condition.', source_ids: [] } }} />);
  expect(screen.getByText(/Weapon Mastery \(Graze\): Graze: the miss still deals 3/)).toBeInTheDocument();
  expect(screen.getByText('Divine Strike: 5 = 5 radiant; it took 5.')).toBeInTheDocument();
  expect(screen.getByText(/Cunning Strike \(Trip\)/)).toBeInTheDocument();
});
