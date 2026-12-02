import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { featSelectionPreview, featSelectionResult } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const fitsWidth = (page: import('@playwright/test').Page) => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth);

const savedGrants = [
  { grant: 'background', label: 'Background origin feat (Soldier)', feat: 'savage-attacker', name: 'Savage Attacker', category: 'origin', source_id: 'srd-5.2.1:character/origin/soldier' },
  { grant: 'versatile', label: 'Human Versatile origin feat', feat: 'alert', name: 'Alert', category: 'origin', source_id: 'srd-5.2.1:character/species/human/versatile' },
  { grant: 'fighting-style', label: 'Fighter level 1 Fighting Style', feat: 'defense', name: 'Defense', category: 'fighting-style', source_id: 'srd-5.2.1:character/feature/fighter/fighting-style' },
];
const asiGrant = { grant: 'level-4', label: 'Fighter level 4 Ability Score Improvement', source_id: 'srd-5.2.1:character/feature/fighter/ability-score-improvement' };
const choices = [
  { kind: 'select-feat', entry_id: 'level-4/ability-score-improvement/strength+2', label: 'Fighter level 4 Ability Score Improvement: Ability Score Improvement (Strength +2)' },
  { kind: 'select-feat', entry_id: 'level-4/ability-score-improvement/strength+1,constitution+1', label: 'Fighter level 4 Ability Score Improvement: Ability Score Improvement (Strength +1, Constitution +1)' },
  { kind: 'select-feat', entry_id: 'level-4/grappler/strength+1', label: 'Fighter level 4 Ability Score Improvement: Grappler (Strength +1)' },
];

for (const width of [1440, 390]) {
  test(`selects a feat for its grant once, surviving a lost response and reload, at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let taken = false;
    let lose = true;
    let saved: unknown = null;
    const previews: Record<string, string>[] = [];
    const requests: { action_id: string; intent: object }[] = [];
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), hp: 36, max_hp: taken ? 40 : 36, rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: 'fighter-4-feat-selection-isolated-fixture', capabilities: [],
      feat_grants: [...savedGrants, taken ? { ...asiGrant, feat: 'ability-score-improvement', name: 'Ability Score Improvement', category: 'general', increases: 'strength+1,constitution+1' } : asiGrant],
      ...(taken ? {} : { creation_choices: choices }) } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      previews.push(Object.fromEntries(new URL(route.request().url()).searchParams));
      return route.fulfill({ json: featSelectionPreview() });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      requests.push(request);
      taken = true;
      saved = featSelectionResult(request.action_id);
      if (lose) { lose = false; return route.abort('failed'); }
      return route.fulfill({ json: saved });
    });
    await signIn(page); await page.goto('/play/alpha'); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const panel = page.getByRole('tabpanel', { name: 'Character', exact: true });
    const feats = panel.getByRole('region', { name: 'Feats' });
    await expect(feats).toContainText('Fighter level 1 Fighting Style: Defense');
    await expect(feats).toContainText('Fighter level 4 Ability Score Improvement: open');
    await expect(feats).toContainText('Preview and confirm the open feat');
    const actions = page.getByLabel('Character action');
    await expect(actions.locator('optgroup[label="Feats (each grant taken once)"] option')).toHaveCount(3);
    await actions.selectOption('select-feat:level-4/ability-score-improvement/strength+1,constitution+1');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    expect(previews.at(-1)).toEqual({ actor_id: 'hero', kind: 'select-feat', entry_id: 'level-4/ability-score-improvement/strength+1,constitution+1' });
    await expect(page.getByRole('status').getByText(/Maximum HP 36 to 40/)).toBeVisible();
    // The preview saves nothing; choosing another action cancels it.
    await actions.selectOption('');
    await expect(page.getByRole('button', { name: 'Confirm action', exact: true })).toHaveCount(0);
    expect(requests).toEqual([]);
    await actions.selectOption('select-feat:level-4/ability-score-improvement/strength+1,constitution+1');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await page.getByRole('button', { name: 'Confirm action', exact: true }).press('Enter');
    await expect(page.getByRole('alert').filter({ hasText: 'Could not confirm delivery' })).toBeVisible();
    // The reload recovers the saved receipt without saving the feat again.
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const receipt = panel.getByRole('region', { name: 'Saved creation choice receipt' });
    await expect(receipt).toContainText('current HP unchanged');
    await expect(feats).toContainText('Ability Score Improvement (strength+1,constitution+1)');
    await expect(feats).toContainText('Its feats are saved');
    await expect(actions.locator('option[value^="select-feat:"]')).toHaveCount(0);
    expect(requests).toHaveLength(1);
    expect(await fitsWidth(page)).toBe(true);
    expect(game.actions).toEqual([]);
  });
}
