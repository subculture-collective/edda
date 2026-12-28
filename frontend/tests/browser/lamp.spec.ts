import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const [slug, label] of [["lamp", "Lamp"], ["candle", "Candle"], ["torch", "Torch"], ["lantern-hooded","Hooded Lantern"],["lantern-bullseye","Bullseye Lantern"],["lantern-of-revealing","Lantern of Revealing"]]) for (const width of [1440, 390]) {
  test(`${label} ignition cancel and reconnect at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'item-use', entry_id: slug + ":lamp-ignite" };
    await page.route('**/api/v1/campaigns/alpha/character/inventory', route => route.fulfill({ json: [
      { id: slug, name: label, item_type: 'misc', rarity: 'common', description: label, campaign_id: 'alpha', player_character_id: 'hero', quantity: 1, equipped: false, properties: { srd521_id: slug } },
    ] }));
    let confirmations = 0;
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, prone: false },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const query = new URL(route.request().url()).searchParams;
      if(query.get('entry_id')!==intent.entry_id) return route.fulfill({json:{available:false,reason:'Other preview unavailable in fixture'}});
      expect(query.get('kind')).toBe(intent.kind);
      expect(query.get('entry_id')).toBe(intent.entry_id);
      return route.fulfill({ json: { ...startingEquipmentPreview(), intent, targets: [], options: [`Light the exposed ${label} fuel with the Tinderbox as a Bonus Action.`], costs: [], source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      expect(request.target_ids).toBeUndefined();
      confirmations++;
      saved = { action_id: request.action_id, turn_number: 4, narrative: `The ${label} is lit.`, combat_active: true, state_changes: [], resolution_events: [] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    const open = page.getByRole('button', { name: `Preview lamp ignite ${label}` });
    await open.click();
    await expect(page.getByText(`Light the exposed ${label} fuel with the Tinderbox as a Bonus Action.`)).toBeVisible();
    await page.getByText('Cancel lamp').click();
    expect(confirmations).toBe(0);
    await open.click();
    await page.getByText('Confirm lamp').click();
    await expect(page.getByText('Retry lamp')).toBeVisible();
    await page.reload();
    await tab.click();
    await expect(page.getByRole('region', { name: 'Saved lamp result' })).toContainText(`The ${label} is lit.`);
    expect(confirmations).toBe(1);
  });
}
