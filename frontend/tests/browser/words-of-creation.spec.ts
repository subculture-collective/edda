import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Words of Creation selects two recipients and recovers one cast at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    const entry = 'power-word-heal';
    const intent = { actor_id: 'hero', kind: 'spell-cast', entry_id: entry, slot_level: 9 };
    const label = 'Words of Creation: optionally select both Mira and Bram for the same cast.';
    const spells = [{ id: entry, label: 'Power Word Heal', known: true, prepared: true, playable: true, components: ['verbal'], components_available: true, source_id: 'spell', slot_levels: [9] }];
    let saved: unknown = null;
    let confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, spellcasting: { ability: 'charisma', modifier: { value: 5, derivation: [] }, spells }, resources: [], capabilities: [] },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      expect(params.get('entry_id')).toBe(entry);
      expect(params.get('slot_level')).toBe('9');
      return route.fulfill({ json: {
        intent, rules_version: 'srd-5.2.1', expected_revision: 'words-pair', available: true, max_targets: 2,
        targets: [{ id: 'hero', label: 'Mira' }, { id: 'bram', label: 'Bram' }], options: [label],
        costs: [{ resource_id: 'magic-action', amount: 1 }, { resource_id: 'spell-slot-9', amount: 1 }], cost_status: 'fixture-only', source_ids: [],
      } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      expect(request.target_ids).toEqual(['hero', 'bram']);
      expect(request.target_id).toBeUndefined();
      confirmations++;
      const reason = 'Words of Creation healed both targets with one cast.';
      saved = { action_id: request.action_id, turn_number: 3, narrative: reason, combat_active: false, state_changes: [], resolution_events: [
        { type: 'srd_spell_cohort', label: 'Power Word Heal', outcome: reason, details: { receipt: { ...intent, spell: entry, label: 'Power Word Heal', slots_before: 1, slots_after: 0, time_before: 0, time_after: 0, results: [{ target: 'Mira', outcome: 'Restored' }, { target: 'Bram', outcome: 'Restored' }], reason, source_ids: [] } } },
      ] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    await page.getByLabel('Character action').selectOption('spell-cast:' + entry);
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    const pair = page.getByRole('group', { name: 'Spell targets (one to 2)' });
    await expect(page.getByText(label)).toBeVisible();
    await pair.getByRole('checkbox', { name: 'Mira' }).check();
    await pair.getByRole('checkbox', { name: 'Mira' }).uncheck();
    const confirm = page.getByRole('button', { name: 'Confirm action', exact: true });
    await expect(confirm).toBeDisabled();
    expect(confirmations).toBe(0);
    await pair.getByRole('checkbox', { name: 'Mira' }).check();
    await pair.getByRole('checkbox', { name: 'Bram' }).check();
    await confirm.click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();
    await tab.click();
    await expect(page.getByLabel('Saved spell receipt').first()).toContainText('healed both targets');
    expect(confirmations).toBe(1);
  });
}
