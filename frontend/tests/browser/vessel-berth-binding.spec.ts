import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const root = '**/api/v1/campaigns/alpha';
const actor = '11111111-1111-4111-8111-111111111111';
const scene = '22222222-2222-4222-8222-222222222222';
const moved = '33333333-3333-4333-8333-333333333333';
const vessel = '44444444-4444-4444-8444-444444444444';
const party = '55555555-5555-4555-8555-555555555555';
const atSea = '66666666-6666-4666-8666-666666666666';

for (const width of [390, 1440]) {
  test(`records only the explicit current owned berth location at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let location = scene;
    let revision = 7;
    let mode: 'eligible' | 'bound' | 'neutral' | 'foreign' | 'mismatched' = 'eligible';
    let lose = true;
    const operations: string[] = [];
    const operands = () => ({ actor_id: actor, location_id: location, vessel_revision: revision });
    const row = { row: 'Sailing Ship', hit_points: 300, hit_points_maximum: 300, berth: 'berthed' };
    await page.route(root, route => route.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1' } }));
    await page.route(root + '/character', route => route.fulfill({ json: {
      ...character(), id: actor, current_location_id: location, rules_version: 'srd-5.2.1',
      sheet: { ...fixture.sheet, transports: { animals: [], vehicles: [], gear: [], vessels: [
        { ...row, id: vessel, name: 'The Lantern' },
        { ...row, id: party, name: 'Party Vessel', party: true },
        { ...row, id: atSea, name: 'Vessel at Sea', berth: 'at-sea' },
      ] } },
    } }));
    await page.route(root + '/character/action-preview?*', route => route.fulfill({ json: { available: false } }));
    await page.route(root + '/rulings/scene?*', route => {
      expect(new URL(route.request().url()).searchParams.toString()).toBe('actor_id=' + actor);
      return route.fulfill({ json: { actor_id: actor, location_id: location, name: 'Mira', exits: [] } });
    });
    await page.route(root + '/transport/vessels/**', route => {
      const req = route.request();
      const requestURL = new URL(req.url());
      expect(requestURL.pathname.endsWith('/' + vessel + '/berth-location')).toBe(true);
      expect(req.headers().authorization).toBe('Bearer fixture-token');
      operations.push(req.method());
      if (req.method() === 'GET') {
        expect(requestURL.searchParams.toString()).toBe('actor_id=' + actor);
        if (mode === 'neutral') return route.fulfill({ json: { binding: null } });
        if (mode === 'foreign') return route.fulfill({ status: 404, json: { error: 'private undisclosed vessel' } });
        return route.fulfill({ json: { vessel_id: mode === 'mismatched' ? atSea : vessel, vessel_name: 'The Lantern (Sailing Ship)', actor_id: actor, current_scene_id: location,
          vessel_revision: revision, binding: mode === 'bound' ? operands() : null } });
      }
      expect(req.method()).toBe('PUT');
      expect(requestURL.search).toBe('');
      expect(req.postDataJSON()).toEqual(operands());
      mode = 'bound';
      if (lose) return route.abort('failed');
      return route.fulfill({ json: { binding: operands() } });
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByRole('button', { name: 'GM rulings', exact: true }).click();
    const panel = page.getByRole('region', { name: 'Vessel berth location', exact: true });
    const picker = panel.getByLabel('Individually owned vessel');
    const check = panel.getByRole('button', { name: 'Check berth binding' });
    const review = panel.getByRole('button', { name: 'Review berth binding' });
    const confirm = panel.getByRole('button', { name: 'Confirm berth binding' });
    await expect(check).toBeDisabled();
    expect(operations).toEqual([]);
    await expect(picker.locator('option')).toHaveCount(2);
    await picker.selectOption(vessel);

    mode = 'neutral';
    await check.click();
    await expect(panel.getByRole('status')).toContainText('No current eligible vessel and actor scene were confirmed');
    await expect(review).toHaveCount(0);
    mode = 'foreign';
    await check.click();
    await expect(panel.getByRole('status')).toContainText('Nothing was sent');
    await expect(panel).not.toContainText('private undisclosed vessel');

    mode = 'mismatched';
    await check.click();
    await expect(panel.getByRole('status')).toContainText('No current eligible vessel and actor scene were confirmed');
    await expect(review).toHaveCount(0);
    expect(operations.filter(method => method === 'PUT')).toEqual([]);

    mode = 'eligible';
    await check.click();
    await expect(panel.getByRole('status')).toContainText('No current berth binding was confirmed');
    await review.click();
    await expect(panel.getByRole('group')).toContainText(scene);
    await expect(panel.getByRole('group')).toContainText('The Lantern (Sailing Ship)');
    await panel.getByRole('button', { name: 'Cancel berth binding' }).click();
    expect(operations.filter(method => method === 'PUT')).toEqual([]);

    await review.click();
    location = moved;
    revision = 8;
    await confirm.click();
    await expect(panel.getByText('Nothing was sent', { exact: false })).toBeVisible();
    expect(operations.filter(method => method === 'PUT')).toEqual([]);
    await review.click();
    await expect(panel.getByRole('group')).toContainText(moved);
    await expect(panel.getByRole('group')).toContainText('vessel revision 8');
    await confirm.click();
    await expect(panel.getByText('Delivery was not confirmed', { exact: false })).toBeVisible();
    await expect(panel.getByText('has a current berth binding', { exact: false })).toBeVisible();
    await expect(panel.getByText('server acknowledged', { exact: false })).toHaveCount(0);
    await expect(review).toHaveCount(0);
    expect(operations.slice(-3)).toEqual(['GET', 'PUT', 'GET']);
    expect(operations.filter(method => method === 'PUT')).toEqual(['PUT']);

    mode = 'eligible';
    revision = 9;
    lose = false;
    await check.click();
    await review.click();
    await confirm.click();
    await expect(panel.getByText('The server acknowledged the reviewed binding.', { exact: true })).toBeVisible();
    await expect(panel.getByText('at vessel revision 9', { exact: false })).toBeVisible();
    expect(operations.slice(-3)).toEqual(['GET', 'PUT', 'GET']);
    expect(game.actions).toEqual([]);
  });
}
