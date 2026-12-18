import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) for (const choice of ['fixed', 'roll'] as const) {
  test(`mixed Fighter/Monk advancement confirms ${choice} HP at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const label = 'Monk', klass = 'monk';
    let level = 5, confirmations = 0;
    let saved: unknown = null;
    let recoveredID: string | null = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', level, sheet: { ...fixture.sheet, scope: `multiclass-${level}-isolated-fixture`, max_hp: { value: level === 5 ? 43 : 50, derivation: [] }, progression: { ...fixture.sheet.progression, current_xp: 14000, next_level_xp: level === 5 ? 14000 : 23000 } } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      expect(params.get('kind')).toBe('advance-level');
      const requested = params.get('entry_id');
      expect(['fixed', choice]).toContain(requested);
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'advance-level', entry_id: requested }, rules_version: 'srd-5.2.1', expected_revision: 'advancement', available: level === 5, reason: 'Advance once.', targets: [], options: [`Raise ${label} from class level 2 to 3 (mixed Fighter/Monk fixture).`, requested === 'fixed' ? 'Fixed HP: 5 + Constitution (minimum 1) added to maximum HP.' : 'Roll d8 HP, then add Constitution (minimum 1).'], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => {
      if (saved) recoveredID = new URL(route.request().url()).searchParams.get('action_id');
      return route.fulfill({ json: saved ? { result: saved } : null });
    });
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual({ actor_id: 'hero', kind: 'advance-level', entry_id: choice });
      confirmations++; level = 6;
      saved = { action_id: request.action_id, turn_number: 3, narrative: `${label} level 3 (character level 6) saved.`, combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_advancement', label: `${label} level 3`, outcome: 'advanced', details: { receipt: { rules_version: 'srd-5.2.1', kind: 'advance-level', class: klass, raised: klass, class_level: 3, level: 6, choice, die: 8, hp_gain: 7, level_before: 5, level_after: 6, max_hp_before: 43, max_hp_after: 50, source_ids: ['srd-5.2.1:content/character/level-advancement'] } } }] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const previewButton = page.getByRole('button', { name: choice === 'fixed' ? 'Preview fixed HP' : 'Preview rolled HP' });
    await previewButton.click();
    await page.getByRole('button', { name: 'Cancel advancement' }).click();
    expect(confirmations).toBe(0);
    await previewButton.click();
    await expect(page.getByText(choice === 'fixed' ? /Fixed HP: 5/ : /Roll d8 HP/)).toBeVisible();
    expect(confirmations).toBe(0);
    await page.getByRole('button', { name: 'Confirm advancement', exact: true }).click();
    await expect(page.getByText('Could not confirm delivery. Retry the same advancement.')).toBeVisible();
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const receipt = page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved advancement receipt');
    await expect(receipt).toContainText(label);
    await expect(receipt).toContainText('character level 6');
    expect(confirmations).toBe(1);
    expect(recoveredID).toBe((saved as { action_id: string }).action_id);
    await expect(previewButton).toHaveCount(0);
    expect(confirmations).toBe(1);
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}

for (const width of [1440, 390]) {
  test(`isolated Monk 8 to 9 fixed advancement cancels and recovers at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let level = 8, confirmations = 0;
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', level, sheet: { ...fixture.sheet, scope: `monk-${level}-features-isolated-fixture`, max_hp: { value: level === 8 ? 51 : 58, derivation: [] }, progression: { ...fixture.sheet.progression, current_xp: 48000, next_level_xp: level === 8 ? 48000 : 64000 } } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      expect(params.get('kind')).toBe('advance-level');
      expect(params.get('entry_id')).toBe('fixed');
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'advance-level', entry_id: 'fixed' }, rules_version: 'srd-5.2.1', expected_revision: 'monk-8', available: level === 8, reason: 'Advance once.', targets: [], options: ['Monk 8 to 9 (isolated fixture).', 'Fixed HP: 5 + Constitution (minimum 1) added to maximum HP.'], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual({ actor_id: 'hero', kind: 'advance-level', entry_id: 'fixed' });
      confirmations++; level = 9;
      saved = { action_id: request.action_id, turn_number: 3, narrative: 'Monk level 9 saved.', combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_advancement', label: 'Monk level 9', outcome: 'advanced', details: { receipt: { rules_version: 'srd-5.2.1', kind: 'advance-level', class: 'monk', level: 9, choice: 'fixed', die: 8, hp_gain: 7, level_before: 8, level_after: 9, max_hp_before: 51, max_hp_after: 58, source_ids: ['srd-5.2.1:content/character/level-advancement'] } } }] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const menu = page.getByLabel('Character action');
    await expect(menu.locator('option[value="advance-level:fixed"]')).toHaveText('Monk level 9 · fixed HP (5 + Constitution)');
    await menu.selectOption('advance-level:fixed');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await page.getByRole('button', { name: 'Cancel advancement' }).click();
    expect(confirmations).toBe(0);
    await menu.selectOption('advance-level:fixed');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved advancement receipt')).toContainText('Monk level 8 → 9');
    expect(confirmations).toBe(1);
    expect(game.actions).toEqual([]);
  });
}

for (const width of [1440, 390]) {
  test(`isolated Monk levels 1 through 19 offer fixed and rolled advancement at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let level = 1;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: `monk-${level}-features-isolated-fixture`, progression: { ...fixture.sheet.progression, current_xp: 999999, next_level_xp: 1 } } } }));
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const menu = page.getByLabel('Character action');
    for (level = 1; level < 20; level++) {
      await page.reload();
      await page.getByRole('tab', { name: 'Character', exact: true }).click();
      await expect(menu.locator(`option[value="advance-level:fixed"]`)).toHaveText(`Monk level ${level + 1} · fixed HP (5 + Constitution)`);
      await expect(menu.locator(`option[value="advance-level:roll"]`)).toHaveText(`Monk level ${level + 1} · roll d8 HP`);
    }
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
