import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const root = '**/api/v1/campaigns/alpha';
const actor = '11111111-1111-4111-8111-111111111111';
const otherActor = '22222222-2222-4222-8222-222222222222';
const book = '33333333-3333-4333-8333-333333333333';
const purchase = '44444444-4444-4444-8444-444444444444';
const listing = 'srd-5.2.1:content/items/book/variant/standard';
const purchased = {
  id: book, player_character_id: actor, campaign_id: 'alpha', name: 'Field Guide', description: '',
  item_type: 'misc', rarity: 'common', equipped: false, quantity: 1,
  properties: { srd521_item: listing, srd521_acquisition: { kind: 'purchase', receipt: purchase, price_cp: 2500 } },
};

for (const width of [390, 1440]) {
  test(`authorizes one exact purchased Book on the Web at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    await page.route(root, route => route.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1' } }));
    await page.route(root + '/character', route => route.fulfill({ json: {
      ...character(), id: actor, rules_version: 'srd-5.2.1', sheet: fixture.sheet,
    } }));
    await page.route(root + '/rulings/scene?*', route => route.fulfill({ json: { actor_id: actor, name: 'Mira', location_id: null, exits: [] } }));
    await page.route(root + '/character/action-preview?*', route => route.fulfill({ json: { available: false } }));
    let owns = true;
    let consult = false;
    let stale = false;
    let hasPrior = false;
    let reviewReads = 0;
    let legacyWrites = 0;
    const precondition = 'B'.repeat(43);
    const requests: unknown[] = [];
    await page.route(root + '/character/inventory', route => {
      expect(route.request().headers().authorization).toBe('Bearer fixture-token');
      return route.fulfill({ json: [
        ...(owns ? [{ ...purchased, can_consult: consult }] : []),
        { ...purchased, id: '55555555-5555-4555-8555-555555555555', name: 'Different owner', player_character_id: otherActor },
        { ...purchased, id: '66666666-6666-4666-8666-666666666666', name: 'Unverified acquisition', properties: { srd521_item: listing } },
        { ...purchased, id: '77777777-7777-4777-8777-777777777777', name: 'Mismatched identity', properties: { ...purchased.properties, srd521_item: 'other' } },
      ] });
    });
    await page.route(root + '/character/book-check', route => {
      legacyWrites++;
      return route.fulfill({ status: 500 });
    });
    await page.route(root + '/character/book-study-review**', route => {
      expect(route.request().headers().authorization).toBe('Bearer fixture-token');
      if (route.request().method() === 'GET') {
        reviewReads++;
        expect(Object.fromEntries(new URL(route.request().url()).searchParams)).toEqual({ actor_id: actor, item_id: book });
        return route.fulfill({ json: { precondition, replaces: hasPrior } });
      }
      expect(route.request().method()).toBe('POST');
      requests.push(route.request().postDataJSON());
      if (stale) return route.fulfill({ status: 409, json: { error: 'Review changed' } });
      consult = true;
      return width === 390 ? route.abort('failed') : route.fulfill({ status: 204 });
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByRole('button', { name: 'GM rulings', exact: true }).click();
    await page.getByRole('button', { name: 'Book Study ruling', exact: true }).click();
    const panel = page.getByRole('region', { name: 'Purchased Book Study ruling' });
    const picker = panel.getByRole('combobox', { name: 'Purchased Book', exact: true });
    const review = panel.getByRole('button', { name: 'Review Book Study ruling' });
    const confirm = panel.getByRole('button', { name: 'Confirm Book Study ruling' });
    const choose = async () => {
      await picker.selectOption(book);
      await panel.getByLabel('Public topic and matching subject').fill('forest-plants');
      await panel.getByRole('combobox', { name: 'Intelligence skill', exact: true }).selectOption('nature');
      await panel.getByLabel('Public DC').fill('16');
      await panel.getByRole('checkbox', { name: /verified this Book/ }).check();
      await review.click();
      await expect(confirm).toBeVisible();
    };
    await expect(picker.locator('option')).toHaveCount(2);
    await expect(panel).not.toContainText(purchase);
    await expect(panel).toContainText('Review shows whether confirmation would replace a pending Book ruling');
    await choose();
    await expect(panel).toContainText('There is no pending Book ruling for this character.');
    await panel.getByRole('button', { name: 'Cancel Book Study ruling' }).click();
    expect(requests).toEqual([]);
    hasPrior = true;
    await choose();
    await expect(panel).toContainText('forest-plants for one Intelligence (nature) check, DC 16');
    await expect(panel).toContainText('Confirming replaces the currently pending Book ruling for this character');
    await expect(panel).toContainText('Published history will include that topic, skill and DC');
    if (width === 1440) {
      owns = false;
      await confirm.click();
      await expect(panel).toContainText('No ruling was submitted');
      expect(requests).toEqual([]);
      owns = true;
      await page.getByRole('button', { name: 'Book Study ruling', exact: true }).click();
      await page.getByRole('button', { name: 'Book Study ruling', exact: true }).click();
      await choose();
      stale = true;
      const readsBeforeConflict = reviewReads;
      await confirm.click();
      await expect(panel).toContainText('review is no longer current');
      await expect(confirm).toHaveCount(0);
      expect(reviewReads).toBe(readsBeforeConflict);
      expect(requests).toHaveLength(1);
      stale = false;
      hasPrior = false;
      await choose();
    }
    await confirm.click();
    if (width === 390) {
      await expect(panel).toContainText('Delivery was not confirmed');
      await expect(review).toHaveCount(0);
      await panel.getByRole('button', { name: 'Check current Consult availability' }).click();
      await expect(panel).toContainText('That does not confirm which ruling request was saved. Nothing was sent again.');
    } else {
      await expect(panel).toContainText('Book Study ruling recorded. No check was rolled.');
    }
    expect(requests).toHaveLength(width === 1440 ? 2 : 1);
    for (const request of requests) expect(request).toEqual({
      actor_id: actor, item_id: book, subject: 'forest-plants', topic: 'forest-plants',
      skill: 'nature', dc: 16, accurate: true, nonfiction: true, precondition,
    });
    expect(legacyWrites).toBe(0);
    await expect(panel).not.toContainText(precondition);
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
