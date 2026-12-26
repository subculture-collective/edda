import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Marked sapphire cancel and reconnect at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'item-use', entry_id: 'gem:crush-summons' };
    await page.route('**/api/v1/campaigns/alpha/character/inventory', route => route.fulfill({ json: [
      { id: 'gem', name: 'Inscribed sapphire', can_crush_summons: true, item_type: 'misc', rarity: 'common', description: 'Sapphire.', campaign_id: 'alpha', player_character_id: 'hero', quantity: 1, equipped: false, properties: { srd521_id: 'sapphire' } },
    ] }));
    let confirmations = 0;
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, prone: false },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const query = new URL(route.request().url()).searchParams;
      expect(query.get('kind')).toBe(intent.kind);
      expect(query.get('entry_id')).toBe(intent.entry_id);
      return route.fulfill({ json: { ...startingEquipmentPreview(), intent, targets: [], options: ['Crush this sapphire; carrier findings are private.'], costs: [], source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      expect(request.target_ids).toBeUndefined();
      confirmations++;
      saved = { action_id: request.action_id, turn_number: 4, narrative: 'The object is carried by Private carrier at Private location.', combat_active: true, state_changes: [], resolution_events: [] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    const open = page.getByRole('button', { name: 'Preview crush summons Inscribed sapphire' });
    await open.click();
    await expect(page.getByText('Crush this sapphire; carrier findings are private.')).toBeVisible();
    await page.getByText('Cancel crush summons').click();
    expect(confirmations).toBe(0);
    await open.click();
    await page.getByText('Confirm crush summons').click();
    await expect(page.getByText('Retry crush summons')).toBeVisible();
    await page.reload();
    await tab.click();
    await expect(page.getByRole('region', { name: 'Saved crush summons result' })).toContainText('The object is carried by Private carrier at Private location.');
    expect(confirmations).toBe(1);
  });
}

test('A sapphire whose object is missing asks who has it', async ({ page, game }) => {
  void game;
  const intent = { actor_id: 'hero', kind: 'item-use', entry_id: 'gem:crush-summons' };
  await page.route('**/api/v1/campaigns/alpha/character/inventory', route => route.fulfill({ json: [
    { id: 'gem', name: 'Inscribed sapphire', can_crush_summons: true, item_type: 'misc', rarity: 'common', description: 'Sapphire.', campaign_id: 'alpha', player_character_id: 'hero', quantity: 1, equipped: false, properties: { srd521_id: 'sapphire' } },
  ] }));
  await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
    ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, prone: false },
  } }));
  const answers: unknown[] = [];
  const reason = 'The Iron Chain isn’t among your things. Ask the storyteller whether another creature has it.';
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => route.fulfill({ json: {
    ...startingEquipmentPreview(), intent, targets: [], costs: [], source_ids: [], available: answers.length > 0, reason: answers.length ? '' : reason,
    options: answers.length ? ['Crush the sapphire.'] : [],
    scene_form: answers.length ? undefined : {
      actor_id: 'hero', location_id: 'hall', spell: 'instant-summons', choice: 'crush-summons', slot_level: 0, item_id: 'gem', revision: 'missing',
      title: 'Who has the Iron Chain', needed: true,
      fields: [{ id: 'held', label: 'Does another creature hold or carry the Iron Chain now?', kind: 'one', options: [{ id: 'yes', label: 'Yes' }, { id: 'no', label: 'No' }] }],
    },
  } }));
  await page.route('**/api/v1/campaigns/alpha/rulings/spell-scene/ask', route => {
    answers.push(route.request().postDataJSON());
    return route.fulfill({ status: 204 });
  });
  await signIn(page);
  await page.goto('/play/alpha');
  await page.getByRole('tab', { name: 'Character', exact: true }).click();
  await page.getByRole('button', { name: 'Preview crush summons Inscribed sapphire' }).click();
  await expect(page.getByText(reason)).toBeVisible();
  await page.getByRole('button', { name: 'Ask the storyteller' }).click();
  await expect(page.getByRole('button', { name: 'Confirm crush summons' })).toBeVisible();
  expect(answers).toMatchObject([{ actor_id: 'hero', spell: 'instant-summons', choice: 'crush-summons', item_id: 'gem', revision: 'missing' }]);
});
