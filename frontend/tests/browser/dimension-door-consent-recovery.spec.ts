import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const root = '**/api/v1/campaigns/alpha';
const initial = { offer_id: '11111111-1111-4111-8111-111111111111', caster_id: 'hero', label: 'Mira',
  arrival: 'Adjacent point', offset: [5, 0, -2], willing: false };
const alternate = { ...initial, offer_id: '22222222-2222-4222-8222-222222222222' };

for (const width of [390, 1440]) {
  test(`rechecks the exact Dimension Door consent and only reads after loss at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let offer = initial;
    let lookupAvailable = true;
    let companionAvailable = true;
    const posts: unknown[] = [];
    await page.route(root, r => r.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1' } }));
    await page.route(root + '/character', r => r.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: fixture.sheet } }));
    await page.route(root + '/character/action-preview?*', r => r.fulfill({ json: { available: false } }));
    await page.route(root + '/rulings/scene?actor_id=hero', r => r.fulfill({ json: {
      actor_id: 'hero', name: 'Mira', location_id: 'gate', exits: [],
      dimension_door: { companions: companionAvailable ? [{ id: 'companion', name: 'Companion' }] : [],
        incoming: [{ ...initial, caster_id: 'other-caster', label: 'Current actor invitation' }] },
    } }));
    await page.route(root + '/rulings/scene?actor_id=companion', r => {
      expect(r.request().headers().authorization).toBe('Bearer fixture-token');
      if (!lookupAvailable) return r.fulfill({ status: 503, json: { error: 'private read error' } });
      return r.fulfill({ json: { actor_id: 'companion', name: 'Companion', location_id: 'gate',
        exits: [], dimension_door: { incoming: [offer] } } });
    });
    await page.route(root + '/rulings/dimension-door-consent', r => {
      expect(r.request().method()).toBe('POST');
      expect(r.request().headers().authorization).toBe('Bearer fixture-token');
      const body = r.request().postDataJSON();
      posts.push(body);
      expect(body).toEqual({ actor_id: 'companion', offer_id: alternate.offer_id, caster_id: 'hero', willing: posts.length === 1 });
      offer = { ...offer, willing: body.willing };
      if (posts.length === 1) return r.abort('failed');
      lookupAvailable = false;
      return r.abort('failed');
    });

    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByRole('button', { name: 'GM rulings', exact: true }).click();
    const control = page.getByRole('region', { name: 'Dimension Door mapped travel' });
    await control.getByLabel('Respond as a separate controlled character').selectOption('companion');
    const accept = control.getByRole('button', { name: 'Review accepting this offer' });
    const decline = control.getByRole('button', { name: 'Review declining this offer' });
    const confirm = control.getByRole('button', { name: 'Confirm Dimension Door ruling' });
    await accept.click();
    offer = alternate;
    await confirm.click();
    await expect(control.getByRole('status')).toContainText('Nothing was sent');
    expect(posts).toHaveLength(0);
    await expect(confirm).toHaveCount(0);

    await accept.click();
    await confirm.click();
    await expect(control.getByRole('status')).toContainText('Delivery was not confirmed. No retry was sent.');
    await expect(control.getByRole('status')).toContainText('The current offer shows accepted.');
    await expect(accept).toHaveCount(0);
    expect(posts).toHaveLength(1);

    await decline.click();
    await confirm.click();
    await expect(control.getByRole('status')).toContainText('No current status was confirmed for that exact offer.');
    await expect(decline).toHaveCount(0);
    await expect(confirm).toHaveCount(0);
    expect(posts).toHaveLength(2);
    const select = control.getByLabel('Respond as a separate controlled character');
    await select.selectOption('');
    await expect(control.getByText('Current actor invitation', { exact: false })).toBeVisible();
    await select.selectOption('companion');
    await expect(decline).toHaveCount(0);
    lookupAvailable = true;
    await control.getByRole('button', { name: 'Check this character’s current offers' }).click();
    await expect(control.getByText('Not accepted.', { exact: false })).toBeVisible();
    await expect(confirm).toHaveCount(0);
    await accept.click();
    companionAvailable = false;
    await confirm.click();
    await expect(control.getByRole('alert').filter({ hasText: 'selected companion is no longer available' })).toBeVisible();
    await expect(control.getByText('Current actor invitation', { exact: false })).toHaveCount(0);
    await expect(accept).toHaveCount(0);
    await expect(decline).toHaveCount(0);
    await expect(confirm).toHaveCount(0);
    expect(posts).toHaveLength(2);
    companionAvailable = true;
    await control.getByRole('button', { name: 'Refresh companion choices' }).click();
    await expect(select.locator('option[value="companion"]')).toHaveCount(1);
    await expect(select).toHaveValue('reselect');
    await expect(control.getByText('Current actor invitation', { exact: false })).toHaveCount(0);
    await expect(accept).toHaveCount(0);
    await expect(confirm).toHaveCount(0);
    await select.selectOption('companion');
    await control.getByRole('button', { name: 'Check this character’s current offers' }).click();
    await expect(accept).toBeVisible();
    await expect(confirm).toHaveCount(0);

    // A fresh companion list can also invalidate an untouched draft outside
    // the consent transaction. Restoring the row must not restore the draft.
    await accept.click();
    await expect(confirm).toBeVisible();
    companionAvailable = false;
    const refreshChoices = control.getByRole('button', { name: 'Refresh companion choices' });
    await refreshChoices.click();
    await expect(select).toHaveValue('reselect');
    companionAvailable = true;
    await refreshChoices.click();
    await expect(select.locator('option[value="companion"]')).toHaveCount(1);
    await expect(confirm).toHaveCount(0);
    await expect(accept).toHaveCount(0);
    expect(posts).toHaveLength(2);
    await select.selectOption('');
    await expect(control.getByText('Current actor invitation', { exact: false })).toBeVisible();
    expect(game.actions).toEqual([]);
  });
}
