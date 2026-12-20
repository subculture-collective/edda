import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const root = '**/api/v1/campaigns/alpha';
const policyPath = root + '/economy/magic-item-policy';
const first = '11111111-1111-4111-8111-111111111111';
const second = '22222222-2222-4222-8222-222222222222';
const actor = '33333333-3333-4333-8333-333333333333';
const room = '44444444-4444-4444-8444-444444444444';
const offer = '55555555-5555-4555-8555-555555555555';
const secret = 'hidden unrelated record';

for (const width of [390, 1440]) {
  test(`recovers and explicitly reverses the GM trade policy at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let active: string | undefined;
    let reads = 0, writes = 0, disables = 0;
    const withdrawn: string[] = [];
    await page.route(root, r => r.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1' } }));
    await page.route(root + '/character', r => r.fulfill({ json: { ...character(), id: actor, current_location_id: room,
      rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, economy: { offers: [{
        id: offer, direction: 'sells', name: 'Potion of Healing',
        ...(active ? { price_cp: 1200 } : { unavailable: 'The magic-item trade policy is off.' }),
      }] } } } }));
    await page.route(root + '/rulings/scene?*', r => r.fulfill({ json: { actor_id: actor, name: 'Market lane', location_id: room, exits: [] } }));
    await page.route(root + '/character/action-preview?*', r => r.fulfill({ json: { available: false, reason: 'Other preview unavailable' } }));
    await page.route(policyPath, r => {
      expect(r.request().headers().authorization).toBe('Bearer fixture-token');
      if (r.request().method() === 'GET') {
        reads++;
        return r.fulfill({ headers: { 'cache-control': 'no-store' }, json: active ? { active: true, policy_id: active } : { active: false } });
      }
      expect(r.request().method()).toBe('POST');
      expect(r.request().postDataJSON()).toEqual({});
      expect(active).toBeUndefined();
      active = first;
      writes++;
      return width === 390 ? r.abort('failed') : r.fulfill({ json: { id: first, kind: 'magic-item-policy' } });
    });
    await page.route(root + '/economy/records/*', r => {
      expect(r.request().method()).toBe('DELETE');
      expect(r.request().headers().authorization).toBe('Bearer fixture-token');
      const id = new URL(r.request().url()).pathname.split('/').at(-1);
      expect(id).toBe(active);
      expect(id).toBe(second);
      withdrawn.push(id!);
      active = undefined;
      disables++;
      return width === 1440 ? r.abort('failed') : r.fulfill({ status: 204, body: '' });
    });

    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    const tools = page.getByRole('button', { name: 'GM rulings', exact: true });
    const policy = page.getByRole('button', { name: 'Magic-item trade policy', exact: true });
    const panel = page.getByRole('region', { name: 'GM magic-item trade policy' });
    const buy = page.getByLabel('Character action').locator('option[value="trade-buy:' + offer + '"]');
    const reopen = async () => {
      await tab.click();
      await tools.click();
      await policy.click();
    };
    const enable = panel.getByRole('button', { name: 'Review turning on magic-item trade' });
    const disable = panel.getByRole('button', { name: 'Review turning off magic-item trade' });
    const confirm = panel.getByRole('button', { name: 'Confirm magic-item trade policy' });
    const cancel = panel.getByRole('button', { name: 'Cancel policy change' });
    await tab.click();
    await tools.click();
    expect(reads).toBe(0);
    await policy.click();
    await expect(panel.getByRole('status')).toContainText('off');
    await enable.click();
    await expect(panel.getByText('Turn on buying and selling magic items for the whole campaign.')).toBeVisible();
    await cancel.click();
    expect(writes).toBe(0);
    await enable.click();
    await confirm.click();
    if (width === 390) await expect(panel.getByRole('alert')).toContainText('Delivery was not confirmed');
    await expect(panel.getByRole('status')).toContainText('on');
    await expect(buy).toContainText('Potion of Healing');
    await expect(buy).toContainText('12 GP');
    expect(writes).toBe(1);
    expect(reads).toBeGreaterThanOrEqual(3);

    await page.reload();
    await reopen();
    await expect(panel.getByRole('status')).toContainText('on');
    await disable.click();
    active = second; // Another authorized owner session replaced the policy while confirmation was open.
    await confirm.click();
    await expect(panel.getByRole('alert')).toContainText('The policy changed.');
    expect(disables).toBe(0);
    await disable.click();
    await expect(panel.getByText('Turn off buying and selling magic items for the whole campaign.')).toBeVisible();
    await confirm.click();
    if (width === 1440) await expect(panel.getByRole('alert')).toContainText('Delivery was not confirmed');
    await expect(panel.getByRole('status')).toContainText('off');
    expect(disables).toBe(1);
    expect(withdrawn).toEqual([second]);
    await page.reload();
    await reopen();
    await expect(panel.getByRole('status')).toContainText('off');
    expect(writes).toBe(1);
    expect(disables).toBe(1);
    expect(game.actions).toEqual([]);
    await expect(panel).not.toContainText(first);
    await expect(panel).not.toContainText(second);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}

for (const state of ['foreign-campaign', 'denied', 'missing-id'] as const) {
  test(`keeps policy control fail-closed: ${state}`, async ({ page, game }) => {
    expect(game.actions).toEqual([]);
    let reads = 0;
    await page.route(root, r => r.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1',
      ...(state === 'foreign-campaign' ? { created_by: 'other-owner' } : {}) } }));
    await page.route(root + '/character', r => r.fulfill({ json: { ...character(), id: actor, rules_version: 'srd-5.2.1', sheet: fixture.sheet } }));
    await page.route(root + '/rulings/scene?*', r => r.fulfill({ json: { actor_id: actor, name: 'Market lane', location_id: room, exits: [] } }));
    await page.route(root + '/character/action-preview?*', r => r.fulfill({ json: { available: false, reason: 'Other preview unavailable' } }));
    await page.route(policyPath, r => {
      expect(r.request().method()).toBe('GET');
      reads++;
      return state === 'denied' ? r.fulfill({ status: 404, json: { error: secret } }) : r.fulfill({ json: { active: true } });
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const tools = page.getByRole('button', { name: 'GM rulings', exact: true });
    if (state === 'foreign-campaign') {
      await expect(tools).toHaveCount(0);
      expect(reads).toBe(0);
      return;
    }
    await tools.click();
    await page.getByRole('button', { name: 'Magic-item trade policy', exact: true }).click();
    const panel = page.getByRole('region', { name: 'GM magic-item trade policy' });
    await expect(panel.getByRole('alert')).toContainText('No changes are available.');
    await expect(panel.getByRole('button', { name: /Review turning/ })).toHaveCount(0);
    await expect(panel).not.toContainText(secret);
    expect(reads).toBe(1);
  });
}
