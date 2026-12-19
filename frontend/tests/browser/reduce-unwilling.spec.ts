import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`chooses an explicitly unwilling Reduce target and recovers the cast receipt at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'spell-cast', entry_id: 'enlarge-reduce:reduce', slot_level: 2 };
    let saved: unknown;
    let confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, spellcasting: {
        ability: 'charisma', modifier: { value: 3, derivation: [] }, spells: [
          { id: 'enlarge-reduce', label: 'Enlarge/Reduce', known: true, prepared: true, playable: true, components: ['somatic', 'verbal'], components_available: true, slot_levels: [2], source_id: 'spell', choice_required: true, choices: [{ id: 'enlarge', label: 'Enlarge' }, { id: 'reduce', label: 'Reduce' }] },
        ],
      } },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => route.fulfill({ json: {
      ...startingEquipmentPreview(), intent, available: true, targets: [{ id: 'hero', label: 'Self' }, {id:'other',label:'Known other character'}],
      options: ['Reduce: unwilling character makes a Constitution save; success no effect.'], costs: [{ resource_id: 'magic-action', amount: 1 }],
    } }));
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const action = route.request().postDataJSON();
      expect(action.intent).toEqual(intent);
      expect(action.target_id).toBe('other');
      confirmations++;
      const reason = 'Known other character succeeds on the Constitution saving throw; Reduce has no effect.';
      saved = { action_id: action.action_id, turn_number: 3, narrative: reason, combat_active: false, state_changes: [],
        resolution_events: [{ type: 'srd_spell_cohort', label: 'Enlarge/Reduce', outcome: reason, details: { receipt: {
          rules_version: 'srd-5.2.1', kind: 'spell-cast', spell: 'enlarge-reduce', choice: 'reduce', label: 'Enlarge/Reduce', slot_level: 2,
          slots_before: 3, slots_after: 2, time_before: 10, time_after: 10, reason, results: [], source_ids: [],
        } } }],
      };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    await page.getByLabel('Character action').selectOption('spell-cast:enlarge-reduce');
    await page.getByLabel('Spell option').selectOption('reduce');
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    await preview.click();
    const target = page.getByRole('combobox', { name: 'Spell target' });
    await target.selectOption('other');
    expect(confirmations).toBe(0);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();
    await tab.click();
    const receipt = page.getByLabel('Saved spell receipt').first();
    await expect(receipt).toContainText('Reduce has no effect');
    await expect(receipt).toContainText('Spell slots remaining: 3 → 2.');
    expect(confirmations).toBe(1);
  });
}
