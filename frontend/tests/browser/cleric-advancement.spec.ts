import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Cleric chooses a spell and Blessed Strikes and recovers the receipt at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const entry = 'roll+blessed-strikes/potent-spellcasting+learn-spell/freedom-of-movement+swap-cantrip/guidance/resistance';
    const intent = { actor_id: 'hero', kind: 'advance-level', entry_id: entry };
    const summary = 'Blessed Strikes — potent spellcasting. New prepared spell — freedom of movement. Replace a cantrip — guidance, resistance.';
    let saved: unknown = null;
    let confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), level: saved ? 7 : 6, rules_version: 'srd-5.2.1',
      sheet: {
        ...fixture.sheet, scope: `cleric-${saved ? 7 : 6}-features-isolated-fixture`,
        cleric_level_choices: saved ? [] : [
          { verb: 'blessed-strikes', label: 'Blessed Strikes', count: 1, options: ['divine-strike', 'potent-spellcasting'] },
          { verb: 'learn-spell', label: 'New prepared spell', count: 1, options: ['freedom-of-movement', 'divination'] },
          { verb: 'swap-cantrip', label: 'Replace a cantrip', count: 1, replace: ['guidance'], options: ['resistance'] },
        ],
        progression: { ...fixture.sheet.progression, current_xp: 23000, next_level_xp: saved ? 34000 : 23000 },
      },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      expect(new URL(route.request().url()).searchParams.get('entry_id')).toBe(intent.entry_id);
      return route.fulfill({ json: { intent, rules_version: 'srd-5.2.1', expected_revision: 'cleric-6', available: true, targets: [], options: [summary, 'Roll d8 HP.'], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      confirmations++;
      const receipt = { rules_version: 'srd-5.2.1', kind: 'advance-level', class: 'cleric', cleric_choices: summary, level: 7, choice: 'roll', die: 5, hp_gain: 7, level_before: 6, level_after: 7, max_hp_before: 38, max_hp_after: 45, source_ids: [] };
      saved = { action_id: request.action_id, turn_number: 3, narrative: 'Cleric level 7 saved.', combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_advancement', label: 'Cleric level 7', outcome: 'advanced', details: { receipt } }] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    for (const cancel of [true, false]) {
      await page.getByLabel('Character action').selectOption('advance-level:roll');
      await expect(preview).toBeDisabled();
      await page.getByLabel('Blessed Strikes').selectOption('potent-spellcasting');
      await page.getByLabel('New prepared spell').selectOption('freedom-of-movement');
      await expect(preview).toBeEnabled();
      await page.getByLabel('Replace a cantrip').selectOption('guidance');
      await expect(preview).toBeDisabled();
      await page.getByLabel('Replacement for guidance').selectOption('resistance');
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
