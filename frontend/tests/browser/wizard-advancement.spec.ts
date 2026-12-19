import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Wizard learns two spells, prepares one and recovers the receipt at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const entry = 'roll+learn-wizard-spell/shield+learn-wizard-spell/alarm+prepare-wizard-spell/shield+scholar/arcana';
    const intent = { actor_id: 'hero', kind: 'advance-level', entry_id: entry };
    const summary = 'Wizard level 2. Learn shield and alarm. Prepare shield. Scholar in arcana.';
    let saved: unknown = null;
    let confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), level: saved ? 2 : 1, rules_version: 'srd-5.2.1',
      sheet: {
        ...fixture.sheet, scope: `wizard-${saved ? 2 : 1}-features-isolated-fixture`,
        wizard_level_choices: saved ? [] : [
          { verb: 'learn-wizard-spell', label: 'Book spell', count: 2, options: ['shield', 'alarm', 'sleep'] },
          { verb: 'prepare-wizard-spell', label: 'Prepare spell', count: 1, options: ['shield', 'alarm', 'sleep'] },
          { verb: 'scholar', label: 'Scholar', count: 1, options: ['arcana'] },
        ],
        progression: { ...fixture.sheet.progression, current_xp: 300, next_level_xp: saved ? 900 : 300 },
      },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      expect(new URL(route.request().url()).searchParams.get('entry_id')).toBe(intent.entry_id);
      return route.fulfill({ json: { intent, rules_version: 'srd-5.2.1', expected_revision: 'wizard-1', available: true, targets: [], options: [summary, 'Roll d6 HP.'], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      confirmations++;
      const receipt = { rules_version: 'srd-5.2.1', kind: 'advance-level', class: 'wizard', wizard_choices: summary, level: 2, choice: 'roll', die: 5, hp_gain: 7, level_before: 1, level_after: 2, max_hp_before: 8, max_hp_after: 15, source_ids: [] };
      saved = { action_id: request.action_id, turn_number: 3, narrative: 'Wizard level 2 saved.', combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_advancement', label: 'Wizard level 2', outcome: 'advanced', details: { receipt } }] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    for (const cancel of [true, false]) {
      await page.getByLabel('Character action').selectOption('advance-level:roll');
      await expect(preview).toBeDisabled();
      await page.getByLabel('Book spell 1').selectOption('shield');
      await page.getByLabel('Book spell 2').selectOption('shield');
      await page.getByLabel('Prepare spell').selectOption('shield');
      await page.getByLabel('Scholar').selectOption('arcana');
      await expect(preview).toBeDisabled();
      await page.getByLabel('Book spell 2').selectOption('alarm');
      await expect(page.getByLabel('Prepare spell').locator('option[value="sleep"]')).toHaveCount(0);
      await expect(preview).toBeEnabled();
      await preview.click();
      await expect(page.getByText(summary)).toBeVisible();
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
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
