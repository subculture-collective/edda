import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Elementals weapon attack chooses type and recovers its receipt at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'martial-attack', entry_id: 'staff+elemental-fire' };
    let saved: { action_id: string; narrative: string } | null = null;
    let confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: 'druid-9-features-isolated-fixture', concentration: { id: 'cast', spell: 'conjure-minor-elementals', started_at: 1, expires_at: 601 }, capabilities: [] } } }));
    await page.route('**/api/v1/campaigns/alpha/character/inventory', route => route.fulfill({ json: [{ id: 'staff', campaign_id: 'alpha', player_character_id: 'hero', name: 'Quarterstaff', description: '', rarity: 'common', item_type: 'weapon', properties: { srd521_id: 'staff' }, equipped: true, quantity: 1 }] }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      expect(params.get('kind')).toBe(intent.kind);
      expect(params.get('entry_id')).toBe(intent.entry_id);
      return route.fulfill({ json: { intent, rules_version: 'srd-5.2.1', expected_revision: 'scoped-elementals', available: true, targets: [{ id: 'wolf', label: 'Known wolf', distance_feet: 5, reach_feet: 5 }], options: ['A hit deals an extra 3d8 fire damage.'], costs: [{ resource_id: 'attack-action', amount: 1 }], cost_status: 'encounter', source_ids: [] } });
    });
    let restored = false;
    await page.route('**/api/v1/campaigns/alpha/action?*', route => {
      if (saved) {
        expect(new URL(route.request().url()).searchParams.get('action_id')).toBe(saved.action_id);
        restored = true;
      }
      return route.fulfill({ json: saved ? { result: { ...saved, turn_number: 3, combat_active: false, state_changes: [], resolution_events: [] } } : null });
    });
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      expect(request.target_id).toBe('wolf');
      confirmations += 1;
      saved = { action_id: request.action_id, narrative: 'Conjure Minor Elementals adds 15 fire.' };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    await page.getByRole('combobox', { name: 'Elementals', exact: true }).selectOption('staff');
    await page.getByLabel('Elemental damage type').selectOption('fire');
    await page.getByRole('button', { name: 'Preview Elementals attack', exact: true }).click();
    await page.getByRole('button', { name: 'Cancel Elementals attack' }).click();
    expect(confirmations).toBe(0);
    await page.getByRole('button', { name: 'Preview Elementals attack', exact: true }).click();
    const confirm = page.getByRole('button', { name: 'Confirm Elementals attack', exact: true });
    await expect(confirm).toBeDisabled();
    await page.getByLabel('Elementals target').selectOption('wolf');
    expect(confirmations).toBe(0);
    await confirm.click();
    await expect(page.getByText(/Could not confirm delivery/)).toBeVisible();
    await page.reload();
    await tab.click();
    await expect.poll(() => restored).toBe(true);
    expect(confirmations).toBe(1);
    await expect(page.getByLabel('Saved Elementals receipt')).toContainText('15 fire');
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
