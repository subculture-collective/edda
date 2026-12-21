import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const root = '**/api/v1/campaigns/alpha';
const actor = '11111111-1111-4111-8111-111111111111';
const location = '22222222-2222-4222-8222-222222222222';
const otherLocation = '33333333-3333-4333-8333-333333333333';
const vessel = '44444444-4444-4444-8444-444444444444';
const paid = '55555555-5555-4555-8555-555555555555';
const path = root + '/transport/vessels/' + vessel;
const binding = { actor_id: actor, location_id: location, vessel_revision: 7 };
const scope = { ...binding, vessel_id: vessel };
const signedRead = (request: { method(): string; url(): string; headers(): Record<string, string> }) => {
  expect(request.method()).toBe('GET');
  expect(new URL(request.url()).search).toBe('?actor_id=' + actor);
  expect(request.headers().authorization).toBe('Bearer fixture-token');
};

for (const width of [390, 1440]) {
  test(`reviews one current paid deckhand assignment or release at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let echo = { ...scope };
    let bound = false;
    let active: string | undefined;
    const writes: string[] = [];
    const events: string[] = [];
    await page.route(root, route => route.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1' } }));
    await page.route(root + '/character', route => route.fulfill({ json: {
      ...character(), id: actor, current_location_id: location, rules_version: 'srd-5.2.1',
      sheet: { ...fixture.sheet, transports: { animals: [], vehicles: [], gear: [], vessels: [
        { id: vessel, name: 'The Lantern', row: 'Sailing Ship', berth: 'berthed', hit_points: 300, hit_points_maximum: 300 },
      ] } },
    } }));
    await page.route(root + '/character/action-preview?*', r => r.fulfill({ json: { available: false } }));
    await page.route(root + '/rulings/scene?*', r => r.fulfill({ json: { actor_id: actor, location_id: location, name: 'Mira', exits: [] } }));
    await page.route(path + '/berth-location?*', r => {
      signedRead(r.request());
      events.push('berth');
      return r.fulfill({ json: { vessel_id: vessel, vessel_name: 'The Lantern (Sailing Ship)', actor_id: actor,
        current_scene_id: location, vessel_revision: 7, binding: bound ? binding : null } });
    });
    await page.route(path + '/deckhands?*', r => {
      signedRead(r.request());
      events.push('list');
      return r.fulfill({ json: { scope: echo, deckhands: [{ payment_id: paid, npc_name: 'Rowan', ...(active ? { assignment_id: active } : {}) }] } });
    });
    await page.route(path + '/deckhands', r => {
      expect(r.request().headers().authorization).toBe('Bearer fixture-token');
      const method = r.request().method();
      const body = r.request().postDataJSON();
      writes.push(body.event_id);
      events.push(method);
      expect(body.event_id).toMatch(/^[0-9a-f-]{36}$/);
      expect(body).toEqual({ ...binding, payment_id: paid, event_id: body.event_id,
        assignment_id: method === 'PUT' ? body.event_id : active });
      if (method === 'PUT') {
        expect(active).toBeUndefined();
        active = body.assignment_id;
        return r.abort('failed');
      }
      expect(method).toBe('DELETE');
      expect(body.event_id).not.toBe(active);
      active = undefined;
      return r.fulfill({ json: { recorded: true } });
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByRole('button', { name: 'GM rulings', exact: true }).click();
    const berth = page.getByRole('region', { name: 'Vessel berth location', exact: true });
    const panel = page.getByRole('region', { name: 'Vessel deckhand assignments', exact: true });
    const review = panel.getByRole('button', { name: /Review assignment for Rowan/ });
    const release = panel.getByRole('button', { name: /Review release for Rowan/ });
    const check = panel.getByRole('button', { name: 'Check paid deckhands' });
    await berth.getByLabel('Individually owned vessel').selectOption(vessel);
    const checkBerth = berth.getByRole('button', { name: 'Check berth binding' });
    await checkBerth.click();
    await expect(berth.getByRole('status')).toContainText('No current berth binding was confirmed');
    await expect(panel).toHaveCount(0);
    bound = true;
    await checkBerth.click();
    await expect(panel).toBeVisible();
    await expect(panel).toContainText('does not board');
    expect(events).not.toContain('list');

    echo.location_id = otherLocation;
    await check.click();
    await expect(panel.getByRole('status')).toContainText('No matching current berth scope');
    await expect(review).toHaveCount(0);
    echo = { ...scope };
    await check.click();
    await review.click();
    await panel.getByRole('button', { name: 'Cancel deckhand change' }).click();
    expect(writes).toEqual([]);

    await review.click();
    echo.vessel_revision = 8;
    await panel.getByRole('button', { name: 'Confirm assignment' }).click();
    await expect(panel.getByRole('status')).toContainText('No matching current berth scope');
    expect(writes).toEqual([]);

    echo = { ...scope };
    await check.click();
    await review.click();
    await panel.getByRole('button', { name: 'Confirm assignment' }).click();
    await expect(panel.getByText('Delivery was not confirmed', { exact: false })).toBeVisible();
    await expect(panel.getByText('current assignment recorded', { exact: false })).toBeVisible();
    await expect(review).toHaveCount(0);
    expect(events.slice(-5)).toEqual(['berth', 'list', 'PUT', 'berth', 'list']);

    await release.click();
    await panel.getByRole('button', { name: 'Confirm release' }).click();
    await expect(panel.getByText('The server acknowledged the reviewed release.')).toBeVisible();
    await expect(review).toBeVisible();
    expect(events.slice(-5)).toEqual(['berth', 'list', 'DELETE', 'berth', 'list']);
    expect(new Set(writes).size).toBe(2);
    expect(game.actions).toEqual([]);
  });
}
