import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Hunter choice cancel and rest receipt recovery at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    let saved: unknown, confirms = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: 'ranger-7-features-isolated-fixture',
        capabilities: ['hunters-prey','defensive-tactics','colossus-slayer'].map(id => ({
          id, label: id, playable: false, source_id: 'hunter',
        })),
      },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      const kind = params.get('kind');
      const entry_id = params.get('entry_id');
      expect([['hunter-choice','escape-the-horde'], ['rest-short','+hunter=horde-breaker']]).toContainEqual([kind, entry_id]);
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind, entry_id }, rules_version: 'srd-5.2.1',
        expected_revision: 'hunter-fixture', available: true, targets: [], options: ['Confirm bounded Hunter choice'],
        costs: [], cost_status: 'fixture-only', source_ids: [],
      } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toMatchObject({ kind: 'rest-short', entry_id: '+hunter=horde-breaker' });
      expect(request.expected_revision).toBe('hunter-fixture');
      confirms++;
      saved = { action_id: request.action_id, turn_number: 3, narrative: 'Hunter option replaced: colossus-slayer → horde-breaker.',
        combat_active: false, state_changes: [], resolution_events: [] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    const control = page.getByRole('region', { name: 'Hunter choices' });
    await control.getByRole('combobox', { name: 'Hunter option', exact: true }).selectOption('escape-the-horde');
    await control.getByRole('button', { name: 'Preview Hunter choice' }).click();
    await control.getByRole('button', { name: 'Cancel Hunter choice' }).click();
    expect(confirms).toBe(0);
    await control.getByRole('combobox', { name: 'Hunter option', exact: true }).selectOption('horde-breaker');
    await control.getByRole('combobox', { name: 'Hunter choice timing', exact: true }).selectOption('rest-short');
    await control.getByRole('button', { name: 'Preview Hunter choice' }).click();
    await control.getByRole('button', { name: 'Confirm Hunter choice' }).click();
    await expect(control.getByText('Could not confirm delivery. Retry the same action.')).toBeVisible();
    await page.reload();
    await tab.click();
    await expect(control.getByRole('status')).toContainText('colossus-slayer → horde-breaker');
    expect(confirms).toBe(1);
  });
}
