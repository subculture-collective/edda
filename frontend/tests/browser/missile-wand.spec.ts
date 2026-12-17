import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`cast from a wand, cancel and reconnect at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'item-use', entry_id: 'wand:missiles-1' };
    await page.route('**/api/v1/campaigns/alpha/character/inventory', route => route.fulfill({ json: [
      { id: 'wand', name: 'Wand of Magic Missiles', item_type: 'misc', rarity: 'uncommon', description: 'A wand.', campaign_id: 'alpha', player_character_id: 'hero', quantity: 1, equipped: true, properties: { srd521_id: 'wand-of-magic-missiles' } },
    ] }));
    let confirmations = 0;
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, prone: false },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const query = new URL(route.request().url()).searchParams;
      expect(query.get('kind')).toBe(intent.kind);
      expect(query.get('entry_id')).toBe(intent.entry_id);
      return route.fulfill({ json: { ...startingEquipmentPreview(), intent, max_targets: 3, targets: [{ id: 'a', label: 'First' }, { id: 'b', label: 'Second' }], options: ['Assign the darts.'], costs: [], source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      expect(request.target_ids).toEqual(['a', 'b', 'a']);
      confirmations++;
      saved = { action_id: request.action_id, turn_number: 4, narrative: 'Three darts hit.', combat_active: true, state_changes: [], resolution_events: [] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    const menu = page.getByLabel('Wand cast');
    const preview = async () => {
      await menu.selectOption('wand:missiles-1');
      await page.getByRole('button', { name: 'Preview cast', exact: true }).click();
    };
    await preview();
    await page.getByRole('button', { name: 'Cancel cast' }).press('Enter');
    await expect(menu).toBeFocused();
    expect(confirmations).toBe(0);
    await preview();
    const confirm = page.getByRole('button', { name: 'Confirm cast', exact: true });
    await page.getByLabel('Dart 1').selectOption('a');
    await expect(confirm).toBeDisabled();
    await page.getByLabel('Dart 2').selectOption('b');
    await page.getByLabel('Dart 3').selectOption('a');
    await confirm.press('Enter');
    await expect(page.getByRole('alert').filter({ hasText: 'Could not confirm delivery' })).toBeVisible();
    await page.reload();
    await tab.click();
    await expect(page.getByRole('region', { name: 'Saved wand result' })).toContainText('Three darts hit.');
    expect(confirmations).toBe(1);
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
