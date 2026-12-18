import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const entry = 'irresistible-dance';
const source = 'srd-5.2.1:content/spells/irresistible-dance';
const outcome = 'While Charmed, the creature dances in place, has Disadvantage on Dexterity saving throws and attack rolls, and other creatures have Advantage on attacks against it. On each of its turns it can spend its action to repeat its Wisdom save.';

for (const width of [1440, 390]) {
  test(`Irresistible Dance cast cancels and recovers the failed-save receipt at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let confirmations = 0;
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, spellcasting: { ability: 'intelligence', modifier: { value: 3, derivation: [] }, spells: [{ id: entry, label: 'Irresistible Dance', known: true, prepared: true, playable: true, components: ['verbal'], components_available: true, source_id: source, slot_levels: [6] }] }, resources: [], capabilities: [] } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      expect(params.get('entry_id')).toBe(entry);
      expect(params.get('slot_level')).toBe('6');
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'spell-cast', entry_id: entry, slot_level: 6 }, rules_version: 'srd-5.2.1', expected_revision: 'dance-1', available: true, targets: [{ id: 'foe', label: 'Known foe', distance_feet: 10, reach_feet: 30 }, { id: 'far', label: 'Distant foe', distance_feet: 35, reach_feet: 30, unavailable_reason: 'Out of reach' }], options: [outcome], costs: [{ resource_id: 'spell-slot-6', amount: 1 }], cost_status: 'fixture-only', source_ids: [source] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      confirmations++;
      expect(request.target_id).toBe('foe');
      expect(request.expected_revision).toBe('dance-1');
      saved = { action_id: request.action_id, turn_number: 3, narrative: outcome, combat_active: true, state_changes: [], resolution_events: [{ type: 'srd_spell_cohort', label: 'Irresistible Dance', outcome, details: { receipt: { rules_version: 'srd-5.2.1', kind: 'spell-cast', spell: entry, label: 'Irresistible Dance', slot_level: 6, slots_before: 9, slots_after: 8, time_before: 28800, time_after: 28800, results: [{ target_id: 'foe', target: 'Known foe', outcome }], reason: outcome, source_ids: [source] } } }] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const action = page.getByLabel('Character action');
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    const confirm = page.getByRole('button', { name: 'Confirm action', exact: true });
    await action.selectOption('spell-cast:' + entry);
    await preview.click(); await expect(confirm).toBeDisabled();
    await expect(page.getByRole('option', { name: /Distant foe/ })).toBeDisabled();
    await page.getByRole('combobox', { name: 'Spell target', exact: true }).selectOption('foe');
    await expect(confirm).toBeEnabled();
    await action.selectOption('');
    await expect(confirm).toHaveCount(0); expect(confirmations).toBe(0); expect(game.actions).toEqual([]);
    await action.selectOption('spell-cast:' + entry);
    await preview.click(); await page.getByRole('combobox', { name: 'Spell target', exact: true }).selectOption('foe');
    await confirm.click(); await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByLabel('Saved spell receipt').first()).toContainText('While Charmed');
    expect(confirmations).toBe(1);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
