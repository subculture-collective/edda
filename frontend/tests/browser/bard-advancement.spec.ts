import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Bard chooses Expertise, learns and replaces spells and recovers the receipt at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'advance-level', entry_id: 'roll+expertise/arcana/history+learn-bard-spell/heroism+swap-bard-cantrip/mending/vicious-mockery' };
    const summary = 'Expertise — arcana, history. New prepared spell — heroism. Replace a cantrip — mending, vicious-mockery.';
    let saved: unknown = null;
    let confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), level: saved ? 2 : 1, rules_version: 'srd-5.2.1',
      sheet: {
        ...fixture.sheet, scope: `bard-${saved ? 2 : 1}-features-isolated-fixture`,
        bard_level_choices: saved ? [] : [
          { verb: 'expertise', label: 'Expertise', count: 2, options: ['arcana', 'athletics', 'history'] },
          { verb: 'learn-bard-spell', label: 'New prepared spell', count: 1, options: ['heroism', 'longstrider'] },
          { verb: 'swap-bard-cantrip', label: 'Replace a cantrip', count: 1, replace: ['mending'], options: ['vicious-mockery'] },
        ],
        progression: { ...fixture.sheet.progression, current_xp: 300, next_level_xp: saved ? 900 : 300 },
      },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      expect(new URL(route.request().url()).searchParams.get('entry_id')).toBe(intent.entry_id);
      return route.fulfill({ json: { intent, rules_version: 'srd-5.2.1', expected_revision: 'bard-1', available: true, targets: [], options: [summary, 'Roll d8 HP.'], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      confirmations++;
      const receipt = { rules_version: 'srd-5.2.1', kind: 'advance-level', class: 'bard', bard_choices: summary, level: 2, choice: 'roll', die: 5, hp_gain: 7, level_before: 1, level_after: 2, max_hp_before: 10, max_hp_after: 17, source_ids: [] };
      saved = { action_id: request.action_id, turn_number: 3, narrative: 'Bard level 2 saved.', combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_advancement', label: 'Bard level 2', outcome: 'advanced', details: { receipt } }] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    for (const cancel of [true, false]) {
      await page.getByLabel('Character action').selectOption('advance-level:roll');
      await expect(preview).toBeDisabled();
      await page.getByLabel('Expertise 1').selectOption('arcana');
      await page.getByLabel('Expertise 2').selectOption('arcana');
      await page.getByLabel('New prepared spell').selectOption('heroism');
      await expect(preview).toBeDisabled();
      await page.getByLabel('Expertise 2').selectOption('history');
      await expect(preview).toBeEnabled();
      await page.getByLabel('Replace a cantrip').selectOption('mending');
      await expect(preview).toBeDisabled();
      await page.getByLabel('Replacement for mending').selectOption('vicious-mockery');
      await preview.click();
      await expect(page.getByText(summary)).toBeVisible();
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
      expect(confirmations).toBe(0);
      if (cancel) await page.getByRole('button', { name: 'Cancel advancement' }).click();
    }
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved advancement receipt')).toContainText(summary);
    await expect.poll(() => confirmations).toBe(1);
    expect(game.actions).toEqual([]);
  });
}
