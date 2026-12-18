import { test, expect, signIn } from './fixtures';
import { character, campaign } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390, 1440]) for (const mode of ['climb', 'acrobatic-wall', 'acrobatic-liquid']) {
  test(`GM-declared ${mode} step cancel and reconnect at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const root = '**/api/v1/campaigns/alpha';
    const current = { ...campaign(), rules_version: 'srd-5.2.1' };
    const intent = { actor_id: 'hero', kind: 'combat-move' };
    const acrobatic = mode !== 'climb';
    const cost = mode === 'acrobatic-wall' ? 20 : 10;
    const previewText = mode === 'acrobatic-wall' ? 'GM-ruled Acrobatic Movement: cross 10 feet of vertical surface on your turn and end on safe ground; it costs 20 feet of movement.' : mode === 'acrobatic-liquid' ? 'GM-ruled Acrobatic Movement: cross 10 feet of liquid on your turn and end on safe ground; it costs 10 feet of movement.' : 'GM-ruled climb: 5 feet costs 10 movement; matching Speed: false.';
    let ruled = false;
    let writes = 0;
    let confirmations = 0;
    let saved: unknown = null;
    await page.route(root, r => r.fulfill({ json: current }));
    await page.route(root + '/character', r => r.fulfill({ json: { ...character(), rules_version: current.rules_version, sheet: {
      ...fixture.sheet, prone: false,
      ...(acrobatic && { scope: 'monk-9-features-isolated-fixture', monk_level: 9, capabilities: [{ id: 'acrobatic-movement', label: 'Acrobatic Movement', playable: true }] }),
    } } }));
    await page.route(root + '/rulings/scene?actor_id=hero', r => r.fulfill({ json: { actor_id: 'hero', name: 'Mira', location_id: 'gate', exits: [], movement_revision: 'current-step' } }));
    await page.route(root + '/rulings/movement-step', r => {
      expect(r.request().postDataJSON()).toEqual({ actor_id: 'hero', location_id: 'gate', revision: 'current-step', mode, check: 'required-passed' });
      writes++;
      ruled = true;
      return r.fulfill({ status: 204 });
    });
    await page.route(root + '/character/action-preview?*', r => r.fulfill({ json: {
      ...startingEquipmentPreview(), intent, available: ruled, options: [previewText],
      costs: [{ resource_id: 'movement-feet', amount: cost }], source_ids: [],
    } }));
    await page.route(root + '/action?*', r => r.fulfill({ json: saved ? { result: saved } : null }));
    await page.route(root + '/action/confirm', r => {
      const request = r.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      confirmations++;
      saved = { action_id: request.action_id, turn_number: 4, narrative: acrobatic ? `Moved 10 feet by ${mode} for ${cost} feet of movement.` : `Moved 5 feet by ${mode} for 10 feet of movement.`, combat_active: true, state_changes: [], resolution_events: [] };
      return r.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    await page.getByRole('button', { name: 'GM rulings' }).click();
    const form = page.getByRole('region', { name: 'GM rulings' });
    await form.getByLabel('Ruling for Mira').selectOption('movement');
    for (const cancel of [true, false]) {
      await form.getByLabel('Mode').selectOption(mode);
      await form.getByLabel('Surface or water check').selectOption('required-passed');
      await form.getByRole('button', { name: 'Review ruling' }).click();
      if (acrobatic) await expect(form).toContainText('cross 10 feet of ' + (mode === 'acrobatic-wall' ? 'wall' : 'liquid') + ' and end on safe ground');
      expect(writes).toBe(0);
      if (cancel) await form.getByRole('button', { name: 'Cancel ruling' }).click();
    }
    await form.getByRole('button', { name: 'Confirm ruling' }).click();
    await expect(form).toContainText('Ruling recorded');
    const menu = page.getByLabel('Character action');
    if (acrobatic) await expect(menu.locator('option[value="combat-move"]')).toHaveText('Move (preview distance and cost)');
    const preview = async () => {
      await menu.selectOption(intent.kind);
      await page.getByRole('button', { name: 'Preview action', exact: true }).click();
      await expect(page.getByText(previewText)).toBeVisible();
    };
    await preview();
    await page.getByRole('button', { name: 'Cancel movement' }).click();
    expect(confirmations).toBe(0);
    await preview();
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert').filter({ hasText: 'Could not confirm delivery' })).toBeVisible();
    await page.reload();
    await tab.click();
    expect(confirmations).toBe(1);
    expect(writes).toBe(1);
    await expect(page.getByRole('region', { name: 'Saved action result' })).toContainText(acrobatic ? `Moved 10 feet by ${mode} for ${cost} feet` : 'Moved 5 feet by climb for 10 feet');
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
