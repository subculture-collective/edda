import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const spell = {
  id: 'find-familiar', label: 'Find Familiar', known: true, prepared: true, playable: true,
  components: ['verbal'], components_available: true, slot_levels: [1], source_id: 'spell',
  choice_required: true, choices: [{ id: 'bat', label: 'Bat' }, { id: 'ritual-owl', label: 'Owl (Ritual)', slotless: true }],
};
const outcome = 'adopts the new form: appears as an Owl';

for (const width of [1440, 390]) {
  test(`reconciles a lost Find Familiar reform receipt at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let confirms = 0;
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, spellcasting: { ability: 'intelligence', modifier: { value: 3, derivation: [] }, spells: [spell] }, resources: [], capabilities: [] } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      expect(params.get('entry_id')).toBe('find-familiar:ritual-owl');
      expect(params.has('slot_level')).toBe(false);
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'spell-cast', entry_id: 'find-familiar:ritual-owl' }, rules_version: 'srd-5.2.1', expected_revision: 'bat', available: true, targets: [{ id: 'familiar', label: 'Your familiar adopts the new form' }], options: ['Only one familiar.'], costs: [{ resource_id: 'incense', amount: 1 }], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.target_id).toBe('familiar');
      confirms++;
      saved = { action_id: request.action_id, turn_number: 3, narrative: outcome, combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_spell_cohort', label: 'Find Familiar', outcome, details: { receipt: { rules_version: 'srd-5.2.1', kind: 'spell-cast', spell: 'find-familiar', label: 'Find Familiar', slot_level: 0, time_before: 28800, time_after: 33000, results: [{ target_id: 'familiar', target: 'Owl', outcome }], reason: outcome, source_ids: [] } } }] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByLabel('Character action').selectOption('spell-cast:find-familiar');
    await page.getByLabel('Spell option').selectOption('ritual-owl');
    await expect(page.getByLabel('Spell slot level')).toHaveCount(0);
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    expect(game.actions).toEqual([]);
    await page.getByRole('combobox', { name: 'Spell target', exact: true }).selectOption('familiar');
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByLabel('Saved spell receipt').first()).toContainText(outcome);
    expect(confirms).toBe(1);
  });
}
