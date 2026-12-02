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

const barbarianPackage = 'Barbarian starting equipment package A: Greataxe, Handaxe (4), Explorer\'s Pack, 15 GP. Items start unequipped and grant no mastery or item effect.';
const barbarianChoiceSource = 'srd-5.2.1:character/choice/barbarian/starting-equipment';

export const startingEquipmentPreview = (): ActionPreview => ({
  intent: { actor_id: 'hero', kind: 'starting-equipment', entry_id: 'a' }, rules_version: 'srd-5.2.1', expected_revision: 'actor-v1:fixture',
  available: true, targets: [], options: [barbarianPackage], costs: [], cost_status: 'fixture-only', source_ids: [barbarianChoiceSource],
});

const featEntry = 'level-4/ability-score-improvement/strength+1,constitution+1';
const featReason = 'Ability Score Improvement for Fighter level 4 Ability Score Improvement: Strength +1, Constitution +1. Maximum HP 36 to 40 for every level; current HP unchanged. The feat is saved with its grant and can\'t be changed.';
const featSources = ['srd-5.2.1:character/feature/fighter/ability-score-improvement', 'srd-5.2.1:character/feat/ability-score-improvement'];

export const featSelectionPreview = (): ActionPreview => ({
  intent: { actor_id: 'hero', kind: 'select-feat', entry_id: featEntry }, rules_version: 'srd-5.2.1', expected_revision: 'actor-v1:feat',
  available: true, targets: [], options: [featReason], costs: [], cost_status: 'fixture-only', source_ids: featSources,
});

export const featSelectionResult = (actionID: string): TurnResult => ({
  action_id: actionID, turn_number: 4, narrative: featReason, combat_active: false, state_changes: [],
  resolution_events: [{
    type: 'srd_creation_choice', label: 'Creation choice', outcome: 'Fighter feat: Ability Score Improvement',
    details: { receipt: {
      rules_version: 'srd-5.2.1', kind: 'select-feat', class: 'fighter', class_level: 4, choice: featEntry, name: 'Fighter feat: Ability Score Improvement',
      source_ids: featSources, reason: featReason,
      feat: { grant: 'level-4', grant_label: 'Fighter level 4 Ability Score Improvement', feat: 'ability-score-improvement', category: 'general', increases: { strength: 1, constitution: 1 }, scores_before: { strength: 16, constitution: 15 }, scores_after: { strength: 17, constitution: 16 }, max_hp_before: 36, max_hp_after: 40 },
    } },
  }],
});

export const startingEquipmentResult = (actionID: string): TurnResult => ({
  action_id: actionID, turn_number: 3, narrative: barbarianPackage, combat_active: false, state_changes: [],
  resolution_events: [{
    type: 'srd_creation_choice', label: 'Creation choice', outcome: 'Barbarian starting equipment package A',
    details: { receipt: {
      rules_version: 'srd-5.2.1', kind: 'starting-equipment', class: 'barbarian', class_level: 1, choice: 'a', name: 'Barbarian starting equipment package A',
      items: [
        { id: 'greataxe', name: 'Greataxe', item_type: 'weapon', quantity: 1 },
        { id: 'handaxe', name: 'Handaxe', item_type: 'weapon', quantity: 4 },
        { id: 'explorers-pack', name: 'Explorer\'s Pack', item_type: 'misc', quantity: 1 },
      ],
      gold_pieces: 15, source_ids: [barbarianChoiceSource], reason: barbarianPackage,
    } },
  }],
});
