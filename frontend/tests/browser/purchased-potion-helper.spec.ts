import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const root = '**/api/v1/campaigns/alpha';
const routePath = root + '/rulings/potion-helper';
const actor = '11111111-1111-4111-8111-111111111111';
const location = '22222222-2222-4222-8222-222222222222';
const helper = '33333333-3333-4333-8333-333333333333';
const potion = '44444444-4444-4444-8444-444444444444';
const token = '55555555-5555-4555-8555-555555555555';
const other = '66666666-6666-4666-8666-666666666666';
const purchase = '77777777-7777-4777-8777-777777777777';
const secret = 'private diagnostic';
const key = 'edda:prepared-action:alpha:' + actor;
const deathIntent = { actor_id: actor, kind: 'death-save' };
const revisionAt = (value: string) => 'potion-helper-v1:' + value.repeat(64);
const hero = { ...character(), id: actor, hp: 0, max_hp: 12, current_location_id: location, rules_version: 'srd-5.2.1' };
const name = 'Potion of Healing';
const owned = { id: potion, campaign_id: 'alpha', name, description: '', rarity: 'common', item_type: 'consumable', equipped: false,
  properties: { srd521_item: 'srd-5.2.1:content/items/potion-of-healing/variant/basic',
    srd521_acquisition: { kind: 'purchase', receipt: purchase, price_cp: 4321 } } };
