import { startingEquipmentPreview } from "../fixtures/actions";
import { test, expect, signIn } from './fixtures';
import { character, campaign } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390, 1440]) {
  test(`owner reviews scene rulings at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const root = '**/api/v1/campaigns/alpha';
    const writes: unknown[] = [];
    const current = { ...campaign(), rules_version: 'srd-5.2.1' };
    await page.route(root, r => r.fulfill({ json: current }));
    await page.route(root + '/character', r => r.fulfill({ json: { ...character(), rules_version: current.rules_version, sheet: { ...fixture.sheet, prone: false } } }));
    await page.route(root + "/character/action-preview?actor_id=hero&kind=combat-end-turn", r => r.fulfill({ json: { ...startingEquipmentPreview(), intent: { actor_id: "hero", kind: "combat-end-turn" }, available: false, reason: "Outside an encounter." } }));
    await page.route(root + '/rulings/scene?actor_id=hero', r => r.fulfill({ json: { actor_id: 'hero', name: 'Mira', location_id: 'gate', exits: [{ id: 'wood', name: 'Wood' }] } }));
    for (const path of ['/rulings/doors', '/character/fall', '/locations/gate/routes/wood']) {
      await page.route(root + path, r => {
        writes.push([path, r.request().method(), r.request().postDataJSON()]);
        return r.fulfill({ json: { id: 'saved' } });
      });
    }
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    const open = page.getByRole('button', { name: 'GM rulings' });
    await open.click();
    const form = page.getByRole('region', { name: 'GM rulings' });
    const review = form.getByRole('button', { name: 'Review ruling' });
    const confirm = form.getByRole('button', { name: 'Confirm ruling' });
    const kind = form.getByLabel('Ruling for Mira');
    for (const cancel of [true, false]) {
      await form.getByLabel('Door name').fill('Oak gate');
      await form.getByLabel('Door state').selectOption('closed');
      await form.getByLabel('Distance in feet').fill('5');
      await review.click();
      await expect(form).toContainText('Tactical Mind');
      expect(writes).toEqual([]);
      if (cancel) await form.getByText('Cancel ruling').click();
    }
    await confirm.press('Enter');
    await expect(form).toContainText('Ruling recorded');
    await kind.selectOption('route');
    await form.getByLabel('Destination').selectOption('wood');
    await form.getByRole('combobox', { name: 'Terrain', exact: true }).selectOption('forest');
    await form.getByLabel('Public forest check').selectOption('track-known-trail');
    await form.getByLabel('Public tracking DC').fill('13');
    await form.getByLabel('Good road').selectOption('no');
    await form.getByLabel('Distance in feet').fill('5280');
    await review.click();
    await expect(form).toContainText('Track a known trail at DC 13');
    await confirm.click();
    await expect(form).toContainText('Ruling recorded');
    await kind.selectOption('fall');
    await form.getByLabel('Landing').selectOption('water');
    await form.getByLabel('Height in feet').fill('35');
    await review.click();
    await confirm.click();
    await expect(form).toContainText('Ruling recorded');
    for (const cancel of [true, false]) {
      await kind.selectOption('fall');
      await form.getByLabel('Record height while Fly is active').check();
      await form.getByLabel('Landing').selectOption('solid');
      await form.getByLabel('Height in feet').fill('20');
      await review.click();
      await expect(form).toContainText('20 feet above solid ground while Fly lasts');
      if (cancel) {
        await form.getByRole('button', { name: 'Cancel ruling' }).click();
        expect(writes).toHaveLength(3);
      }
    }
    await confirm.click();
    await expect(form).toContainText('Ruling recorded');
    expect(writes).toEqual([
      ['/rulings/doors', 'POST', { actor_id: 'hero', location_id: 'gate', name: 'Oak gate', state: 'closed', locked: false, hidden: false, distance_feet: 5 }],
      ['/locations/gate/routes/wood', 'PUT', { profile: 'travel-route-v1', distance_feet: 5280, terrain: 'forest', good_road: false, forest_check: 'track-known-trail', tracking_dc: 13 }],
      ['/character/fall', 'POST', { actor_id: 'hero', height_feet: 35, landing: 'water', flying: false, onto_creature: false, fall_prevention: false }],
      ['/character/fall', 'POST', { actor_id: 'hero', height_feet: 20, landing: 'solid', flying: true, onto_creature: false, fall_prevention: false }],
    ]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    current.created_by = 'someone-else';
    await page.reload();
    await tab.click();
    await expect(page.getByLabel('Character action')).toBeVisible();
    await expect(open).toHaveCount(0);
    expect(writes).toHaveLength(4);
    expect(game.actions).toEqual([]);
  });
}
