import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`control Riding Horse, cancel and reconnect at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'combat-mount', entry_id: 'ride' };
    let confirmations = 0;
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, prone: false },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const query = new URL(route.request().url()).searchParams;
      expect(query.get('kind')).toBe(intent.kind);
      expect(query.get('entry_id')).toBe('ride');
      return route.fulfill({ json: { ...startingEquipmentPreview(), intent, options: ['Mount and control the Riding Horse.'], costs: [], source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      confirmations++;
      saved = { action_id: request.action_id, turn_number: 4, narrative: 'Mounted the Riding Horse.', combat_active: true, state_changes: [], resolution_events: [] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    const menu = page.getByLabel('Character action');
    const preview = async () => {
      await menu.selectOption('combat-mount:ride');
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
    await expect(page.getByRole('region', { name: 'Saved action result' })).toContainText('Mounted the Riding Horse.');
    expect(confirmations).toBe(1);
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
