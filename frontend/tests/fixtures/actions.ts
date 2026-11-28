// Fake action preview and confirm replies. tests/contracts.test.ts compares
// each with a real server reply, so change a shape here only to match it.
import type { ActionPreview, TurnResult } from '../../src/api/types';
import sheetFixture from './srd-check-sheet.json' with { type: 'json' };

export const athleticsPreview = (): ActionPreview => ({
  intent: { actor_id: 'hero', kind: 'ability-check', ability: 'strength', skill: 'athletics' },
  rules_version: 'srd-5.2.1', expected_revision: 'actor-v1:fixture', available: true,
  modifier: sheetFixture.sheet.skills.athletics, targets: [], options: ['ordinary'], costs: [],
  cost_status: 'requires-adjudication', source_ids: ['srd-5.2.1:content/d20-tests/ability-checks'],
});

export const athleticsResult = (actionID: string): TurnResult => ({
  action_id: actionID, turn_number: 3, narrative: 'The ordinary check is recorded.', combat_active: false, state_changes: [],
  resolution_events: [{
    type: 'srd_check', label: 'athletics check', outcome: 'unknown',
    details: { receipt: {
      rules_version: 'srd-5.2.1', kind: 'ability-check', ability: 'strength', skill: 'athletics', mode: 'ordinary',
      dice: [{ sides: 20, value: 12, kept: true }], modifier: sheetFixture.sheet.skills.athletics, total: 17, outcome: 'unknown',
      source_ids: ['srd-5.2.1:content/d20-tests/ability-checks'],
    } },
  }],
});

export const deathSavePreview = (): ActionPreview => ({
  intent: { actor_id: 'hero', kind: 'death-save' }, rules_version: 'srd-5.2.1', expected_revision: 'death-save-v1:fixture',
  available: true, targets: [], options: ['Death Saving Throw: d20, no modifier. Now 0 successes, 1 failures.'], costs: [],
  cost_status: 'requires-adjudication', source_ids: ['srd-5.2.1:content/damage/death-saving-throws'],
});

export const deathSaveResult = (actionID: string): TurnResult => {
  const reason = 'Death Saving Throw: d20 14, success (1 successes, 1 failures).';
  return {
    action_id: actionID, turn_number: 3, narrative: reason, combat_active: false, state_changes: [],
    resolution_events: [{
      type: 'srd_death_save', label: '0 HP', outcome: reason,
      details: { receipt: {
        rules_version: 'srd-5.2.1', event: 'death-save', reason, die: 14, outcome: 'success', hp_before: 0, hp_after: 0, max_hp: 12,
        before: { failures: 1 }, after: { successes: 1, failures: 1 }, time_before: 0, time_after: 6,
        source_ids: ['srd-5.2.1:content/damage/death-saving-throws'],
      } },
    }],
  };
};
