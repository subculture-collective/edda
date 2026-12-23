import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const root = '**/api/v1/campaigns/alpha';
const here = [{ id: 'bones', label: 'Bones', detail: '20 feet from you' }, { id: 'rattle', label: 'Rattle', detail: '25 feet from you' }];
const web = (revision: string, needed: boolean, inside: string[], title: string) => ({
  actor_id: 'hero', location_id: 'gate', spell: 'web', slot_level: 2, revision, needed, title,
  help: 'Web fills a 20-foot Cube within 60 feet. Edda keeps no map, so say who stands in it.',
  fields: [
    { id: 'inside', label: 'Creatures in the area', kind: 'many', options: here, value: inside },
    { id: 'anchor', label: 'What holds the webs', kind: 'one', options: [{ id: 'anchored', label: 'Two solid masses' }, { id: 'unanchored', label: 'Nothing' }], value: needed ? [] : ['anchored'] },
  ],
});

for (const width of [390, 1440]) {
  test(`the owner says who is in an area before and after the cast at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const answers: Record<string, unknown>[] = [];
    let cast = false;
    await page.route(root, r => r.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1' } }));
    await page.route(root + '/character', r => r.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, resources: [], capabilities: [],
      spellcasting: { ability: 'intelligence', modifier: { value: 3, derivation: [] }, spells: [{ id: 'web', label: 'Web', known: true, prepared: true, playable: true, components: ['verbal', 'somatic'], components_available: true, source_id: 'x', slot_levels: [2] }] },
    } } }));
    await page.route(root + '/rulings/scene?actor_id=hero', r => r.fulfill({ json: { actor_id: 'hero', name: 'Mira', location_id: 'gate', exits: [],
      live_areas: cast ? [web(`live-${answers.length}`, false, ['bones'], 'Who is in your Web now')] : [] } }));
    await page.route(root + '/character/action-preview?*', r => r.fulfill({ json: {
      intent: { actor_id: 'hero', kind: 'spell-cast', entry_id: 'web', slot_level: 2 }, rules_version: 'srd-5.2.1', expected_revision: `p${answers.length}`,
      available: answers.length > 0, reason: answers.length ? undefined : 'The GM has not said who stands in the area.', targets: [{ id: 'hero', label: 'The area the GM described' }], options: answers.length ? ['Web catches Bones.'] : [], costs: [], cost_status: 'fixture-only', source_ids: [],
      scene_form: web(`form-${answers.length}`, !answers.length, answers.length ? ['bones'] : [], 'Who is in the area of Web'),
    } }));
    await page.route(root + '/rulings/spell-scene/ask', r => { answers.push(r.request().postDataJSON()); return r.fulfill({ status: 204 }); });
    await page.route(root + '/rulings/spell-scene', r => { answers.push(r.request().postDataJSON()); return r.fulfill({ status: 204 }); });
    await page.route(root + '/action?*', r => r.fulfill({ json: null }));
    await page.route(root + '/action/confirm', r => {
      const request = r.request().postDataJSON();
      cast = true;
      return r.fulfill({ json: { action_id: request.action_id, turn_number: 2, narrative: 'Webs fill the hall.', combat_active: false, state_changes: [], resolution_events: [] } });
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByLabel('Character action').selectOption('spell-cast:web');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();

    // The refused preview carries the questions; answering them previews again.
    const form = page.getByRole('region', { name: 'Who is in the area of Web' });
    await form.getByLabel('Bones (20 feet from you)').check();
    await form.getByRole('button', { name: 'Review answers' }).click();
    await expect(form.getByLabel('What holds the webs')).toBeVisible();
    await form.getByLabel('What holds the webs').selectOption('anchored');
    await form.getByRole('button', { name: 'Review answers' }).click();
    await expect(form.getByRole('list', { name: 'Your answers' })).toContainText('What holds the webs: Two solid masses');
    expect(answers).toEqual([]);
    await form.getByRole('button', { name: 'Confirm answers' }).click();
    await expect(page.getByText('Web catches Bones.')).toBeVisible();
    expect(answers).toEqual([{ actor_id: 'hero', location_id: 'gate', spell: 'web', slot_level: 2, revision: 'form-0', values: { inside: ['bones'], anchor: ['anchored'] } }]);
    await page.getByLabel('Spell target').selectOption('hero');
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect.poll(() => cast).toBe(true);

    // The webs last, so the owner can say later who is in them, or have the
    // storyteller say it.
    await page.getByRole('button', { name: 'GM rulings' }).click();
    const rulings = page.getByRole('region', { name: 'GM rulings' });
    await rulings.getByText('Who is in your Web now').click();
    await rulings.getByLabel('Tell the storyteller your aim (optional)').fill('Lure Rattle in');
    await rulings.getByRole('button', { name: 'Ask the storyteller' }).click();
    await expect.poll(() => answers.at(-1)).toEqual({ actor_id: 'hero', location_id: 'gate', spell: 'web', slot_level: 2, revision: 'live-1', values: {}, note: 'Lure Rattle in' });
    await expect(rulings.getByLabel('Bones (20 feet from you)')).toBeHidden();
    await rulings.getByText('Who is in your Web now').click();
    await rulings.getByLabel('Bones (20 feet from you)').uncheck();
    await rulings.getByLabel('Rattle (25 feet from you)').check();
    await rulings.getByRole('button', { name: 'Review answers' }).click();
    await rulings.getByRole('button', { name: 'Confirm answers' }).click();
    await expect.poll(() => answers.at(-1)).toEqual({ actor_id: 'hero', location_id: 'gate', spell: 'web', slot_level: 2, revision: 'live-2', values: { inside: ['rattle'], anchor: ['anchored'] } });
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    expect(game.actions).toEqual([]);
  });
}
