import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`a given Cloak of Protection can be worn at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let equipped = false;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: fixture.sheet } }));
    await page.route('**/api/v1/campaigns/alpha/character/inventory', route => route.fulfill({ json: [
      { id: 'cloak', campaign_id: 'alpha', player_character_id: 'hero', name: 'Cloak of Protection', item_type: 'misc', rarity: 'uncommon', description: 'Grey wool, warm to the touch.', quantity: 1, equipped, can_change_armor: true, properties: { srd521_id: 'cloak-of-protection' }, magic_item: { id: 'cloak-of-protection', gives: '+1 to Armor Class and saving throws while you wear it; you must be attuned to it', worn: true, needs_attunement: true } },
      { id: 'sword', campaign_id: 'alpha', player_character_id: 'hero', name: '+1 Longsword', item_type: 'weapon', rarity: 'uncommon', description: '', quantity: 1, equipped: false, can_change_armor: true, properties: { srd521_item: 'srd-5.2.1:content/items/weapon-1-2-or-3/variant/plus-1', srd521_base: 'srd-5.2.1:content/items/longsword/variant/standard' }, magic_item: { id: 'weapon-1-2-or-3', gives: '+1 to attack and damage rolls made with it', held: true } },
    ] }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      const intent = { actor_id: 'hero', kind: params.get('kind'), entry_id: 'cloak' };
      expect(params.get('entry_id')).toBe('cloak');
      return route.fulfill({ json: { intent, rules_version: 'srd-5.2.1', expected_revision: 'worn', available: true, targets: [], options: ['Put on the Cloak of Protection. AC 14 to 14. It takes no time.', "You aren't attuned to it yet, so it gives you nothing until you are: spend a Short Rest attuning to it."], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual({ actor_id: 'hero', kind: 'equipment-equip', entry_id: 'cloak' });
      equipped = true;
      return route.fulfill({ json: { action_id: request.action_id, turn_number: 3, narrative: 'You put on the Cloak of Protection.', combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_equipment', label: 'Equipment change', outcome: 'equipment-equip', details: { receipt: { rules_version: 'srd-5.2.1', kind: 'equipment-equip', item_id: 'cloak', equipment: 'cloak-of-protection', name: 'Cloak of Protection', equipped_before: false, equipped_after: true, ac_before: 14, ac_after: 14, time_before: 28800, time_after: 28800, source_ids: [] } } }] } });
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const card = page.getByRole('article').filter({ hasText: 'Grey wool' });
    await expect(card).toContainText('Magic: +1 to Armor Class and saving throws while you wear it');
    await expect(card).toContainText('You aren’t attuned to it yet.');
    const menu = page.getByLabel('Character action');
    await expect(menu.locator('option[value="equipment-equip:sword"]')).toHaveText('Hold +1 Longsword');
    await expect(menu.locator('option[value="item-attune:cloak"]')).toHaveText('Attune to Cloak of Protection (Short Rest)');
    await expect(menu.locator('option[value="item-use:cloak"]')).toHaveCount(0);
    await menu.selectOption({ label: 'Put on Cloak of Protection' });
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByText(/spend a Short Rest attuning to it/)).toBeVisible();
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByLabel('Saved equipment receipt').first()).toContainText('Cloak of Protection: Equipped.');
    await expect(menu.locator('option[value="equipment-remove:cloak"]')).toHaveText('Take off Cloak of Protection');
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
