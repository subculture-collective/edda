import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const weapon = (id: string, name: string) => ({ id, campaign_id: 'alpha', name, quantity: 1, equipped: true, item_type: 'weapon', rarity: 'common', description: '', properties: { srd521_id: id } });
const ranged = 'Only a melee attack can knock a creature out; this attack is ranged.';
const effect = 'Knock out: Wolf is Unconscious instead of dying, and starts a 1-hour Short Rest.';

for (const width of [1440, 390]) {
  test(`knocks a creature out and gives it first aid at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const sent: { action_id: string; target_id: string; intent: { kind: string; entry_id?: string } }[] = [];
    let saved: unknown;
    await page.route('**/api/v1/campaigns/alpha/character', r => r.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: fixture.sheet } }));
    await page.route('**/api/v1/campaigns/alpha/character/inventory', r => r.fulfill({ json: [weapon('longsword', 'Longsword'), weapon('longbow', 'Longbow')] }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', r => {
      const query = new URL(r.request().url()).searchParams;
      const kind = query.get('kind'), entry_id = query.get('entry_id') ?? undefined;
      const bow = !!entry_id?.startsWith('longbow');
      const options = kind === 'first-aid' ? ['First aid: spend your action on a DC 10 Wisdom (Medicine) check.'] : ['Knock out: if this hit would reduce the creature to 0 Hit Points, it is reduced to 1 instead.'];
      return r.fulfill({ json: { intent: { actor_id: 'hero', kind, entry_id }, available: !bow, reason: bow ? ranged : undefined, rules_version: 'srd-5.2.1', expected_revision: 'r1', targets: bow ? [] : [{ id: 'wolf', label: 'Wolf' }], options: bow ? [] : options, costs: [{ resource_id: 'action', amount: 1 }], cost_status: 'encounter', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', r => r.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', r => {
      const request = r.request().postDataJSON();
      sent.push(request);
      const attack = request.intent.kind === 'martial-attack';
      const receipt = { rules_version: 'srd-5.2.1', kind: 'martial-attack', weapon: 'Longsword (one hand)', target_id: 'wolf', target: 'Wolf', die: 15, modifier: { value: 5, derivation: [] }, total: 20, outcome: 'hit', damage_dice: [6], damage_modifier: 3, damage: 9, damage_type: 'slashing', source_ids: [], knock_out: { applied: true, rest_started_at: 0, effect, source_ids: [] } };
      saved = { action_id: request.action_id, turn_number: 2 + sent.length, narrative: attack ? `Mira hits the Wolf. ${effect}` : 'First aid for Wolf: Wisdom (Medicine) total 10 vs DC 10. It wakes and stays Prone.', combat_active: false, state_changes: [], resolution_events: attack ? [{ type: 'srd_attack', label: 'Longsword', outcome: 'hit', details: { receipt } }] : [] };
      // The first reply is lost: the player reconnects and reads the saved result.
      return sent.length === 1 ? r.abort('failed') : r.fulfill({ json: saved });
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    const menu = page.getByLabel('Character action');
    const box = page.getByLabel('Knock the creature out instead of killing it (melee only)');
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    const confirm = page.getByRole('button', { name: 'Confirm action', exact: true });

    // The server refuses the choice for a ranged attack.
    await menu.selectOption('martial-attack:longbow');
    await box.check();
    await preview.click();
    await expect(page.getByText(ranged)).toBeVisible();
    await expect(confirm).toHaveCount(0);

    await menu.selectOption('martial-attack:longsword');
    await expect(box).not.toBeChecked();
    await box.check();
    expect((await box.locator('..').boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await preview.click();
    await expect(page.getByText(/reduced to 1 instead/)).toBeVisible();
    await page.getByLabel('Attack target').selectOption('wolf');
    expect(sent).toEqual([]);
    await confirm.click();
    await expect(page.getByRole('button', { name: 'Retry same action', exact: true })).toBeVisible();
    await page.reload();
    await tab.click();
    await expect(page.getByText('Action saved.')).toBeVisible();
    expect(sent).toHaveLength(1);
    expect(sent[0]).toMatchObject({ target_id: 'wolf', intent: { kind: 'martial-attack', entry_id: 'longsword+knock-out' } });
    const result = page.getByRole('region', { name: 'Saved action result' });
    await result.getByText('Longsword (one hand) against Wolf').click();
    await expect(result.getByText(effect, { exact: true })).toBeVisible();

    // First aid: cancelling sends nothing, confirming sends one request.
    await menu.selectOption('first-aid');
    await expect(box).toHaveCount(0);
    await preview.click();
    await expect(confirm).toBeDisabled();
    await page.getByRole('button', { name: 'Cancel preview' }).click();
    expect(sent).toHaveLength(1);
    await preview.click();
    await page.getByLabel('Creature to wake').selectOption('wolf');
    await confirm.click();
    await expect(result.getByText(/It wakes and stays Prone/)).toBeVisible();
    expect(sent).toHaveLength(2);
    expect(sent[1]).toMatchObject({ target_id: 'wolf', intent: { kind: 'first-aid' } });
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}

test('offers the knock-out for spells, Wild Shape attacks and the separate attack panels', async ({ page, game }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const spell = (id: string, label: string, choices?: { id: string; label: string; slotless?: boolean }[]) => ({ id, label, prepared: true, known: true, playable: true, components: ['verbal'], components_available: true, slot_levels: [], ...(choices ? { choices } : {}) });
  const sheet = {
    ...fixture.sheet, scope: 'fighter-9-features-isolated-fixture',
    capabilities: [{ id: 'tactical-master', label: 'Tactical Master', playable: true }, { id: 'wild-shape-active', label: 'Wild Shape', playable: true }],
    class_actions: [{ kind: 'combat-wild-shape', entry_id: 'attack:bite', label: 'Wild Shape attack: Bite' }],
    spellcasting: { ability: 'charisma', modifier: { value: 3 }, spells: [spell('true-strike', 'True Strike'), spell('chill-touch', 'Chill Touch'), spell('fire-bolt', 'Fire Bolt'), spell('flame-blade', 'Flame Blade', [{ id: 'repeat', label: 'Strike again', slotless: true }, { id: 'release', label: 'Let go', slotless: true }])] },
  };
  Object.assign(sheet, { concentration: { spell: 'conjure-minor-elementals' } });
  const previews: (string | null)[] = [];
  await page.route('**/api/v1/campaigns/alpha/character', r => r.fulfill({ json: { ...character(), level: 9, rules_version: 'srd-5.2.1', sheet } }));
  await page.route('**/api/v1/campaigns/alpha/character/inventory', r => r.fulfill({ json: [weapon('dagger', 'Dagger')] }));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', r => {
    const query = new URL(r.request().url()).searchParams;
    previews.push(query.get('entry_id'));
    return r.fulfill({ json: { intent: { actor_id: 'hero', kind: query.get('kind'), entry_id: query.get('entry_id') }, available: true, rules_version: 'srd-5.2.1', expected_revision: 'r1', targets: [{ id: 'wolf', label: 'Wolf' }], options: ['Previewed.'], costs: [], cost_status: 'encounter', source_ids: [] } });
  });
  await signIn(page);
  await page.goto('/play/alpha');
  await page.getByRole('tab', { name: 'Character', exact: true }).click();
  const label = 'Knock the creature out instead of killing it (melee only)';
  const actions = page.getByRole('region', { name: 'Action preview' });
  const box = actions.getByLabel(label);
  const preview = actions.getByRole('button', { name: 'Preview action', exact: true });
  const menu = page.getByLabel('Character action');
  const expectPreview = async (click: () => Promise<void>, entry: string) => {
    await click();
    await expect.poll(() => previews.at(-1)).toBe(entry);
  };

  await menu.selectOption('spell-cast:fire-bolt');
  await expect(box).toHaveCount(0);
  await menu.selectOption('spell-cast:chill-touch');
  await box.check();
  await expectPreview(() => preview.click(), 'chill-touch+knock-out');
  // Evoking the blade attacks nobody; striking with it does.
  await menu.selectOption('spell-cast:flame-blade');
  await expect(box).toHaveCount(0);
  await actions.getByLabel('Spell option').selectOption('repeat');
  await box.check();
  await expectPreview(() => preview.click(), 'flame-blade:repeat+knock-out');
  await menu.selectOption('combat-wild-shape:attack:bite');
  await box.check();
  await expectPreview(() => preview.click(), 'attack:bite+knock-out');

  const dagger = page.getByRole('region', { name: 'Dagger attacks' });
  await dagger.getByRole('combobox', { name: 'Dagger', exact: true }).selectOption('dagger');
  await dagger.getByLabel(label).check();
  await expectPreview(() => dagger.getByRole('button', { name: 'Preview Dagger attack' }).click(), 'dagger+finesse-strength+knock-out');
  // A throw is a ranged attack.
  await dagger.getByLabel('Dagger method').selectOption('throw');
  await expect(dagger.getByLabel(label)).toHaveCount(0);
  await expectPreview(() => dagger.getByRole('button', { name: 'Preview Dagger attack' }).click(), 'dagger+throw+finesse-strength');

  const strike = page.getByRole('region', { name: 'True Strike', exact: true });
  await strike.getByRole('combobox', { name: 'True Strike weapon', exact: true }).selectOption('dagger');
  await strike.getByLabel(label).check();
  await expectPreview(() => strike.getByRole('button', { name: 'Preview True Strike' }).click(), 'dagger+true-strike-normal+knock-out');

  const tactical = page.getByRole('region', { name: 'Tactical Master', exact: true });
  await tactical.getByRole('combobox', { name: 'Tactical Master weapon', exact: true }).selectOption('dagger');
  await tactical.getByLabel(label).check();
  await expectPreview(() => tactical.getByRole('button', { name: 'Preview Tactical Master attack' }).click(), 'dagger+tactical-push+knock-out');

  const elementals = page.getByRole('region', { name: 'Elementals attacks' });
  await elementals.getByRole('combobox', { name: 'Elementals', exact: true }).selectOption('dagger');
  await elementals.getByLabel(label).check();
  await expectPreview(() => elementals.getByRole('button', { name: 'Preview Elementals attack' }).click(), 'dagger+elemental-fire+knock-out');
  expect(game.actions).toEqual([]);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});
