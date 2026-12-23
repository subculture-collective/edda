import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

// An Evoker shapes a Fireball around two of the creatures in it and
// Overchannels it, from the cast's preview.
for (const width of [1440, 390]) {
  test(`Evoker options of a cast at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const root = '**/api/v1/campaigns/alpha';
    const spell = { id: 'fireball', label: 'Fireball', known: true, prepared: true, playable: true, components: ['verbal', 'somatic'], components_available: true, source_id: 'spell', slot_levels: [3], choices: [] };
    const again = 'Overchannel: every damage die on this turn shows its highest face. You used it since your last Long Rest, so the cast then deals you 6d12 Necrotic damage, which ignores Resistance and Immunity.';
    const evoker = { sculpt: { limit: 2, targets: [{ id: 'ash', label: 'Ash' }, { id: 'bram', label: 'Bram' }, { id: 'rival', label: 'Known rival' }] }, overchannel: again };
    const shaped = 'fireball+sculpt-spells=ash,bram+overchannel';
    const previewed: string[] = [];
    let confirmed: { intent: { entry_id: string; slot_level: number } } | undefined;
    await page.route(`${root}/character`, route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, spellcasting: { ability: 'intelligence', modifier: { value: 3, derivation: [] }, spells: [spell] } } } }));
    await page.route(`${root}/character/action-preview?*`, route => {
      const query = new URL(route.request().url()).searchParams;
      const entry_id = query.get('entry_id') ?? '';
      previewed.push(entry_id);
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'spell-cast', entry_id, slot_level: Number(query.get('slot_level')) }, rules_version: 'srd-5.2.1', expected_revision: 'evoker', available: true, targets: [{ id: 'area', label: 'The ruled area' }], options: entry_id === shaped ? ['Sculpt Spells protects Ash, Bram: each succeeds on its save and takes no damage.', again] : ['Each creature makes a Dexterity save.'], costs: [], source_ids: [], evoker } });
    });
    await page.route(`${root}/action/confirm`, route => {
      const request = route.request().postDataJSON();
      confirmed = request;
      return route.fulfill({ json: { action_id: request.action_id, turn_number: 4, narrative: 'The fire bends around Ash and Bram.', combat_active: false, state_changes: [], resolution_events: [] } });
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByLabel('Character action').selectOption('spell-cast:fireball');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();

    const options = page.getByRole('region', { name: 'Evoker options' });
    const confirm = page.getByRole('button', { name: 'Confirm action', exact: true });
    await page.getByLabel('Spell target').selectOption('area');
    await expect(confirm).toBeEnabled();
    await expect(options.getByRole('button')).toHaveCount(0);
    await options.getByLabel('Ash').check();
    await options.getByLabel('Bram').check();
    // The limit is two.
    await expect(options.getByLabel('Known rival')).toBeDisabled();
    await options.getByLabel(/6d12 Necrotic/).check();
    // A changed choice must be previewed before it can be confirmed.
    await expect(confirm).toBeDisabled();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    await options.getByRole('button', { name: 'Preview with these options' }).click();
    await expect(page.getByText(/Sculpt Spells protects Ash, Bram/)).toBeVisible();
    await expect(options.getByLabel('Bram')).toBeChecked();
    // Unticking everything goes back to the plain cast.
    await options.getByLabel('Ash').uncheck();
    await options.getByLabel('Ash').check();
    await expect(confirm).toBeDisabled();
    await options.getByLabel('Ash').uncheck();
    await options.getByLabel('Bram').uncheck();
    await options.getByLabel(/6d12 Necrotic/).uncheck();
    await options.getByRole('button', { name: 'Preview with these options' }).click();
    await expect(page.getByText(/Each creature makes a Dexterity save/)).toBeVisible();
    await options.getByLabel('Ash').check();
    await options.getByLabel('Bram').check();
    await options.getByLabel(/6d12 Necrotic/).check();
    await options.getByRole('button', { name: 'Preview with these options' }).click();
    await page.getByLabel('Spell target').selectOption('area');
    await confirm.click();
    await expect(page.getByLabel('Saved action result')).toContainText('The fire bends around Ash and Bram.');
    expect(previewed).toEqual(['fireball', shaped, 'fireball', shaped]);
    expect(game.actions).toEqual([]);
    expect(confirmed?.intent).toMatchObject({ entry_id: shaped, slot_level: 3 });
  });
}
