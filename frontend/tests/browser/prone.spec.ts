import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`drop Prone, cancel and reconnect at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'combat-drop-prone' };
    let confirmations = 0;
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, prone: !!saved },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route =>
      route.fulfill({ json: { ...startingEquipmentPreview(), intent, options: ['Drop Prone without spending an action or movement.'], costs: [], source_ids: [] } }));
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      confirmations++;
      saved = { action_id: request.action_id, turn_number: 4, narrative: 'Dropped Prone.', combat_active: true, state_changes: [], resolution_events: [] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    const menu = page.getByLabel('Character action');
    const preview = async () => {
      await menu.selectOption(intent.kind);
      await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    };
    await preview();
    await page.getByRole('button', { name: 'Cancel movement' }).press('Enter');
    await expect(menu).toBeFocused();
    expect(confirmations).toBe(0);
    await preview();
    await page.getByRole('button', { name: 'Confirm action', exact: true }).press('Enter');
    await expect(page.getByRole('alert').filter({ hasText: 'Could not confirm delivery' })).toBeVisible();
    await page.reload();
    await tab.click();
    await expect(menu.locator('option[value="combat-move"]')).toHaveText('Crawl 5 feet');
    await expect(menu.locator('option[value="combat-drop-prone"]')).toHaveCount(0);
    await expect(menu.locator('option[value="combat-stand"]')).toHaveCount(1);
    expect(confirmations).toBe(1);
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
