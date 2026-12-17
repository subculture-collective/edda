import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const adapters = [
  { name: 'Ranger', classID: 'ranger', die: 10, fixed: 6 },
  { name: 'Sorcerer', classID: 'sorcerer', die: 6, fixed: 4 },
  { name: 'Wizard', classID: 'wizard', die: 6, fixed: 4 },
  { name: 'Warlock', classID: 'warlock', die: 8, fixed: 5 },
];

for (const { name, classID, die, fixed } of adapters) {
for (const width of [1440, 390]) {
  test(`isolated ${name} HP advances and recovers its receipt at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let level = 5, confirmations = 0;
    let saved: unknown = null;
    let recoveredID: string | null = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', level, sheet: { ...fixture.sheet, scope: `multiclass-${level}-isolated-fixture`, max_hp: { value: level === 5 ? 38 + fixed : 40 + 2 * fixed, derivation: [] }, progression: { ...fixture.sheet.progression, current_xp: 14000, next_level_xp: level === 5 ? 14000 : 23000 } } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      expect(params.get('kind')).toBe('advance-level');
      expect(['fixed', 'roll']).toContain(params.get('entry_id'));
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'advance-level', entry_id: 'fixed' }, rules_version: 'srd-5.2.1', expected_revision: 'advancement', available: level === 5, reason: 'Advance once.', targets: [], options: [`Raise ${name} from class level 1 to 2 (isolated multiclass fixture).`, `Fixed HP: ${fixed} + Constitution (minimum 1) added to maximum HP; Hit Die d${die}.`], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => {
      if (saved) recoveredID = new URL(route.request().url()).searchParams.get('action_id');
      return route.fulfill({ json: saved ? { result: saved } : null });
    });
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual({ actor_id: 'hero', kind: 'advance-level', entry_id: 'fixed' });
      confirmations++; level = 6;
      saved = { action_id: request.action_id, turn_number: 3, narrative: `${name} level 2 (character level 6) saved. d${die} value ${fixed}.`, combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_advancement', label: `${name} level 2`, outcome: 'advanced', details: { receipt: { rules_version: 'srd-5.2.1', kind: 'advance-level', class: classID, raised: classID, class_level: 2, level: 6, choice: 'fixed', die: fixed, hp_gain: fixed + 2, level_before: 5, level_after: 6, max_hp_before: 38 + fixed, max_hp_after: 40 + 2 * fixed, source_ids: ['srd-5.2.1:content/character/level-advancement'] } } }] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByRole('button', { name: 'Preview fixed HP' }).click();
    await page.getByRole('button', { name: 'Cancel advancement' }).click();
    expect(confirmations).toBe(0);
    await page.getByRole('button', { name: 'Preview fixed HP' }).click();
    await expect(page.getByText(`Fixed HP: ${fixed}`)).toBeVisible();
    expect(confirmations).toBe(0);
    await page.getByRole('button', { name: 'Confirm advancement', exact: true }).click();
    await expect(page.getByText('Could not confirm delivery. Retry the same advancement.')).toBeVisible();
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const receipt = page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved advancement receipt');
    await expect(receipt).toContainText(name);
    await expect(receipt).toContainText('character level 6');
    expect(confirmations).toBe(1);
    expect(recoveredID).toBe((saved as { action_id: string }).action_id);
    await expect(page.getByRole('button', { name: 'Preview fixed HP' })).toHaveCount(0);
    expect(confirmations).toBe(1);
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
}
