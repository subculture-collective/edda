import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390,1440]) {
  test(`Champion initiative confirms and reconnects at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let posts = 0;
    let result: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: 'fighter-3-creation-choices-isolated-fixture',
        capabilities: [{ id: 'remarkable-athlete', label: 'Remarkable Athlete', playable: true }] },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const kind = new URL(route.request().url()).searchParams.get('kind');
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind }, available: kind === 'combat-start', expected_revision: 'one', rules_version: 'srd-5.2.1', costs: [], source_ids: [], cost_status: 'fixture-only', options: ['Initiative: Remarkable Athlete grants Advantage. Disadvantage cancels it.'], targets: [{id: 'foe', label: 'Known foe'}] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: result ? { result } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent.kind).toBe('combat-start');
      expect(request.target_id).toBe('foe');
      posts++;
      result = { action_id: request.action_id, turn_number: 3, narrative: 'Initiative from Remarkable Athlete recorded.', combat_active: true, resolution_events: [], state_changes: [] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const panel = page.getByRole('region', { name: 'Champion initiative', exact: true });
    const preview = panel.getByRole('button', { name: 'Preview Champion initiative' });
    await preview.click();
    await expect(panel).toContainText('Disadvantage cancels it.');
    await panel.getByRole('button', { name: 'Cancel Champion initiative' }).click();
    expect(posts).toBe(0);
    await preview.click();
    await panel.getByRole('combobox', { name: 'Champion initiative target', exact: true }).selectOption('foe');
    await panel.getByRole('button', { name: 'Confirm Champion initiative' }).press('Enter');
    await expect(panel.getByRole('alert')).toContainText('Could not confirm delivery.');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(panel.getByLabel('Saved Champion initiative receipt')).toContainText('Remarkable Athlete');
    expect(posts).toBe(1);
    expect(game.actions).toEqual([]);
  });
  test(`Champion Athletics confirms and reconnects at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let posts = 0;
    let recoveries = 0;
    let result: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: 'fighter-3-creation-choices-isolated-fixture',
        capabilities: [{ id: 'remarkable-athlete', label: 'Remarkable Athlete', playable: true }] },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const kind = new URL(route.request().url()).searchParams.get('kind');
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind, ability: 'strength', skill: 'athletics' }, available: kind === 'ability-check', expected_revision: 'one', rules_version: 'srd-5.2.1', costs: [], source_ids: [], cost_status: 'fixture-only', options: ['Remarkable Athlete grants Advantage on this Strength (Athletics) check. Disadvantage cancels it.'], targets: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => { if (result) recoveries++; return route.fulfill({ json: result ? { result } : null }); });
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toMatchObject({ kind: 'ability-check', ability: 'strength', skill: 'athletics' });
      posts++;
      result = { action_id: request.action_id, turn_number: 3, narrative: 'Athletics with Remarkable Athlete recorded.', combat_active: false, resolution_events: [], state_changes: [] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const choices = page.getByLabel('Character action');
    await choices.selectOption('skill:athletics');
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    await preview.click();
    await expect(page.getByRole('status').filter({ hasText: 'Disadvantage cancels it.' })).toBeVisible();
    await choices.selectOption('');
    expect(posts).toBe(0);
    await choices.selectOption('skill:athletics');
    await preview.click();
    await page.getByRole('button', { name: 'Confirm action', exact: true }).press('Enter');
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery.');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect.poll(() => recoveries).toBeGreaterThan(0);
    expect(posts).toBe(1);
    expect(game.actions).toEqual([]);
  });
}
