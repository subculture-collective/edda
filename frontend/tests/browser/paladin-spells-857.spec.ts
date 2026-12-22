import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390, 1440]) {
  test(`Paladin spell replacement previews, cancels and retries at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'paladin-spell-choice', entry_id: 'swap-paladin-spell/heroism/command' };
    let posts = 0;
    let result: unknown;
    await page.route('**/api/v1/campaigns/alpha/character', r => r.fulfill({ json: { ...character(), level: 2, rules_version: 'srd-5.2.1', sheet: {
      ...fixture.sheet, scope: 'paladin-class-feature-isolated-fixture',
      paladin_replacement: { from: [{ id: 'heroism', label: 'Heroism' }], to: [{ id: 'command', label: 'Command' }] },
    } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', r => r.fulfill({ json: {
      intent, available: true, rules_version: 'srd-5.2.1', expected_revision: 'choice', targets: [], options: ['Replace Heroism with Command'], costs: [], source_ids: [], cost_status: 'fixture-only',
    } }));
    await page.route('**/api/v1/campaigns/alpha/action?*', r => r.fulfill({ json: result ? { result } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', r => {
      const request = r.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      posts++;
      result = { action_id: request.action_id, narrative: 'Recorded replacement', turn_number: 2, combat_active: false, resolution_events: [], state_changes: [] };
      return r.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const section = page.getByRole('region', { name: 'Paladin spell replacement', exact: true });
    const choose = async () => {
      await section.getByLabel('Spell to replace').selectOption('heroism');
      await section.getByLabel('New spell').selectOption('command');
      await section.getByRole('button', { name: 'Preview Paladin spell replacement' }).click();
    };
    await choose();
    await section.getByRole('button', { name: 'Cancel Paladin spell replacement' }).click();
    expect(posts).toBe(0);
    await choose();
    await section.getByRole('button', { name: 'Confirm Paladin spell replacement' }).click();
    await expect(section.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(section.getByLabel('Saved Paladin spell replacement receipt')).toContainText('Recorded replacement');
    expect(posts).toBe(1);
    expect(game.actions).toEqual([]);
  });
}
