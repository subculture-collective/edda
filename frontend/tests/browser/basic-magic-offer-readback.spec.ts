import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const root = '**/api/v1/campaigns/alpha';
const actor = '11111111-1111-4111-8111-111111111111';
const scene = '22222222-2222-4222-8222-222222222222';
const moved = '33333333-3333-4333-8333-333333333333';
const offer = '44444444-4444-4444-8444-444444444444';
const replacement = '55555555-5555-4555-8555-555555555555';
const identity = 'srd-5.2.1:content/items/potion-of-healing/variant/basic';

for (const width of [390, 1440]) {
  test(`reads exact current basic magic offer without writing at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let location = scene, state: 'active' | 'inactive' | 'stale' | 'lost' | 'replaced' = 'active';
    const readLocations: string[] = [], writes: string[] = [];
    await page.route(root, route => route.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1' } }));
    await page.route(root + '/character', route => route.fulfill({ json: {
      ...character(), id: actor, current_location_id: scene, rules_version: 'srd-5.2.1', sheet: fixture.sheet,
    } }));
    await page.route(root + '/character/action-preview?*', route => route.fulfill({
      json: { available: false, reason: 'Unrelated character action not offered by this fixture' },
    }));
    await page.route(root + '/rulings/scene?*', route => {
      expect(new URL(route.request().url()).searchParams.toString()).toBe('actor_id=' + actor);
      return route.fulfill({ json: { actor_id: actor, name: 'Mira', location_id: location, exits: [] } });
    });
    await page.route(root + '/economy/**', route => {
      const req = route.request();
      if (req.method() !== 'GET') { writes.push(req.method()); return route.abort(); }
      expect(req.headers().authorization).toBe('Bearer fixture-token');
      const url = new URL(req.url());
      expect(url.pathname.endsWith('/economy/magic-item-offer')).toBe(true);
      const query = Object.fromEntries(url.searchParams);
      expect(query).toEqual({ actor_id: actor, location_id: location, identity,
        direction: state === 'active' ? 'sells' : 'buys' });
      readLocations.push(query.location_id);
      if (state === 'inactive') return route.fulfill({ json: { active: false } });
      if (state === 'stale') {
        location = moved;
        return route.fulfill({ status: 404, json: { error: 'private diagnostic from stale location' } });
      }
      if (state === 'lost') return route.abort('failed');
      return route.fulfill({ json: { active: true, offer_id: state === 'replaced' ? replacement : offer } });
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByRole('button', { name: 'GM rulings', exact: true }).click();
    await page.getByRole('button', { name: 'Check basic magic-item offer' }).click();
    const panel = page.getByRole('region', { name: 'Basic magic-item offer status' });
    const direction = panel.getByLabel('Offer direction');
    const check = panel.getByRole('button', { name: 'Check offer status' });
    await expect(panel).toContainText('Potion of Healing (basic)');
    await check.click();
    await expect(panel.getByRole('status')).toContainText(offer);

    state = 'inactive';
    await direction.selectOption('buys');
    await expect(panel.getByText(offer)).toHaveCount(0);
    await check.click();
    await expect(panel.getByRole('status')).toContainText('No open offer was found');

    state = 'stale';
    await check.click();
    await expect(panel.getByRole('alert')).toContainText('current scene or owner selection is unavailable');
    await expect(panel).not.toContainText('private diagnostic');
    await expect(panel).not.toContainText('No open offer was found');

    state = 'lost';
    await check.click();
    await expect(panel.getByRole('alert')).toContainText('Offer status could not be checked');

    state = 'replaced';
    await check.click();
    await expect(panel.getByRole('status')).toContainText(replacement);
    await expect(panel).not.toContainText('offer was created');
    expect(readLocations).toEqual([scene, scene, scene, moved, moved]);
    expect(writes).toEqual([]);
    expect(game).toBeDefined();
  });
}

for (const width of [390, 1440]) {
  test(`withdraws only the explicitly reviewed exact offer and recovers safely at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const third = '66666666-6666-4666-8666-666666666666';
    const newSceneOffer = '77777777-7777-4777-8777-777777777777';
    let current: string | undefined = offer, location = scene;
    let mode: 'lost' | 'replace' | 'acknowledge' | 'moved' = 'lost';
    const deletes: string[] = [], reads: string[] = [];
    await page.route(root, r => r.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1' } }));
    await page.route(root + '/character', r => r.fulfill({ json: {
      ...character(), id: actor, current_location_id: scene, rules_version: 'srd-5.2.1', sheet: fixture.sheet,
    } }));
    await page.route(root + '/character/action-preview?*', r => r.fulfill({
      json: { available: false, reason: 'Other character action unavailable in this fixture' },
    }));
    await page.route(root + '/rulings/scene?*', r => {
      expect(new URL(r.request().url()).searchParams.toString()).toBe('actor_id=' + actor);
      return r.fulfill({ json: { actor_id: actor, name: 'Mira', location_id: location, exits: [] } });
    });
    await page.route(root + '/economy/**', r => {
      const req = r.request();
      expect(req.headers().authorization).toBe('Bearer fixture-token');
      const url = new URL(req.url());
      const selector = Object.fromEntries(url.searchParams);
      expect(selector).toEqual({ actor_id: actor, location_id: location, identity, direction: 'sells' });
      if (req.method() === 'GET') {
        expect(url.pathname.endsWith('/economy/magic-item-offer')).toBe(true);
        reads.push(selector.location_id);
        return r.fulfill({ json: current ? { active: true, offer_id: current } : { active: false } });
      }
      expect(req.method()).toBe('DELETE');
      const target = url.pathname.split('/').at(-1);
      expect(url.pathname.endsWith('/economy/magic-item-offer/' + current)).toBe(true);
      deletes.push(target!);
      if (mode === 'lost') {
        current = undefined;
        return r.abort('failed');
      }
      if (mode === 'replace') {
        current = third;
        return r.fulfill({ status: 404, json: { error: 'private stale offer' } });
      }
      if (mode === 'moved') {
        location = moved;
        current = newSceneOffer;
        return r.fulfill({ status: 404, json: { error: 'private stale scene' } });
      }
      current = undefined;
      return r.fulfill({ status: 204 });
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByRole('button', { name: 'GM rulings', exact: true }).click();
    await page.getByRole('button', { name: 'Check basic magic-item offer' }).click();
    const panel = page.getByRole('region', { name: 'Basic magic-item offer status' });
    const check = panel.getByRole('button', { name: 'Check offer status' });
    const review = panel.getByRole('button', { name: 'Review withdrawal' });
    const draft = panel.getByRole('group', { name: 'Review exact offer withdrawal' });
    const confirm = draft.getByRole('button', { name: 'Confirm withdrawal' });
    await check.click();
    await review.click();
    await expect(draft).toContainText(offer);
    await expect(draft).toContainText('vendor sells to');
    await draft.getByRole('button', { name: 'Cancel withdrawal' }).click();
    expect(deletes).toEqual([]);
    await review.click();
    await confirm.click();
    await expect(panel.getByText('Withdrawal was not confirmed', { exact: false })).toBeVisible();
    await expect(panel.getByRole('status')).toContainText('No open offer was found');
    await expect(panel).not.toContainText('Withdrawal confirmed');
    expect(deletes).toEqual([offer]);

    current = replacement;
    mode = 'replace';
    await check.click();
    await review.click();
    await expect(draft).toContainText(replacement);
    await confirm.click();
    await expect(panel.getByRole('status')).toContainText(third);
    await expect(draft).toHaveCount(0);
    await expect(panel).not.toContainText('private stale offer');
    expect(deletes).toEqual([offer, replacement]);

    mode = 'acknowledge';
    await review.click();
    await expect(draft).toContainText(third);
    await confirm.click();
    await expect(panel.getByText('Withdrawal confirmed for the reviewed offer.')).toBeVisible();
    await expect(panel.getByRole('status')).toContainText('No open offer was found');
    expect(deletes).toEqual([offer, replacement, third]);

    current = offer;
    mode = 'moved';
    await check.click();
    await review.click();
    await confirm.click();
    await expect(panel.getByText('The current scene or owner selection is unavailable.', { exact: false })).toBeVisible();
    expect(reads).not.toContain(moved);
    await expect(draft).toHaveCount(0);
    await check.click();
    await expect(panel.getByRole('status')).toContainText(newSceneOffer);
    expect(deletes).toEqual([offer, replacement, third, offer]);
    expect(game).toBeDefined();
  });
}
