import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Dreadful Glare is an NPC action recovered in a saved turn result, at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'combat-end-turn' };
    const narrative = 'Dreadful Glare: Wisdom saving throw 10 against DC 11. Failure: Frightened until the end of the Mummy’s next turn.';
    let saved: unknown = null;
    let confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: fixture.sheet,
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => route.fulfill({ json: {
      intent, rules_version: 'srd-5.2.1', expected_revision: 'end-turn', available: true,
      targets: [], options: ['End turn resolves the NPC turn through saved dice mechanics.'], costs: [], source_ids: [],
    } }));
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      expect(request.target_id).toBeUndefined();
      confirmations++;
      saved = { action_id: request.action_id, turn_number: 4, narrative, combat_active: true, state_changes: [], resolution_events: [] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    const menu = page.getByLabel('Character action');
    await menu.selectOption('combat-end-turn');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByText('End turn resolves the NPC turn through saved dice mechanics.')).toBeVisible();
    await menu.selectOption('combat-dodge');
    await expect(page.getByRole('button', { name: 'Confirm action', exact: true })).toHaveCount(0);
    expect(confirmations).toBe(0);
    await menu.selectOption('combat-end-turn');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();
    await tab.click();
    await expect(page.getByLabel('Saved action result')).toContainText(narrative);
    expect(confirmations).toBe(1);
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
