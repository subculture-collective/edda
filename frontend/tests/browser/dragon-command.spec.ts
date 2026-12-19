import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test('Draconic Spirit command cancels and recovers one receipt at '+width+'px', async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const spells = [{ id: 'summon-dragon', label: 'Summon Dragon', known: true, prepared: true, playable: true, components: ['verbal', 'somatic', 'material'], components_available: true, source_id: 'spell', slot_levels: [5] }];
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, spellcasting: { ability: 'charisma', modifier: { value: 3, derivation: [] }, spells }, resources: [], capabilities: [] } } }));
    let saved: unknown = null;
    let posts = 0;
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const query = new URL(route.request().url()).searchParams;
      expect(query.get('kind')).toBe('combat-command-dragon');
      expect(query.get('entry_id')).toBe('attack');
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'combat-command-dragon', entry_id: 'attack' }, rules_version: 'srd-5.2.1', expected_revision: 'dragon-turn-1', available: true, targets: [], options: ['The commanded spirit takes its next turn after yours.'], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    const outcome = 'The Draconic Spirit will Rend and exhale on its next turn.';
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual({ actor_id: 'hero', kind: 'combat-command-dragon', entry_id: 'attack' });
      expect(request.target_id).toBeUndefined();
      posts++;
      saved = { action_id: request.action_id, turn_number: 4, narrative: outcome, combat_active: true, state_changes: [], resolution_events: [{ type: 'srd_encounter', label: 'Draconic Spirit command', outcome, details: {} }] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const menu = page.getByLabel('Character action');
    await menu.selectOption('combat-command-dragon:attack');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    const confirm = page.getByRole('button', { name: 'Confirm Draconic Spirit command', exact: true });
    await expect(confirm).toBeEnabled();
    await page.getByRole('button', { name: 'Cancel Draconic Spirit command', exact: true }).click();
    await expect(confirm).toHaveCount(0);
    expect(posts).toBe(0);
    await menu.selectOption('combat-command-dragon:attack');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await confirm.click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByRole('tabpanel', { name: 'Character', exact: true }).getByText(outcome)).toBeVisible();
    expect(posts).toBe(1);
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
