import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const root = '**/api/v1/campaigns/alpha';
const route = root + '/rulings/local-route';
const actor = '11111111-1111-4111-8111-111111111111';
const origin = '22222222-2222-4222-8222-222222222222';
const dest = '33333333-3333-4333-8333-333333333333';
const name = 'Riverside';
const hiddenRevision = 'a'.repeat(64), revealedRevision = 'b'.repeat(64);
const intent = { actor_id: actor, kind: 'travel-hour', entry_id: 'normal' };

for (const width of [390, 1440]) {
  test(`reviews a one-way route without starting travel at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 900 });
    let revealed = false, routed = false, wrongOrigin = true, wrongActor = false, travelWrites = 0, guideWrites = 0;
    let actionId = '';
    await page.route(root, r => r.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1' } }));
    await page.route(root + '/character', r => r.fulfill({ json: { ...character(), id: actor, campaign_id: 'alpha', user_id: campaign().created_by, current_location_id: travelWrites ? dest : origin,
      rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, travel_paces: undefined } } }));
    await page.route(root + '/rulings/scene?*', r => r.fulfill({ json: { actor_id: actor, location_id: origin, name: 'Gate', exits: [] } }));
    await page.route(route + '/availability?*', r => {
      expect(r.request().headers().authorization).toBe('Bearer fixture-token');
      expect(new URL(r.request().url()).searchParams.toString()).toBe('actor_id=' + actor);
      return r.fulfill({ json: { actor_id: actor, location_id: travelWrites ? dest : origin, paces: routed && !travelWrites ? ['slow', 'normal', 'fast'] : [] } });
    });
    await page.route(route + '?*', r => {
      expect(r.request().headers().authorization).toBe('Bearer fixture-token');
      expect(Object.fromEntries(new URL(r.request().url()).searchParams)).toEqual({ actor_id: actor, name });
      return r.fulfill({ json: { actor_id: wrongActor ? dest : actor, location_id: wrongOrigin ? dest : origin, name, revision: revealed ? revealedRevision : hiddenRevision, revealed, routed } });
    });
    await page.route(route + '/reveal', r => {
      expect(r.request().method()).toBe('PUT');
      expect(r.request().postDataJSON()).toEqual({ actor_id: actor, location_id: origin, name, revision: hiddenRevision });
      revealed = true; guideWrites++;
      return r.fulfill({ status: 204 });
    });
    await page.route(route + '/connect', r => {
      expect(r.request().method()).toBe('PUT');
      expect(r.request().postDataJSON()).toEqual({ actor_id: actor, location_id: origin, name, revision: revealedRevision,
        facts: { profile: 'travel-route-v1', distance_feet: 300, terrain: 'forest', good_road: false } });
      routed = true; guideWrites++;
      return r.fulfill({ status: 204 });
    });
    await page.route(root + '/character/action-preview?*', r => {
      const params = new URL(r.request().url()).searchParams;
      if (params.get('kind') !== intent.kind) return r.fulfill({ json: { available: false } });
      expect(routed).toBe(true);
      expect(params.get('actor_id')).toBe(actor);
      expect(params.get('entry_id')).toBe('normal');
      return r.fulfill({ json: { rules_version: 'srd-5.2.1', expected_revision: 'travel-preview', intent,
        available: true, targets: [{ id: dest, label: name }], options: [], costs: [], source_ids: [] } });
    });
    const result = () => ({ action_id: actionId, turn_number: 1, narrative: 'One-way journey saved.', combat_active: false, state_changes: [], resolution_events: [] });
    await page.route(root + '/action?*', r => r.fulfill({ json: new URL(r.request().url()).searchParams.get('action_id') === actionId ? { result: result() } : null }));
    await page.route(root + '/action/confirm', r => {
      const req = r.request().postDataJSON();
      expect(req).toEqual({ action_id: req.action_id, expected_revision: 'travel-preview', intent, target_id: dest });
      actionId = req.action_id; travelWrites++;
      return r.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    const action = page.getByLabel('Character action');
    await expect(action.locator('option[value="travel-hour:normal"]')).toHaveCount(0);
    await page.getByRole('button', { name: 'GM rulings', exact: true }).click();
    await page.getByRole('button', { name: 'One-way local route' }).click();
    const panel = page.getByRole('region', { name: 'One-way local route' });
    await panel.getByLabel('Exact destination name').fill(name);
    const check = panel.getByRole('button', { name: 'Check exact destination' });
    await check.click();
    await expect(panel.getByText('No exact eligible destination could be reviewed from this scene.')).toBeVisible();
    expect(guideWrites).toBe(0);
    wrongOrigin = false; await check.click();
    await panel.getByRole('button', { name: 'Review destination name reveal' }).click();
    await panel.getByRole('button', { name: 'Confirm name reveal' }).click();
    await expect(action.locator('option[value="travel-hour:normal"]')).toHaveCount(0);
    const reviewRoute = async () => {
      await panel.getByLabel('Measured distance (feet)').fill('300');
      await panel.getByLabel('Terrain').selectOption('forest');
      await panel.getByLabel('Road', { exact: true }).selectOption('no');
      await panel.getByRole('button', { name: 'Review one-way route' }).click();
    };
    const confirmRoute = panel.getByRole('button', { name: 'Confirm one-way route' });
    await reviewRoute();
    wrongActor = true;
    await confirmRoute.click();
    await expect(panel.getByText('The exact destination could not be verified. Nothing was submitted.')).toBeVisible();
    expect(guideWrites).toBe(1);
    await expect(action.locator('option[value="travel-hour:normal"]')).toHaveCount(0);
    wrongActor = false;
    await check.click();
    await reviewRoute();
    await confirmRoute.click();
    await expect(action.locator('option[value="travel-hour:normal"]')).toHaveCount(1);
    await expect(panel).not.toContainText(dest);
    expect(guideWrites).toBe(2); expect(travelWrites).toBe(0);
    await action.selectOption('travel-hour:normal');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    const target = page.getByRole('combobox', { name: 'Destination', exact: true });
    await expect(target).toHaveValue('');
    await target.selectOption(dest);
    expect(travelWrites).toBe(0);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await tab.click();
    await expect(page.getByRole('region', { name: 'Saved action result' })).toContainText('One-way journey saved.');
    await expect(action.locator('option[value="travel-hour:normal"]')).toHaveCount(0);
    expect(travelWrites).toBe(1);
    expect(game.actions).toEqual([]);
  });
}
