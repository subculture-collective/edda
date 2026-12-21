import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const root = '**/api/v1/campaigns/alpha';
const routePath = root + '/rulings/healers-kit-helper';
const actor = '11111111-1111-4111-8111-111111111111';
const location = '22222222-2222-4222-8222-222222222222';
const helper = '33333333-3333-4333-8333-333333333333';
const kit = '44444444-4444-4444-8444-444444444444';
const token = '55555555-5555-4555-8555-555555555555';
const other = '66666666-6666-4666-8666-666666666666';
const privateError = 'Private raw rejection detail';
const revisionAt = (base: string) => 'kit-helper-v1:' + base.repeat(64);

for (const width of [390, 1440]) {
  test(`reviews exact purchased Kit consent without executing native aid at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let revision = revisionAt('a'), selectionActor = other, currentLocation = location, calls = 0;
    const executions: string[] = [];
    await page.route(root, r => r.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1' } }));
    await page.route(root + '/character', r => r.fulfill({ json: {
      ...character(), id: actor, hp: 0, max_hp: 12, current_location_id: currentLocation, rules_version: 'srd-5.2.1',
      sheet: { ...fixture.sheet, hp: { value: 0, derivation: [] }, prone: true, death_saves: { failures: 1 } },
    } }));
    await page.route(root + '/rulings/scene?*', r => r.fulfill({ json: { actor_id: actor, name: 'Mira', location_id: location, exits: [] } }));
    await page.route(root + '/rulings/medicine-helper?*', r => r.fulfill({ json: { location_id: location, helpers: [] } }));
    await page.route(root + '/character/action-preview?*', r => {
      const q = new URL(r.request().url()).searchParams;
      if (q.get('entry_id')?.includes(kit)) executions.push('preview');
      return r.fulfill({ json: { available: false, reason: 'Unrelated preview disabled in this fixture' } });
    });
    await page.route(root + '/action/confirm', r => { executions.push('confirm'); return r.abort(); });
    await page.route(routePath + '?*', r => {
      expect(r.request().headers().authorization).toBe('Bearer fixture-token');
      expect(new URL(r.request().url()).searchParams.toString()).toBe('actor_id=' + actor);
      return r.fulfill({ json: { actor_id: selectionActor, location_id: location,
        kits: [{ id: kit, name: 'Healer’s Kit', revision }, { id: other, name: 'Potion of Healing', revision }],
        helpers: [{ id: helper, name: 'Rowan' }],
      } });
    });
    await page.route(routePath, r => {
      expect(r.request().method()).toBe('POST');
      expect(r.request().headers().authorization).toBe('Bearer fixture-token');
      const body = r.request().postDataJSON();
      const expected = [revisionAt('a'), revisionAt('b'), revisionAt('b')][calls];
      expect(body).toEqual({
        actor_id: actor, npc_id: helper, item_id: kit, location_id: location, revision: expected,
        distance_feet: 5, willing: true, conscious: true, clear_path: true, able_to_use_kit: true,
      });
      calls++;
      if (calls === 1) {
        revision = revisionAt('b');
        return r.fulfill({ status: 409, json: { error: privateError } });
      }
      if (calls === 2) return r.abort('failed');
      return r.fulfill({ json: { token } });
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByRole('button', { name: 'GM rulings', exact: true }).click();
    const toggle = page.getByRole('button', { name: 'Purchased Healer’s Kit helper', exact: true });
    await toggle.click();
    const panel = page.getByRole('region', { name: 'Healer’s Kit helper ruling' });
    await expect(panel.getByRole('alert')).toContainText('unavailable for this character');
    await expect(panel.getByLabel('Purchased Healer’s Kit')).toHaveCount(0);

    // Actor-specific GET only; closing and reopening does not use the returned foreign result.
    selectionActor = actor;
    await toggle.click();
    await toggle.click();
    await expect(panel.getByLabel('Purchased Healer’s Kit').locator('option')).toHaveCount(2);
    const review = async () => {
      await panel.getByLabel('Purchased Healer’s Kit').selectOption(kit);
      await panel.getByLabel('Healer’s Kit helper').selectOption(helper);
      await panel.getByLabel('Verified distance from the patient (feet)').fill('5');
      await panel.getByLabel('I verified a clear path').check();
      await panel.getByLabel('I verified the helper is willing, conscious and able to use this exact Kit on this patient').check();
      await panel.getByRole('button', { name: 'Review Kit helper ruling' }).click();
    };
    const handoff = panel.getByRole('textbox', { name: 'Terminal command for this Kit and helper' });
    const draft = panel.getByRole('group', { name: 'Review exact Kit helper ruling' });
    const confirm = draft.getByRole('button', { name: 'Confirm Kit helper ruling' });
    await review();
    await expect(draft).toContainText('Authorize Rowan');
    await draft.getByRole('button', { name: 'Cancel Kit helper ruling' }).click();
    expect(calls).toBe(0);
    await expect(handoff).toHaveCount(0);

    await review();
    await confirm.click();
    await expect(panel.getByRole('alert')).toContainText('The Kit, helper or scene changed');
    await expect(panel).not.toContainText(privateError);
    await expect(draft).toHaveCount(0);
    await expect(handoff).toHaveCount(0);

    await review();
    await confirm.click();
    await expect(panel.getByRole('alert')).toContainText('Delivery was not confirmed');
    await expect(panel).not.toContainText('ruling recorded');
    expect(calls).toBe(2);
    await expect(handoff).toHaveCount(0);

    await review();
    await confirm.click();
    await expect(panel.getByRole('status')).toContainText('Kit helper ruling recorded. No use was spent');
    await expect(panel).not.toContainText(token);
    await expect(handoff).toHaveValue(`/as ${actor} /purchased-healers-kit ${kit} ${helper}`);
    await expect(panel).toContainText('/confirm-purchased-healers-kit');
    await expect(panel).toContainText('/cancel-purchased-healers-kit');
    await handoff.focus();
    expect(await handoff.evaluate((input: HTMLInputElement) => [input.selectionStart, input.selectionEnd])).toEqual([0, (await handoff.inputValue()).length]);

    currentLocation = other;
    await panel.getByRole('button', { name: 'Refresh Kit helper choices' }).click();
    await expect(handoff).toHaveCount(0);
    await expect(panel.getByRole('alert')).toContainText('unavailable for this character');
    expect(calls).toBe(3);
    expect(executions).toEqual([]);
    expect(game).toBeDefined();
  });
}
