import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Magic Aura confirms the authorized touch and recovers its receipt at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    const entry = 'arcanists-magic-aura';
    const mode = 'appear-transmutation';
    const intent = { actor_id: 'hero', kind: 'spell-cast', entry_id: entry + ':' + mode, slot_level: 2 };
    const label = 'Arcanist’s Magic Aura';
    const spells = [{ id: entry, label, known: true, prepared: true, playable: true, components: ['verbal', 'somatic', 'material'], components_available: true, source_id: 'spell', slot_levels: [2], choices: [{ id: mode, label: "Object: appear to be transmutation" }] }];
    let saved: unknown = null;
    let confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, spellcasting: { ability: 'intelligence', modifier: { value: 4, derivation: [] }, spells }, resources: [], capabilities: [] },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      expect(params.get('entry_id')).toBe(intent.entry_id);
      expect(params.get('slot_level')).toBe('2');
      return route.fulfill({ json: {
        intent, rules_version: 'srd-5.2.1', expected_revision: 'aura-touch', available: true,
        targets: [{ id: 'jar', label: 'Rain jar (object)' }], options: ['Touch the authorized unattended object.'],
        costs: [{ resource_id: 'magic-action', amount: 1 }, { resource_id: 'spell-slot-2', amount: 1 }], cost_status: 'fixture-only', source_ids: [],
      } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const req = route.request().postDataJSON();
      expect(req.intent).toEqual(intent);
      expect(req.target_id).toBe('jar');
      confirmations++;
      const reason = 'Rain jar carries the illusion until dispelled.';
      saved = { action_id: req.action_id, turn_number: 30, narrative: reason, combat_active: false, state_changes: [], resolution_events: [
        { type: 'srd_spell_cohort', label, outcome: reason, details: { receipt: { ...intent, spell: entry, label, slots_before: 3, slots_after: 2, time_before: 0, time_after: 0, results: [{ target: 'Rain jar', outcome: 'carries the illusion until dispelled' }], reason, source_ids: [] } } },
      ] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    await page.getByLabel('Character action').selectOption('spell-cast:' + entry);
    await page.getByLabel('Spell option').selectOption(mode);
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    const target = page.getByLabel('Spell target');
    const confirm = page.getByRole('button', { name: 'Confirm action', exact: true });
    await target.selectOption('jar');
    await target.selectOption('');
    await expect(confirm).toBeDisabled();
    expect(confirmations).toBe(0);
    await target.selectOption('jar');
    await confirm.click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();
    await tab.click();
    await expect(page.getByLabel('Saved spell receipt').first()).toContainText('illusion until dispelled');
    expect(confirmations).toBe(1);
  });
}
