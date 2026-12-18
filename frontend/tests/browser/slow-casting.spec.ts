import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`shows the failed Slow cast receipt after reconnect at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'spell-cast', entry_id: 'fire-bolt' };
    let saved: unknown;
    let confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, spellcasting: {
        ability: 'charisma', modifier: { value: 3, derivation: [] }, spells: [
          { id: 'fire-bolt', label: 'Fire Bolt', known: true, prepared: true, playable: true, components: ['somatic', 'verbal'], components_available: true, slot_levels: [], source_id: 'spell' },
        ],
      } },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => route.fulfill({ json: {
      ...startingEquipmentPreview(), intent, available: true, targets: [{ id: 'foe', label: 'Foe' }],
      options: ['Your Fire Bolt takes a Magic action.'], costs: [{ resource_id: 'magic-action', amount: 1 }],
    } }));
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const action = route.request().postDataJSON();
      expect(action.intent).toEqual(intent);
      expect(action.target_id).toBe('foe');
      confirmations++;
      const reason = 'Fire Bolt: Slow caused it to fail; nothing is refunded.';
      saved = { action_id: action.action_id, turn_number: 3, narrative: reason, combat_active: false, state_changes: [],
        resolution_events: [{ type: 'srd_spell_cohort', label: 'Fire Bolt', outcome: reason, details: { receipt: {
          rules_version: 'srd-5.2.1', kind: 'spell-cast', spell: 'fire-bolt', label: 'Fire Bolt', slot_level: 0,
          slots_before: 3, slots_after: 3, time_before: 10, time_after: 10, reason, results: [], source_ids: [],
          slow_cast: { somatic: true, percent: 25, failed: true, cost_spent: true, source_ids: ['spell:slow'] },
        } } }],
      };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    await page.getByLabel('Character action').selectOption('spell-cast:fire-bolt');
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    await preview.click();
    const target = page.getByRole('combobox', { name: 'Spell target' });
    await target.selectOption('foe');
    expect(confirmations).toBe(0);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();
    await tab.click();
    const receipt = page.getByLabel('Saved spell receipt').first().getByLabel('Slow casting result');
    await expect(receipt).toContainText('Slow rolled 25 on a d100.');
    await expect(receipt).toContainText('The casting costs were spent.');
    expect(confirmations).toBe(1);
  });
}
