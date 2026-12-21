import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const root = '**/api/v1/campaigns/alpha';
const actor = '11111111-1111-4111-8111-111111111111';
const origin = '22222222-2222-4222-8222-222222222222';
const destination = '33333333-3333-4333-8333-333333333333';
const other = '44444444-4444-4444-8444-444444444444';
const wood = { id: destination, name: 'Wood' };
const bridge = { id: other, name: 'Bridge' };

for (const width of [390, 1440]) {
  test(`requires the reviewed current origin and known route again at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let next: 'moved' | 'foreign' | 'missing' | 'renamed' | 'reordered' | undefined;
    const operations: string[] = [];
    let writes = 0;
    await page.route(root, route => route.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1' } }));
    await page.route(root + '/character', route => route.fulfill({ json: {
      ...character(), id: actor, current_location_id: origin, rules_version: 'srd-5.2.1', sheet: fixture.sheet,
    } }));
    await page.route(root + '/character/action-preview?*', route => route.fulfill({ json: { available: false } }));
    await page.route(root + '/rulings/scene?*', route => {
      const mode = next;
      next = undefined;
      operations.push('scene-' + (mode ?? 'normal'));
      expect(route.request().headers().authorization).toBe('Bearer fixture-token');
      expect(new URL(route.request().url()).searchParams.toString()).toBe('actor_id=' + actor);
      return route.fulfill({ json: {
        actor_id: mode === 'foreign' ? other : actor, name: 'Mira', location_id: mode === 'moved' ? other : origin,
        exits: mode === 'missing' ? [bridge] : mode === 'renamed' ? [{ ...wood, name: 'Other clearing' }, bridge]
          : mode === 'reordered' ? [bridge, wood] : [wood, bridge],
      } });
    });
    await page.route(root + '/locations/**', route => {
      operations.push('route');
      writes++;
      expect(route.request().headers().authorization).toBe('Bearer fixture-token');
      expect(route.request().method()).toBe('PUT');
      expect(new URL(route.request().url()).pathname.endsWith('/locations/' + origin + '/routes/' + destination)).toBe(true);
      expect(route.request().postDataJSON()).toEqual({ profile: 'travel-route-v1', distance_feet: 5280, terrain: 'forest', good_road: false });
      return route.fulfill({ json: { id: 'saved' } });
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByRole('button', { name: 'GM rulings', exact: true }).click();
    const panel = page.getByRole('region', { name: 'GM rulings', exact: true });
    const confirm = panel.getByRole('button', { name: 'Confirm ruling' });
    const review = async () => {
      await panel.getByLabel('Ruling for Mira').selectOption('route');
      await panel.getByLabel('Destination').selectOption(destination);
      await panel.getByRole('combobox', { name: 'Terrain', exact: true }).selectOption('forest');
      await panel.getByLabel('Good road').selectOption('no');
      await panel.getByLabel('Distance in feet').fill('5280');
      await panel.getByRole('button', { name: 'Review ruling' }).click();
      await expect(panel).toContainText('Set the route to Wood');
    };
    for (const stale of ['moved', 'foreign', 'missing', 'renamed'] as const) {
      await review();
      next = stale;
      await confirm.click();
      await expect(panel.getByText('No route ruling was sent.', { exact: false })).toBeVisible();
      expect(writes).toBe(0);
      expect(operations).toContain('scene-' + stale);
    }
    await review();
    next = 'reordered';
    await confirm.click();
    await expect(panel.getByText('Ruling recorded.', { exact: true })).toBeVisible();
    expect(writes).toBe(1);
    expect(operations[operations.indexOf('route') - 1]).toBe('scene-reordered');
    expect(game.actions).toEqual([]);
  });
}
