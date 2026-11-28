import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const targets = [
  { id: 'hero', label: 'Mira (self)' },
  { id: 'bram', label: 'Bram (known creature)', distance_feet: 30, reach_feet: 30 },
  { id: 'guard', label: 'Known guard (known creature)', distance_feet: 5, reach_feet: 30 },
  { id: 'iona', label: 'Iona (known creature)', distance_feet: 10, reach_feet: 30 },
];

for (const width of [1440, 390]) {
  test(`selects three Bless recipients and reconciles a lost response at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let slots = 2, confirmations = 0;
    let saved: unknown = null;
    let concentration: { id: string; spell: string; recipient_ids: string[]; started_at: number; expires_at: number } | undefined;
    const spellcasting = { ability: 'wisdom', modifier: { value: 3, derivation: [] }, spells: [{ id: 'bless', label: 'Bless', known: true, prepared: true, playable: true, components: ['verbal', 'somatic'], components_available: true, slot_levels: [1], source_id: 'spell' }] };
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), hp: 10, max_hp: 10, rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, spellcasting, concentration, resources: [{ id: 'spell-slot-1', label: 'Level 1 spell slots', current: slots, maximum: 2, source_id: 'spell' }], capabilities: [] } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      expect(params.get('entry_id')).toBe('bless');
      expect(params.get('slot_level')).toBe('1');
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'spell-cast', entry_id: 'bless', slot_level: 1 }, rules_version: 'srd-5.2.1', expected_revision: 'bless-fixture', available: true, targets, options: ['Bless; one to three creatures; concentration up to 60 seconds'], costs: [{ resource_id: 'spell-slot-1', amount: 1 }, { resource_id: 'magic-action', amount: 1 }], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      confirmations++;
      expect(request.target_ids).toEqual(['hero', 'bram', 'guard']);
      expect(request.target_id).toBeUndefined();
      slots = 1;
      concentration = { id: request.action_id, spell: 'bless', recipient_ids: request.target_ids, started_at: 28800, expires_at: 28860 };
      const reason = 'Bless on Mira, Bram, Known guard.';
      saved = { action_id: request.action_id, turn_number: 3, narrative: reason, combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_effect', label: 'Caster effects and recovery', outcome: reason, details: { receipt: { rules_version: 'srd-5.2.1', kind: 'spell-cast', reason, after: concentration, time_before: 28800, time_after: 28800, slots_before: 2, slots_after: 1, hp_before: 10, hp_after: 10, hit_dice_before: 1, hit_dice_after: 1, source_ids: [] } } }] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByLabel('Character action').selectOption('spell-cast:bless');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    const confirm = page.getByRole('button', { name: 'Confirm action', exact: true });
    await expect(confirm).toBeDisabled();
    const recipients = page.getByRole('group', { name: 'Bless recipients (one to three)' });
    for (const name of [/Mira \(self\)/, /Bram/, /Known guard/]) await recipients.getByRole('checkbox', { name }).check();
    await expect(recipients.getByRole('checkbox', { name: /Iona/ })).toBeDisabled();
    expect(confirmations).toBe(0); expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await confirm.click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByText('Level 1 spell slots: 1 / 2')).toBeVisible();
    expect(confirmations).toBe(1);
    await expect(page.getByLabel('Concentration and recovery', { exact: true })).toContainText('Bless');
    await expect(page.getByLabel('Concentration and recovery', { exact: true })).toContainText('expires Day 1, 08:01:00');
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
