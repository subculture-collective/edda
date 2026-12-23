import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const root = '**/api/v1/campaigns/alpha';
const trait = (id: string, label: string) => ({ id, label, source_id: 'x', playable: true });

for (const width of [390, 1440]) {
  test(`species trait actions, Trance and the High Elf cantrip at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const previews: URLSearchParams[] = [];
    const confirmed: unknown[] = [];
    await page.route(root + '/character', r => r.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: {
      ...fixture.sheet, capabilities: [...fixture.sheet.capabilities, trait('trance', 'Trance')],
      spellcasting: { ability: 'intelligence', modifier: { value: 2, derivation: [] }, spells: [] },
      senses: [{ id: 'tremorsense', label: 'Tremorsense (on stone; 10 minutes left)', feet: 60, source: 'x' }],
      species_actions: [{ kind: 'species-action', entry_id: 'stonecunning', label: 'Stonecunning: feel through stone (Bonus Action)' }],
      lineage_cantrips: [{ id: 'mage-hand', name: 'Mage Hand' }],
    } } }));
    await page.route(root + '/character/action-preview?*', r => {
      const q = new URL(r.request().url()).searchParams;
      previews.push(q);
      return r.fulfill({ json: { intent: { actor_id: 'hero', kind: q.get('kind'), entry_id: q.get('entry_id') }, available: true, rules_version: 'srd-5.2.1', expected_revision: 'now', costs: ['1 Bonus Action'], options: ['The server says what happens.'], targets: [], cost_status: 'checked', source_ids: [] } });
    });
    await page.route(root + '/action?*', r => r.fulfill({ json: null }));
    await page.route(root + '/action/confirm', r => {
      const request = r.request().postDataJSON();
      confirmed.push(request.intent);
      return r.fulfill({ json: { action_id: request.action_id, turn_number: 2, narrative: 'Done.', combat_active: false, state_changes: [], resolution_events: [] } });
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByRole('region', { name: 'Senses' })).toContainText('Tremorsense (on stone; 10 minutes left): 60 feet');

    const actions = page.getByLabel('Character action');
    await actions.selectOption('species-action:stonecunning');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByText('The server says what happens.')).toBeVisible();
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect.poll(() => confirmed).toEqual([{ actor_id: 'hero', kind: 'species-action', entry_id: 'stonecunning' }]);

    await expect(actions.getByRole('option', { name: 'Long Rest (four hours in a Trance)' })).toBeAttached();
    await actions.selectOption('rest-long');
    await page.getByLabel('High Elf cantrip as this rest finishes (optional)').selectOption('mage-hand');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect.poll(() => previews.at(-1)?.get('entry_id')).toBe('+lineage-cantrip=mage-hand');
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
    expect(game.actions).toEqual([]);
  });
}

test('the owner rules on the ground of a scene', async ({ page, game }) => {
  let mode = '';
  await page.route(root, r => r.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1' } }));
  await page.route(root + '/character', r => r.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: fixture.sheet } }));
  await page.route(root + '/rulings/scene?actor_id=hero', r => r.fulfill({ json: { actor_id: 'hero', name: 'Mira', location_id: 'gate', exits: [], ground_revision: 'ground-1', ground_mode: mode } }));
  await page.route(root + '/character/action-preview?*', r => r.fulfill({ json: { intent: { actor_id: 'hero', kind: 'species-action' }, available: false, reason: 'Not now.', rules_version: 'srd-5.2.1', expected_revision: 'now', costs: [], options: [], targets: [], cost_status: 'free', source_ids: [] } }));
  await page.route(root + '/rulings/ground', r => {
    const body = r.request().postDataJSON();
    expect(body).toEqual({ actor_id: 'hero', location_id: 'gate', revision: 'ground-1', mode: 'stone' });
    mode = body.mode;
    return r.fulfill({ json: { kind: 'ground-ruling', mode, reason: 'The ground here is stone.' } });
  });
  await signIn(page); await page.goto('/play/alpha');
  await page.getByRole('tab', { name: 'Character', exact: true }).click();
  await page.getByRole('button', { name: 'GM rulings' }).click();
  const form = page.getByRole('region', { name: 'GM rulings' });
  await form.getByLabel('Ruling for Mira').selectOption('scene-ground');
  await expect(form).toContainText('no ruling yet');
  await form.getByRole('combobox', { name: 'Ground', exact: true }).selectOption('stone');
  await form.getByLabel('Applies throughout the known scene').check();
  await form.getByRole('button', { name: 'Review ruling' }).click();
  await expect(form).toContainText('Stonecunning works only on stone');
  await form.getByRole('button', { name: 'Confirm ruling' }).click();
  await expect(form).toContainText('Current ground: stone');
  expect(game.actions).toEqual([]);
});
