import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Warlock takes two invocations and replaces a spell at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'advance-level', entry_id: 'fixed+spell/hex+invocation/misty-visions+invocation/agonizing-blast:eldritch-blast+replace-spell/bane/hellish-rebuke' };
    const summary = 'New prepared spell — hex. New Eldritch Invocation — misty-visions.';
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), level: saved ? 2 : 1, rules_version: 'srd-5.2.1',
      sheet: {
        ...fixture.sheet, scope: `warlock-${saved ? 2 : 1}-features-isolated-fixture`,
        warlock_level_choices: saved ? [] : [
          { verb: 'spell', label: 'New prepared spell', count: 1, options: ['hex', 'hellish-rebuke'] },
          { verb: 'invocation', label: 'New Eldritch Invocation', count: 2, options: ['misty-visions', 'agonizing-blast:eldritch-blast'] },
          { verb: 'replace-spell', label: 'Replace a prepared spell', count: 1, replace: ['bane'], options: ['hex', 'hellish-rebuke'] },
        ],
        progression: { ...fixture.sheet.progression, current_xp: 300, next_level_xp: saved ? 900 : 300 },
      },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      expect(new URL(route.request().url()).searchParams.get('entry_id')).toBe(intent.entry_id);
      return route.fulfill({ json: { intent, rules_version: 'srd-5.2.1', expected_revision: 'warlock-1', available: true, targets: [], options: [summary], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      const receipt = { rules_version: 'srd-5.2.1', kind: 'advance-level', class: 'warlock', warlock_choices: summary, level: 2, choice: 'fixed', die: 5, hp_gain: 7, level_before: 1, level_after: 2, max_hp_before: 10, max_hp_after: 17, source_ids: [] };
      saved = { action_id: request.action_id, turn_number: 3, narrative: 'Warlock level 2 saved.', combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_advancement', label: 'Warlock level 2', outcome: 'advanced', details: { receipt } }] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    await page.getByLabel('Character action').selectOption('advance-level:fixed');
    await page.getByLabel('New prepared spell').selectOption('hex');
    await page.getByLabel('New Eldritch Invocation 1').selectOption('misty-visions');
    await expect(preview).toBeDisabled();
    await page.getByLabel('New Eldritch Invocation 2').selectOption('agonizing-blast:eldritch-blast');
    await expect(preview).toBeEnabled();
    await page.getByLabel('Replace a prepared spell').selectOption('bane');
    await expect(preview).toBeDisabled();
    // A spell already chosen above can't be chosen again.
    await page.getByLabel('Replacement for bane').selectOption('hex');
    await expect(preview).toBeDisabled();
    await page.getByLabel('Replacement for bane').selectOption('hellish-rebuke');
    await preview.click();
    await expect(page.getByText(summary)).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved advancement receipt')).toContainText(summary);
    expect(game.actions).toEqual([]);
  });
}
