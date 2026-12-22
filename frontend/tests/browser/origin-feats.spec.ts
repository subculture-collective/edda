import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { featSelectionPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const cantrips = [{ id: 'guidance', name: 'Guidance' }, { id: 'sacred-flame', name: 'Sacred Flame' }, { id: 'spare-the-dying', name: 'Spare the Dying' }];
const spells = [{ id: 'cure-wounds', name: 'Cure Wounds' }, { id: 'guiding-bolt', name: 'Guiding Bolt' }];
const grant = { grant: 'background', label: 'Background origin feat (Acolyte)', source_id: 'srd-5.2.1:character/origin/acolyte' };

for (const width of [1440, 390]) {
  test(`chooses the background's Magic Initiate and later changes one spell at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let level = 1;
    const previews: Record<string, string>[] = [];
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: `fighter-${level}-features-isolated-fixture`, capabilities: [],
      feat_grants: level === 1
        ? [{ ...grant, compose: ['background/magic-initiate/list=cleric+ability=intelligence|wisdom|charisma+cantrips=ID,ID+spell=ID'], initiate_spells: [{ list: 'cleric', cantrips, spells }] }]
        : [{ ...grant, feat: 'magic-initiate', name: 'Magic Initiate', category: 'origin', initiate_spells: [{ list: 'cleric', cantrips, spells, chosen: [cantrips[0], cantrips[1], spells[0]] }] }],
      creation_choices: level === 1 ? [{ kind: 'select-feat', entry_id: 'background/magic-initiate', label: 'Background origin feat (Acolyte): Magic Initiate' }] : [] } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      previews.push(Object.fromEntries(new URL(route.request().url()).searchParams));
      return route.fulfill({ json: featSelectionPreview() });
    });
    await signIn(page); await page.goto('/play/alpha'); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const feats = page.getByRole('region', { name: 'Feats' });
    await expect(feats).toContainText('Background origin feat (Acolyte): open. Choose it in the action menu below.');
    await expect(feats).not.toContainText(/isolated|fixture/i);

    const actions = page.getByLabel('Character action');
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    await actions.selectOption('select-feat:background/magic-initiate');
    await expect(preview).toBeDisabled();
    await page.getByLabel('Spellcasting ability for these spells').selectOption('wisdom');
    await page.getByLabel('First cantrip').selectOption('guidance');
    // The same cantrip can't be chosen twice.
    await expect(page.getByLabel('Second cantrip').locator('option[value="guidance"]')).toHaveCount(0);
    await page.getByLabel('Second cantrip').selectOption('sacred-flame');
    await expect(preview).toBeDisabled();
    await page.getByLabel('Level 1 spell').selectOption('cure-wounds');
    await preview.click();
    await expect(page.getByRole('button', { name: 'Confirm action', exact: true })).toBeVisible();
    expect(previews.at(-1)).toEqual({ actor_id: 'hero', kind: 'select-feat', entry_id: 'background/magic-initiate/list=cleric+ability=wisdom+cantrips=guidance,sacred-flame+spell=cure-wounds' });
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);

    level = 2;
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(feats).toContainText('Background origin feat (Acolyte): Magic Initiate');
    await actions.selectOption('select-feat:replace/magic-initiate');
    await page.getByLabel('Spell to give up').selectOption('sacred-flame');
    await expect(page.getByLabel('New spell').locator('option')).toHaveText(['Choose one', 'Spare the Dying']);
    await page.getByLabel('Spell to give up').selectOption('cure-wounds');
    await expect(preview).toBeDisabled();
    await page.getByLabel('New spell').selectOption('guiding-bolt');
    await preview.click();
    await expect(page.getByRole('button', { name: 'Confirm action', exact: true })).toBeVisible();
    expect(previews.at(-1)).toEqual({ actor_id: 'hero', kind: 'select-feat', entry_id: 'replace/magic-initiate/list=cleric+drop=cure-wounds+add=guiding-bolt' });
    expect(game.actions).toEqual([]);
  });
}
