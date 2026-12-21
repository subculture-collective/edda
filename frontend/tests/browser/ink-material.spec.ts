import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const root = '**/api/v1/campaigns/alpha';
const actor = '11111111-1111-4111-8111-111111111111';
const otherActor = '22222222-2222-4222-8222-222222222222';
const id = '33333333-3333-4333-8333-333333333333';
const ink = 'srd-5.2.1:content/items/ink/variant/standard';
const kind = 'raw-material-availability';
const base = { id, actor_id: actor, product: ink, kind, procedure: 'nonmagical-crafting', disclosed: false };
const openSheet = {
  ...character(), id: actor, rules_version: 'srd-5.2.1',
  sheet: { ...fixture.sheet, scope: 'cleric-1-cure-wounds-self-fixture', crafting: {
    day: 1, options: [{ product: ink, name: 'Ink', cost_cp: 500, days: 1 }], projects: [], assistants: [],
  } },
};

for (const width of [390, 1440]) {
  test(`reviews and safely checks an exact Ink material ruling at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let prior: 'none' | 'yes' | 'no' = 'no';
    let reads = 0;
    const posts: unknown[] = [];
    await page.route(root, route => route.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1' } }));
    await page.route(root + '/character', route => route.fulfill({ json: openSheet }));
    await page.route(root + '/character/action-preview?*', route => route.fulfill({ json: { available: false } }));
    await page.route(root + '/rulings/scene?*', route => route.fulfill({ json: { actor_id: actor, name: 'Mira', location_id: null, exits: [] } }));
    await page.route(root + '/crafting/rulings', route => {
      const request = route.request();
      expect(request.headers().authorization).toBe('Bearer fixture-token');
      if (request.method() === 'GET') {
        reads++;
        const unrelated = [
          { ...base, actor_id: otherActor, status: 'open', value: true, gm_user_id: 'private-other-gm' },
          { ...base, status: 'used', value: true, project_id: 'private-prior-project' },
          { ...base, kind: 'day-count', status: 'open', value: 3 },
        ];
        return route.fulfill({ json: [...unrelated, ...(prior === 'none' ? [] : [{ ...base, status: 'open', value: prior === 'yes' }])] });
      }
      expect(request.method()).toBe('POST');
      posts.push(request.postDataJSON());
      expect(prior).toBe('none');
      prior = 'yes';
      return width === 390 ? route.abort('failed') : route.fulfill({ json: { ...base, status: 'open', value: true } });
    });

    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByRole('button', { name: 'GM rulings', exact: true }).click();
    expect(reads).toBe(0);
    await page.getByRole('button', { name: 'Ink crafting materials', exact: true }).click();
    const panel = page.getByRole('region', { name: 'Ink material availability' });
    await expect(panel).toContainText('This ruling does not confirm tool ownership, tool proficiency, or readiness to craft.');
    const check = panel.getByRole('button', { name: 'Check saved Ink ruling' });
    const review = panel.getByRole('button', { name: 'Review Ink material ruling' });
    const confirm = panel.getByRole('button', { name: 'Confirm Ink material ruling' });
    await expect(panel).toContainText('This control cannot replace it');
    await expect(review).toHaveCount(0);
    expect(posts).toEqual([]);
    prior = 'none';
    await check.click();
    await review.click();
    await expect(panel).toContainText('This will be a private GM ruling');
    await panel.getByRole('button', { name: 'Cancel Ink material ruling' }).click();
    expect(posts).toEqual([]);
    await review.click();
    prior = 'yes';
    await confirm.click();
    await expect(panel).toContainText('Another Ink ruling is already open. No new ruling was submitted.');
    expect(posts).toEqual([]);
    prior = 'none';
    await check.click();
    await review.click();
    await confirm.click();
    if (width === 390) {
      await expect(panel.getByRole('alert')).toContainText('Delivery was not confirmed');
      await expect(review).toHaveCount(0);
      await check.click();
    } else {
      await expect(panel).toContainText('Ink material ruling recorded. Nothing was spent or crafted.');
    }
    await expect(panel).toContainText('An open ruling says materials are available');
    await expect(review).toHaveCount(0);
    await expect(panel).not.toContainText('private-other-gm');
    await expect(panel).not.toContainText('private-prior-project');
    expect(posts).toEqual([{ actor_id: actor, product: ink, kind, value: true, disclosed: false }]);
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}

test('does not query private Ink rulings as a non-owner', async ({ page, game }) => {
  expect(game.requests).toEqual([]);
  let calls = 0;
  await page.route(root, route => route.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1', created_by: otherActor } }));
  await page.route(root + '/character', route => route.fulfill({ json: openSheet }));
  await page.route(root + '/character/action-preview?*', route => route.fulfill({ json: { available: false } }));
  await page.route(root + '/crafting/rulings', route => {
    calls++;
    return route.fulfill({ status: 404, json: { error: 'no access' } });
  });
  await signIn(page);
  await page.goto('/play/alpha');
  await page.getByRole('tab', { name: 'Character', exact: true }).click();
  await expect(page.getByLabel('Crafting', { exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: 'GM rulings', exact: true })).toHaveCount(0);
  expect(calls).toBe(0);
});
