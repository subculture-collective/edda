import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const path = '**/api/v1/campaigns/alpha';
const id = 'ac088d45-31f2-4652-b187-39e2befc4bc7';
const variant = (item: string, variant: string) => 'srd-5.2.1:content/items/' + item + '/variant/' + variant;
const identity = variant('armor-1-2-or-3', 'plus-1');
const base = variant('plate-armor', 'standard');
const item = { id, name: 'Armor, +1 (Plate Armor)', player_character_id: 'hero', campaign_id: 'alpha',
  item_type: 'armor', rarity: 'rare', quantity: 1, equipped: false, properties: { srd521_item: identity, srd521_base: base } };

for (const width of [390, 1440]) {
  test(`reads an exact owned magic item guide without making an offer at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let eligible = true;
    let badResponse = true;
    let requests = 0;
    let owner = true;
    await page.route(path, route => route.fulfill({ json: {
      ...campaign(), ...(owner ? {} : { created_by: 'different-owner' }), rules_version: 'srd-5.2.1',
    } }));
    await page.route(path + '/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: fixture.sheet,
    } }));
    await page.route(path + '/rulings/scene?*', route => route.fulfill({ json: { actor_id: 'hero', name: 'Mira', location_id: null, exits: [] } }));
    await page.route(path + '/character/action-preview?*', route => route.fulfill({ json: { available: false } }));
    await page.route(path + '/character/inventory', route => {
      expect(route.request().headers().authorization).toBe('Bearer fixture-token');
      return route.fulfill({ json: [
        ...(eligible ? [item] : []),
        { ...item, id: 'other-actor', player_character_id: 'someone-else' },
        { ...item, id: 'other-campaign', campaign_id: 'not-alpha' },
        { ...item, id: 'negative-stock', quantity: 0 },
        { ...item, id: 'by-name-only', properties: {} },
        { ...item, id: 'consumable', item_type: 'consumable', properties: { srd521_item: variant('potion-of-healing', 'greater') } },
      ] });
    });
    await page.route(path + '/economy/**', route => {
      const req = route.request();
      const url = new URL(req.url());
      // Other owner controls read the currently enabled trade policy.
      if (url.pathname.endsWith('/magic-item-policy') && req.method() === 'GET') return route.fulfill({ json: { active: false } });
      expect(req.method()).toBe('GET');
      expect(req.headers().authorization).toBe('Bearer fixture-token');
      expect(url.pathname.endsWith('/economy/magic-item-guide')).toBe(true);
      expect(Object.fromEntries(url.searchParams)).toEqual({ identity, base });
      requests++;
      return route.fulfill({ json: { identity, base: badResponse ? variant('splint-armor', 'standard') : base,
        name: item.name, rarity: 'rare', consumable: false, value_cp: 550000,
        value: '5500 GP (4000 GP for its rarity plus 1500 GP for the Plate Armor)', availability: 'Do not present as live stock.',
      } });
    });
    const open = async () => {
      await page.getByRole('tab', { name: 'Character', exact: true }).click();
      await page.getByRole('button', { name: 'GM rulings', exact: true }).click();
      await page.getByRole('button', { name: 'Magic-item value guide', exact: true }).click();
    };
    await signIn(page);
    await page.goto('/play/alpha');
    await open();
    const panel = page.getByRole('region', { name: 'Owned magic-item value guide', exact: true });
    const picker = panel.getByLabel('Owned magic item');
    const guide = panel.getByRole('region', { name: 'Rules reference value' });
    const lookup = panel.getByRole('button', { name: 'Look up guide value' });
    await expect(picker.locator('option')).toHaveCount(2);
    await expect(lookup).toBeDisabled();
    expect(requests).toBe(0);
    await picker.selectOption(id);
    await lookup.click();
    await expect(panel.getByRole('status')).toContainText('No matching guide value');
    await expect(guide).toHaveCount(0);
    badResponse = false;
    await lookup.click();
    await expect(guide).toContainText('Guide value: 5500 GP');
    await expect(panel).toContainText('It is not an offer, a sale price, or proof that an item is available.');
    await expect(panel).not.toContainText('Do not present as live stock.');
    expect(requests).toBe(2);

    eligible = false;
    await lookup.click();
    await expect(panel.getByRole('status')).toContainText('The selected inventory item could not be confirmed.');
    await expect(guide).toHaveCount(0);
    expect(requests).toBe(2);
    expect(game.actions).toEqual([]);

    owner = false;
    await page.reload();
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByRole('button', { name: 'GM rulings', exact: true })).toHaveCount(0);
    expect(requests).toBe(2);
  });
}
