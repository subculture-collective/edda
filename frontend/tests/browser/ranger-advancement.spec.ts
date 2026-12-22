import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Ranger takes level 3 with a subclass, prey and spell at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'advance-level', entry_id: 'fixed+subclass/hunter+prey/horde-breaker+spell/fog-cloud' };
    const summary = 'Ranger level 3 requires 900 XP.';
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), level: saved ? 3 : 2, rules_version: 'srd-5.2.1',
      sheet: {
        ...fixture.sheet, scope: `ranger-${saved ? 3 : 2}-features-isolated-fixture`,
        ranger_level_choices: saved ? undefined : [
          { verb: 'subclass', label: 'Ranger subclass', count: 1, options: ['hunter'] },
          { verb: 'prey', label: "Hunter's Prey", count: 1, options: ['colossus-slayer', 'horde-breaker'] },
          { verb: 'spell', label: 'New prepared spell', count: 1, options: ['fog-cloud', 'longstrider'] },
        ],
        progression: { ...fixture.sheet.progression, current_xp: 900, next_level_xp: saved ? 2700 : 900 },
      },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      expect(new URL(route.request().url()).searchParams.get('entry_id')).toBe(intent.entry_id);
      return route.fulfill({ json: { intent, rules_version: 'srd-5.2.1', expected_revision: 'ranger-1', available: true, targets: [], options: [summary], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      const receipt = { rules_version: 'srd-5.2.1', kind: 'advance-level', class: 'ranger', class_choices: summary, level: 3, choice: 'fixed', die: 6, hp_gain: 8, level_before: 2, level_after: 3, max_hp_before: 20, max_hp_after: 28, source_ids: [] };
      saved = { action_id: request.action_id, turn_number: 3, narrative: 'Ranger level 3 saved.', combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_advancement', label: 'Ranger level 3', outcome: 'advanced', details: { receipt } }] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    await page.getByLabel('Character action').selectOption('advance-level:fixed');
    await page.getByLabel('Ranger subclass').selectOption('hunter');
    await page.getByLabel("Hunter's Prey").selectOption('horde-breaker');
    await expect(preview).toBeDisabled();
    await page.getByLabel('New prepared spell').selectOption('fog-cloud');
    await preview.click();
    await expect(page.getByText(summary)).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved advancement receipt')).toContainText(summary);
    expect(game.actions).toEqual([]);
  });

  test(`Ranger replaces a prepared spell at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'ranger-choice', entry_id: 'swap-spell/fog-cloud/longstrider' };
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), level: 3, rules_version: 'srd-5.2.1',
      sheet: { ...fixture.sheet, scope: 'ranger-3-features-isolated-fixture', ranger_swap: { verb: 'swap-spell', label: 'Replace a prepared spell', count: 1, replace: ['fog-cloud'], options: ['longstrider'] } },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      expect(new URL(route.request().url()).searchParams.get('entry_id')).toBe(intent.entry_id);
      return route.fulfill({ json: { intent, rules_version: 'srd-5.2.1', expected_revision: 'ranger-2', available: true, targets: [], options: ['Ranger choice adds longstrider and removes fog-cloud.'], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: null }));
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByLabel('Character action').selectOption('ranger-choice:swap-spell/fog-cloud');
    await page.getByLabel('New prepared spell').selectOption('longstrider');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByText('Ranger choice adds longstrider and removes fog-cloud.')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Confirm action', exact: true })).toBeEnabled();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    expect(game.actions).toEqual([]);
  });
}