for (const width of [390, 1440]) {
  test(`certifies one purchased Potion for trusted TUI aid without web confirmation at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let revisions = revisionAt('a'), author = 0, potionRequests = 0;
    const nativePending: string[] = [];
    await page.route(root, r => r.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1' } }));
    await page.route(root + '/character', r => r.fulfill({ json: { ...hero, sheet: {
      ...fixture.sheet, hp: { value: 0, derivation: [] }, prone: true,
      death_saves: width === 390 ? { failures: 1 } : { stable: true },
    } } }));
    await page.route(root + '/character/inventory', r => r.fulfill({ json: [{ ...owned, quantity: 1 }] }));
    await page.route(root + '/rulings/scene?*', r => r.fulfill({ json: { actor_id: actor, name: 'Mira', location_id: location, exits: [] } }));
    await page.route(root + '/rulings/medicine-helper?*', r => r.fulfill({ json: { location_id: location, helpers: [] } }));
    await page.route(routePath + '?*', r => {
      expect(r.request().headers().authorization).toBe('Bearer fixture-token');
      expect(new URL(r.request().url()).searchParams.toString()).toBe('actor_id=' + actor);
      return r.fulfill({ json: { actor_id: actor, location_id: location, potions: [{ id: potion, name, revision: revisions }],
        helpers: [{ id: helper, name: 'Rowan' }] } });
    });
    await page.route(routePath, r => {
      expect(r.request().method()).toBe('POST');
      expect(r.request().headers().authorization).toBe('Bearer fixture-token');
      const body = r.request().postDataJSON();
      expect(body).toEqual({ actor_id: actor, npc_id: helper, item_id: potion, location_id: location, revision: body.revision,
        distance_feet: 5, willing: true, conscious: true, clear_path: true, able_to_administer: true });
      author++;
      if (width === 390 && author === 1) {
        expect(body.revision).toBe(revisionAt('a'));
        revisions = revisionAt('b');
      }
      if (body.revision !== revisions) return r.fulfill({ status: 409, json: { error: secret } });
      return r.fulfill({ json: { token } });
    });
    await page.route(root + '/character/action-preview?*', r => {
      const p = new URL(r.request().url()).searchParams;
      if (p.get('entry_id') === potion) potionRequests++;
      if (p.get('kind') !== 'death-save') return r.fulfill({ json: { available: false, reason: 'Other preview unavailable' } });
      return r.fulfill({ json: { intent: deathIntent, rules_version: 'srd-5.2.1', expected_revision: 'death-preview:exact',
        available: true, targets: [], costs: [], options: ['Roll your Death Saving Throw'], source_ids: [] } });
    });
    await page.route(root + '/action/confirm', r => {
      const req = r.request().postDataJSON();
      expect(req).toEqual({ action_id: req.action_id, intent: deathIntent, expected_revision: 'death-preview:exact' });
      nativePending.push(req.action_id);
      return r.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    const actions = page.getByLabel('Character action');
    await expect(actions.locator('option[value="ally-aid:' + potion + '"]')).toHaveCount(0);
    const native = page.getByRole('region', { name: 'Action preview' });
    if (width === 390) {
      await page.evaluate(k => {
        const set = Storage.prototype.setItem;
        Storage.prototype.setItem = function(storageKey, value) {
          if (storageKey === k) throw new DOMException('quota', 'QuotaExceededError');
          return set.call(this, storageKey, value);
        };
      }, key);
      await actions.selectOption('death-save');
      await native.getByRole('button', { name: 'Preview action', exact: true }).click();
      await native.getByRole('button', { name: 'Confirm action', exact: true }).click();
      await expect(native.getByRole('alert')).toContainText('Could not confirm delivery');
      expect(await page.evaluate(k => sessionStorage.getItem(k), key)).toBeNull();
      expect(nativePending).toHaveLength(1);
    }
    await page.getByRole('button', { name: 'GM rulings', exact: true }).click();
    const panel = page.getByRole('region', { name: 'Potion helper ruling' });
    await page.getByRole('button', { name: 'Purchased Potion help for trusted TUI' }).click();
    await expect(panel.getByLabel('Potion helper').locator('option')).toHaveCount(2);
    await expect(panel.getByLabel('Purchased potion').locator('option')).toHaveCount(2);
    const review = async () => {
      await panel.getByLabel('Purchased potion').selectOption(potion);
      await panel.getByLabel('Potion helper').selectOption(helper);
      await panel.getByLabel('Verified distance from the patient (feet)').fill('5');
      await panel.getByLabel('I verified a clear path').check();
      await panel.getByLabel('I verified the helper is willing, conscious and able to administer the potion').check();
      await panel.getByRole('button', { name: 'Review Potion helper ruling' }).click();
    };
    const approve = panel.getByRole('button', { name: 'Confirm Potion helper ruling' });
    await review();
    await panel.getByRole('button', { name: 'Cancel Potion helper ruling' }).click();
    expect(author).toBe(0);
    await review();
    await approve.click();
    if (width === 390) {
      await expect(panel.getByRole('alert')).toContainText('The potion, helper or scene changed');
      await expect(panel).not.toContainText(secret);
      await review();
      await approve.click();
    }
    await expect(panel.getByRole('status')).toContainText('Ruling recorded. Nothing was spent. Use the trusted text client (TUI)');
    await expect(panel.getByText('/ally-aid potion ' + potion + ' ' + helper, { exact: true })).toBeVisible();
    await expect(panel.getByText('/confirm-ally-aid', { exact: true })).toBeVisible();
    await expect(panel).toContainText('Purchased potions are not administered from the web character sheet.');
    await expect(panel).not.toContainText(token);
    await expect(panel).not.toContainText(purchase);
    await expect(panel).not.toContainText('4321');
    await expect(actions.locator('option[value="ally-aid:' + potion + '"]')).toHaveCount(0);
    await expect(panel.getByRole('button', { name: /preview|administer/i })).toHaveCount(0);
    expect(potionRequests).toBe(0);
    if (width === 390) {
      const retry = native.getByRole('button', { name: 'Retry same action', exact: true });
      await expect(retry).toBeVisible();
      await retry.click();
      await expect(native.getByRole('alert')).toContainText('Could not confirm delivery');
      expect(nativePending).toHaveLength(2);
      expect(nativePending[1]).toBe(nativePending[0]);
    } else expect(nativePending).toHaveLength(0);
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}

for (const state of ['wrong-owner', 'denied-actor', 'wrong-context', 'ineligible-level', 'no-eligible-stock'] as const) {
  test(`does not expose the private Potion action in ${state}`, async ({ page, game }) => {
    expect(game.actions).toEqual([]);
    let reads = 0;
    await page.route(root, r => r.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1',
      ...(state === 'wrong-owner' ? { created_by: 'not-owner' } : {}) } }));
    await page.route(root + '/character', r => r.fulfill({ json: { ...hero, sheet: { ...fixture.sheet,
      scope: state === 'ineligible-level' ? 'fighter-2-chain-mail-defense-fixture' : fixture.sheet.scope,
      hp: { value: 0, derivation: [] }, death_saves: { stable: true },
    } } }));
    await page.route(root + '/rulings/scene?*', r => r.fulfill({ json: { actor_id: actor, name: 'Mira', location_id: location, exits: [] } }));
    await page.route(root + '/character/action-preview?*', r => r.fulfill({ json: { available: false, reason: 'Other preview unavailable' } }));
    await page.route(routePath + '?*', r => {
      reads++;
      if (state === 'denied-actor') return r.fulfill({ status: 404, json: { error: secret } });
      return r.fulfill({ json: { actor_id: state === 'wrong-context' ? other : actor, location_id: location,
        potions: [], helpers: [{ id: helper, name: 'Rowan' }] } });
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const gm = page.getByRole('button', { name: 'GM rulings', exact: true });
    const panel = page.getByRole('region', { name: 'Potion helper ruling' });
    if (state === 'wrong-owner') { await expect(gm).toHaveCount(0); expect(reads).toBe(0); return; }
    await gm.click();
    const openPotion = page.getByRole('button', { name: 'Purchased Potion help for trusted TUI' });
    if (state === 'ineligible-level') { await expect(openPotion).toHaveCount(0); expect(reads).toBe(0); return; }
    await openPotion.click();
    if (state === 'no-eligible-stock') await expect(panel.getByRole('status')).toContainText('No eligible purchased potion');
    else await expect(panel.getByRole('alert')).toContainText('unavailable');
    await expect(panel.getByRole('button', { name: 'Review Potion helper ruling' })).toHaveCount(0);
    await expect(panel).not.toContainText(secret);
    expect(reads).toBe(1);
  });
}
