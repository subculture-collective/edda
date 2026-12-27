import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const root = '**/api/v1/campaigns/alpha';
const routePath = root + '/rulings/medicine-helper';
const actor = '11111111-1111-4111-8111-111111111111';
const location = '22222222-2222-4222-8222-222222222222';
const helper = '33333333-3333-4333-8333-333333333333';
const hidden = '44444444-4444-4444-8444-444444444444';
const foreign = '55555555-5555-4555-8555-555555555555';
const token = '66666666-6666-4666-8666-666666666666';
const secret = 'private diagnosis';
const intent = { actor_id: actor, kind: 'ally-aid', entry_id: 'medicine' };
const revisionAt = (part: string) => 'medicine-helper-v1:' + part.repeat(64);
const currentHero = { ...character(), id: actor, hp: 0, max_hp: 12, rules_version: 'srd-5.2.1' };
const panelName = 'Medicine helper ruling';
const failNote = 'Wisdom (Medicine) d20 5 +4 = 9 against DC 10: failure.';
const stableNote = 'Wisdom (Medicine) d20 6 +4 = 10 against DC 10: success. Stable at 0 HP, still Unconscious';

for (const width of [390, 1440]) {
  test(`authorizes a Medicine helper, fails at 9, stabilizes at 10 and reconnects at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const maxHP = width === 390 ? 10 : 12;
    let revision = revisionAt('a'), ruling = false, authorRequests = 0, checks = 0;
    type Saves = { failures?: number; stable?: boolean };
    let saves: Saves = { failures: 1 };
    const receipts = new Map<string, unknown>();
    const recoveries = new Set<string>();
    let successId = '';
    const previewToken = () => 'ally-aid-v1:' + (checks === 0 ? 'b' : 'c').repeat(64);
    await page.route(root, r => r.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1' } }));
    await page.route(root + '/character', r => r.fulfill({ json: { ...currentHero, max_hp: maxHP, sheet: {
      ...fixture.sheet, scope: width === 390 ? 'cleric-1-cure-wounds-self-fixture' : fixture.sheet.scope,
      hp: { value: 0, derivation: [] }, max_hp: { value: maxHP, derivation: [] }, death_saves: saves,
    } } }));
    await page.route(root + '/rulings/scene?*', r => r.fulfill({ json: { actor_id: actor, name: 'Mira', location_id: location, exits: [] } }));
    await page.route(routePath + '?*', r => {
      expect(r.request().method()).toBe('GET');
      expect(r.request().headers().authorization).toBe('Bearer fixture-token');
      expect(new URL(r.request().url()).searchParams.toString()).toBe('actor_id=' + actor);
      if (saves.stable) return r.fulfill({ status: 404, json: { error: secret } });
      return r.fulfill({ json: { location_id: location, helpers: [{ id: helper, name: 'Rowan', revision }] } });
    });
    await page.route(routePath, r => {
      expect(r.request().method()).toBe('POST');
      expect(r.request().headers().authorization).toBe('Bearer fixture-token');
      const body = r.request().postDataJSON();
      expect(body).toEqual({ actor_id: actor, npc_id: helper, location_id: location, revision: body.revision, distance_feet: 5,
        line_of_sight: true, cover: 'none', conscious: true, willing: true });
      authorRequests++;
      if (width === 390 && authorRequests === 1) {
        expect(body.revision).toBe(revisionAt('a'));
        revision = revisionAt('d');
      }
      if (body.revision !== revision) return r.fulfill({ status: 409, json: { error: secret } });
      ruling = true;
      return r.fulfill({ json: { token } });
    });
    await page.route(root + '/character/action-preview?*', r => {
      const p = new URL(r.request().url()).searchParams;
      if (p.get('entry_id') !== 'medicine') return r.fulfill({ json: { available: false, reason: 'Other preview unavailable' } });
      expect(Object.fromEntries(p)).toEqual(intent);
      const available = ruling && !saves.stable;
      return r.fulfill({ json: { intent, rules_version: 'srd-5.2.1', expected_revision: previewToken(), available,
        targets: available ? [{ id: helper, label: 'Rowan (Wisdom (Medicine) +4; within 5 feet)', distance_feet: 5, reach_feet: 5 }] : [],
        ...(available ? { options: ['The chosen ally takes the Help action to stabilize you: a Wisdom (Medicine) check against DC 10.'] }
          : { reason: 'No ally here is known to be willing and able to help you. A companion who fought at your side can, or an ally with a trusted aid ruling within 5 feet of you.' }),
        costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route(root + '/action?*', r => {
      const id = new URL(r.request().url()).searchParams.get('action_id');
      if (id) recoveries.add(id);
      const result = id && receipts.get(id);
      return r.fulfill({ json: result ? { result } : null });
    });
    await page.route(root + '/action/confirm', r => {
      const request = r.request().postDataJSON();
      expect(ruling).toBe(true);
      expect(request).toEqual({ action_id: request.action_id, expected_revision: previewToken(), intent, target_id: helper });
      const before = saves;
      const check = ++checks;
      const stable = check === 2;
      const deathSave = { rules_version: 'srd-5.2.1', event: 'death-save', reason: 'Death Saving Throw: d20 9, failure (0 successes, 2 failures).',
        die: 9, outcome: 'failure', hp_before: 0, hp_after: 0, max_hp: maxHP, before, after: { failures: 2 }, source_ids: ['death-saving-throws'] };
      saves = stable ? { stable: true } : deathSave.after;
      const reason = 'Rowan takes the Help action. Help to stabilize: ' + (stable ? stableNote + '; no more Death Saving Throws.'
        : failNote + ' Still dying (0 successes, 1 failure). Your next turn starts: ' + deathSave.reason);
      const receipt = { rules_version: 'srd-5.2.1', event: 'ally-stabilize', reason, helper: 'Rowan', modifier: 4, dc: 10,
        die: stable ? 6 : 5, total: stable ? 10 : 9, outcome: stable ? 'stable' : 'failure', hp_before: 0, hp_after: 0, max_hp: maxHP,
        before, after: stable ? saves : before, ...(!stable && { death_save: deathSave }), time_before: stable ? 6 : 0,
        time_after: stable ? 12 : 6, source_ids: ['stabilizing-a-character'] };
      const result = { action_id: request.action_id, turn_number: 4 + check, narrative: reason, combat_active: false, state_changes: [],
        resolution_events: [{ type: 'srd_death_save', label: 'Ally aid', outcome: receipt.outcome, details: { receipt } }] };
      receipts.set(request.action_id, result);
      if (!stable) {
        ruling = false; // Patient revision changed after the following Death Saving Throw.
        revision = revisionAt('e');
        return r.fulfill({ json: result });
      }
      successId = request.action_id;
      return r.abort('failed');
    });

    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    const actions = page.getByLabel('Character action');
    const preview = async () => {
      await actions.selectOption('');
      await actions.selectOption('ally-aid:medicine');
      await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    };
    await preview();
    await expect(page.getByText(/No ally here is known/)).toBeVisible();
    await expect(page.getByRole('button', { name: 'Confirm action', exact: true })).toHaveCount(0);
    await page.getByRole('button', { name: 'GM rulings', exact: true }).click();
    const panel = page.getByRole('region', { name: panelName });
    const select = panel.getByLabel('Medicine helper');
    await expect(select.locator('option')).toHaveCount(2);
    await expect(select.locator('option[value="' + hidden + '"]')).toHaveCount(0);
    await expect(select.locator('option[value="' + foreign + '"]')).toHaveCount(0);
    const review = async (distance = '5', ready = true, path = true) => {
      await select.selectOption(helper);
      await panel.getByLabel('Verified distance from the patient (feet)').fill(distance);
      await panel.getByLabel('I verified line of sight and a clear path with no cover').setChecked(path);
      await panel.getByLabel('I verified this is a conscious, willing Priest Acolyte').setChecked(ready);
      await panel.getByRole('button', { name: 'Review Medicine helper ruling' }).click();
    };
    const author = panel.getByRole('button', { name: 'Confirm Medicine helper ruling' });
    await review('6');
    await expect(author).toHaveCount(0);
    await review('5', false);
    await expect(author).toHaveCount(0);
    await review('5', true, false);
    await expect(author).toHaveCount(0);
    await review();
    await panel.getByRole('button', { name: 'Cancel Medicine helper ruling' }).click();
    expect(authorRequests).toBe(0);
    await review();
    await author.click();
    if (width === 390) {
      await expect(panel.getByRole('alert')).toContainText('The scene or helper changed');
      await expect(panel).not.toContainText(secret);
      await review();
      await author.click();
    }
    await expect(panel.getByRole('status')).toContainText('Helper recorded.');
    await expect(panel).not.toContainText(token);
    expect(checks).toBe(0);
    expect(saves).toEqual({ failures: 1 });
    const tryMedicine = async () => {
      await preview();
      const confirm = page.getByRole('button', { name: 'Confirm action', exact: true });
      await expect(confirm).toBeDisabled();
      const helpers = page.getByLabel('Helping ally');
      await expect(helpers.locator('option[value="' + helper + '"]')).toContainText('Wisdom (Medicine) +4');
      await helpers.selectOption(helper);
      await confirm.click();
    };
    await tryMedicine();
    const receipt = page.getByRole('region', { name: 'Saved action result' }).getByLabel('Saved 0 HP receipt');
    await expect(receipt).toContainText(failNote);
    await expect(receipt).toContainText('Death Saving Throws: 0 successes, 2 failures.');
    expect(checks).toBe(1);
    await preview();
    await expect(page.getByText(/No ally here is known/)).toBeVisible();
    await expect(page.getByRole('button', { name: 'Confirm action', exact: true })).toHaveCount(0);
    await review();
    await author.click();
    await expect(panel.getByRole('status')).toContainText('Helper recorded.');
    expect(authorRequests).toBe(width === 390 ? 3 : 2);
    expect(checks).toBe(1);
    await tryMedicine();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();
    await tab.click();
    await expect(page.getByRole('region', { name: 'Saved action result' }).getByLabel('Saved 0 HP receipt')).toContainText(stableNote);
    await expect(actions.locator('option[value="ally-aid:medicine"]')).toHaveCount(0);
    await page.getByRole('button', { name: 'GM rulings', exact: true }).click();
    await expect(panel).toHaveCount(0);
    expect(checks).toBe(2);
    expect([...recoveries]).toEqual([successId]);
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}

for (const access of ['wrong-owner', 'denied-actor', 'empty-current-scene', 'positive-hp', 'already-stable', 'ineligible-level'] as const) {
  test(`does not authorize unsuitable Medicine helper context: ${access}`, async ({ page, game }) => {
    expect(game.actions).toEqual([]);
    let reads = 0;
    await page.route(root, r => r.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1',
      ...(access === 'wrong-owner' ? { created_by: 'not-the-signed-owner' } : {}) } }));
    await page.route(root + '/character', r => r.fulfill({ json: { ...currentHero, hp: access === 'positive-hp' ? 10 : 0,
      sheet: { ...fixture.sheet, scope: access === 'ineligible-level' ? 'fighter-2-chain-mail-defense-fixture' : fixture.sheet.scope,
        hp: { value: access === 'positive-hp' ? 10 : 0, derivation: [] },
        death_saves: access === 'positive-hp' ? undefined : access === 'already-stable' ? { stable: true } : { failures: 1 } },
    } }));
    await page.route(root + '/rulings/scene?*', r => r.fulfill({ json: { actor_id: actor, name: 'Mira', location_id: location, exits: [] } }));
    await page.route(root + '/character/action-preview?*', r => r.fulfill({ json: { available: false, reason: 'Other preview unavailable' } }));
    await page.route(routePath + '?*', r => {
      reads++;
      if (access === 'denied-actor') return r.fulfill({ status: 404, json: { error: secret } });
      return r.fulfill({ json: { location_id: location, helpers: [] } });
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const gm = page.getByRole('button', { name: 'GM rulings', exact: true });
    const panel = page.getByRole('region', { name: panelName });
    if (access === 'wrong-owner') {
      await expect(gm).toHaveCount(0);
      expect(reads).toBe(0);
      return;
    }
    await gm.click();
    if (access === 'positive-hp' || access === 'already-stable' || access === 'ineligible-level') {
      await expect(panel).toHaveCount(0);
      expect(reads).toBe(0);
      return;
    }
    if (access === 'denied-actor') await expect(panel.getByRole('alert')).toContainText('unavailable');
    else await expect(panel.getByRole('status')).toContainText('No disclosed helpers');
    await expect(panel.getByRole('button', { name: 'Review Medicine helper ruling' })).toHaveCount(0);
    await expect(panel).not.toContainText(secret);
    expect(reads).toBe(1);
  });
}
