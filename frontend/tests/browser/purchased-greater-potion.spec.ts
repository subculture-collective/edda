import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const root = '**/api/v1/campaigns/alpha';
const owned = '11111111-1111-4111-8111-111111111111';
const identity = 'srd-5.2.1:content/items/potion-of-healing/variant/greater';
const item = { id: owned, player_character_id: 'hero', campaign_id: 'alpha', name: 'Potion of Healing (greater)',
  item_type: 'consumable', rarity: 'uncommon', quantity: 1, equipped: false, properties: { srd521_item: identity } };
const intent = { actor_id: 'hero', kind: 'item-use', entry_id: owned + ':drink-greater-potion' };
const revision = 'purchased-greater-potion-v1:' + 'c'.repeat(64);

for (const width of [390, 1440]) {
  test(`previews exact purchased Greater Potion self-use and recovers one receipt at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let allowed = false;
    let confirmations = 0;
    let receiptID: string | undefined;
    let saved: unknown;
    await page.route(root + '/character', route => route.fulfill({ json: {
      ...character(), hp: saved ? 12 : 4, max_hp: 12, rules_version: 'srd-5.2.1',
      sheet: { ...fixture.sheet, hp: { value: saved ? 12 : 4, derivation: [] } },
    } }));
    await page.route(root + '/character/inventory', route => route.fulfill({ json: [
      ...(!saved ? [item] : []),
      { ...item, id: '22222222-2222-4222-8222-222222222222', player_character_id: 'another' },
      { ...item, id: '33333333-3333-4333-8333-333333333333', properties: {} },
      { ...item, id: '44444444-4444-4444-8444-444444444444', rarity: 'common' },
      { ...item, id: '55555555-5555-4555-8555-555555555555', quantity: 2 },
    ] }));
    await page.route(root + '/character/action-preview?*', route => {
      const params = Object.fromEntries(new URL(route.request().url()).searchParams);
      if (params.kind !== 'item-use') return route.fulfill({ json: { available: false } });
      expect(route.request().headers().authorization).toBe('Bearer fixture-token');
      expect(params).toEqual(intent);
      return route.fulfill({ json: { intent, available: allowed, expected_revision: allowed ? revision : '',
        reason: allowed ? '' : 'Choose a verified purchased Greater Potion of Healing in your accessible carried inventory.',
        rules_version: 'srd-5.2.1', source_ids: [identity], targets: [], costs: [],
        options: allowed ? ['Outside encounters only: drink your purchased Greater Potion of Healing as a Bonus Action. Roll 4d4 + 4 and consume the potion.'] : [],
      } });
    });
    await page.route(root + '/action/confirm', route => {
      expect(route.request().headers().authorization).toBe('Bearer fixture-token');
      const request = route.request().postDataJSON();
      expect(request).toEqual({ action_id: expect.stringMatching(/^[0-9a-f-]{36}$/), expected_revision: revision, intent });
      confirmations++;
      receiptID = request.action_id;
      saved = { action_id: receiptID, turn_number: 4, narrative: 'Mira drinks a Greater Potion of Healing: regains 8 HP (4 to 12). One potion consumed.',
        state_changes: [], resolution_events: [], combat_active: false };
      return route.abort('failed');
    });
    await page.route(root + '/action?*', route => {
      if (saved) expect(new URL(route.request().url()).searchParams.get('action_id')).toBe(receiptID);
      return route.fulfill({ json: saved ? { result: saved } : null });
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const characterTab = page.getByRole('tab', { name: 'Character', exact: true });
    await characterTab.click();
    const panel = page.getByRole('region', { name: 'Greater Potion of Healing', exact: true });
    const preview = panel.getByRole('button', { name: /Preview greater potion/ });
    const confirm = panel.getByRole('button', { name: 'Confirm greater potion' });
    await expect(preview).toHaveCount(1);
    await preview.click();
    await expect(panel).toContainText('Choose a verified purchased Greater Potion');
    await expect(confirm).toHaveCount(0);
    allowed = true;
    await preview.click();
    await expect(panel).toContainText('Outside encounters only');
    await expect(panel.getByRole('combobox')).toHaveCount(0);
    await panel.getByRole('button', { name: 'Cancel greater potion' }).click();
    expect(confirmations).toBe(0);
    await preview.click();
    await confirm.click();
    await expect(panel.getByRole('button', { name: 'Retry greater potion' })).toBeVisible();
    await page.reload();
    await characterTab.click();
    await expect(panel.getByRole('region', { name: 'Saved greater potion result' })).toContainText('One potion consumed.');
    await expect(preview).toHaveCount(0);
    expect(confirmations).toBe(1);
    expect(game.actions).toEqual([]);
  });
}
